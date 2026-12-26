package voice

// Trying a conversation from the console: one sentence through the recogniser,
// the model and the synthesiser that a device of the tenant would use. Nothing
// of it is stored as a conversation; only the usage is counted.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/text"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/agent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
)

// TryRate is the rate of the audio of a try and of a connection test.
const TryRate = serviceconf.TryRate

const (
	// tryStage bounds one stage.
	tryStage = 30 * time.Second
	// maxReply bounds what a try speaks, in characters.
	maxTryReply = 600
)

// Trial tries conversations.
type Trial struct {
	s       *settings
	archive Archive
}

// NewTrial returns a Trial on the stored agents, voices and services.
func NewTrial(i *infra.Infra) *Trial {
	return &Trial{s: NewSettings(i).(*settings), archive: NewArchive(i.Store)}
}

// Run tries one sentence for the tenant ctx is bound to.
func (t *Trial) Run(ctx context.Context, in serviceconf.TryInput) (serviceconf.TryResult, error) {
	var out serviceconf.TryResult
	if _, bound := tenancy.Tenant(ctx); !bound {
		return out, errors.New("voice: a try needs a tenant")
	}
	v, zone, err := t.settings(ctx, in)
	if err != nil {
		return out, err
	}
	used := []Usage{}
	defer func() {
		day := time.Now().In(zone).Format(time.DateOnly)
		// The vendors have been called, whatever became of the request.
		done, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
		defer cancel()
		for _, u := range used {
			if u != (Usage{Platform: u.Platform}) {
				if err := t.archive.AddUsage(done, uuid.Nil, day, u); err != nil {
					t.s.env.Logger.Warn("could not store the usage of a try", "error", err)
				}
			}
		}
	}()
	// stage runs one stage and reports whether to go on.
	stage := func(kind service.Kind, name string, platform bool, ready error, do func(context.Context) (Usage, error)) bool {
		st := serviceconf.TryStage{Stage: kind, Provider: name, Platform: platform}
		start := time.Now()
		err := ready
		if err == nil {
			sctx, cancel := context.WithTimeout(ctx, tryStage)
			defer cancel()
			var u Usage
			u, err = do(sctx)
			u.Platform = platform
			used = append(used, u)
		}
		st.Duration = time.Since(start)
		if err != nil {
			var message string
			if errors.Is(err, errNotConfigured) {
				st.Reason = service.NotConfigured
			} else {
				st.Reason, message = provider.Classify(err)
			}
			st.Message = service.Clean(message, t.secrets(ctx)...)
			t.s.env.Logger.Info("a tried conversation failed", "stage", kind, "provider", name, "reason", st.Reason)
		}
		out.Stages = append(out.Stages, st)
		return err == nil
	}

	out.Heard = strings.TrimSpace(in.Text)
	if len(in.Audio) > 0 {
		ok := stage(service.ASR, v.ASR.Name, v.ASR.Platform, v.ASR.Err, func(ctx context.Context) (Usage, error) {
			heard, u, err := Recognize(ctx, v.ASR.Provider, v.Language, in.Audio)
			out.Heard = heard
			return Usage{RecognizedSeconds: u.Audio.Seconds()}, err
		})
		if !ok || out.Heard == "" {
			return out, nil
		}
	}

	ok := stage(service.LLM, v.LLM.Name, v.LLM.Platform, v.LLM.Err, func(ctx context.Context) (Usage, error) {
		req := llm.Request{
			System:   systemPrompt(&profile{SettingsValue: v, lock: speaker.LockOff}, person{}, false, "", "", time.Now()),
			Messages: []llm.Message{{Role: llm.RoleUser, Text: out.Heard}},
		}
		resp, err := v.LLM.Provider.Stream(ctx, req, nil)
		var u Usage
		if resp != nil {
			u = Usage{InputTokens: resp.Usage.InputTokens, OutputTokens: resp.Usage.OutputTokens}
			var clean text.Cleaner
			out.Reply = truncate(strings.TrimSpace(clean.Clean(resp.Message.Text)), 4*maxTryReply)
		}
		return u, err
	})
	if !ok || out.Reply == "" {
		return out, nil
	}

	ready := v.TTS.Err
	if ready == nil && v.Voice == "" {
		ready = errNotConfigured
	}
	stage(service.TTS, v.TTS.Name, v.TTS.Platform, ready, func(ctx context.Context) (Usage, error) {
		say := []rune(out.Reply)
		say = say[:min(len(say), maxTryReply)]
		pcm, u, err := Synthesize(ctx, v.TTS.Provider, tts.Options{Voice: v.Voice, Language: v.Language, SampleRate: TryRate}, string(say))
		out.Audio = pcm
		return Usage{SynthesizedCharacters: int64(u.Characters)}, err
	})
	return out, nil
}

// secrets are those of the set-ups that apply, to be removed from what a vendor
// says.
func (t *Trial) secrets(ctx context.Context) []string { return t.s.secrets(ctx) }

func (t *Trial) settings(ctx context.Context, in serviceconf.TryInput) (*SettingsValue, *time.Location, error) {
	c := t.s.store.Client(ctx)
	tenant, err := c.Tenant.Query().Only(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("voice: load tenant: %w", err)
	}
	v := &SettingsValue{}
	if v.Zone, err = time.LoadLocation(tenant.Timezone); err != nil {
		v.Zone = time.UTC
	}
	var preferred *ent.Voice
	var profile *ent.ProviderCredential
	if in.AgentID != uuid.Nil {
		// Templates only: what a parent has made for a child is theirs.
		a, err := c.Agent.Query().Where(agent.ID(in.AgentID), agent.OwnerUserIDIsNil()).
			WithVoice().WithLlmProfile().Only(ctx)
		if ent.IsNotFound(err) {
			return nil, nil, serviceconf.ErrNoCharacter
		}
		if err != nil {
			return nil, nil, fmt.Errorf("voice: load the character: %w", err)
		}
		v.AgentID, v.AgentName, v.Persona = a.ID, a.Name, a.PersonaPrompt
		v.Language = core.ParseLanguage(a.Language)
		preferred, profile = a.Edges.Voice, a.Edges.LlmProfile
	}
	v.Language = cmp.Or(core.ParseLanguage(in.Language), v.Language, tenant.DefaultLocale)
	if err := t.s.vendors(ctx, v, preferred, profile); err != nil {
		return nil, nil, err
	}
	return v, v.Zone, nil
}

// Recognize recognises one utterance of 16 kHz mono audio.
func Recognize(ctx context.Context, p asr.Provider, language string, pcm []int16) (string, asr.Usage, error) {
	s, err := p.Open(ctx, asr.Options{Language: language})
	if err != nil {
		return "", asr.Usage{}, err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		// A tenth of a second at a time, as a device sends it.
		for rest := pcm; len(rest) > 0; {
			n := min(len(rest), asr.SampleRate/10)
			if s.Write(rest[:n]) != nil {
				return // Recv reports the reason
			}
			rest = rest[n:]
		}
		_ = s.Finish()
	}()
	defer func() {
		_ = s.Close()
		<-done
	}()
	var heard string
	for {
		ev, err := s.Recv()
		if errors.Is(err, io.EOF) {
			return heard, s.Usage(), nil
		}
		if err != nil {
			return heard, s.Usage(), err
		}
		heard = ev.Text
	}
}

// Synthesize speaks one piece of text.
func Synthesize(ctx context.Context, p tts.Provider, opts tts.Options, say string) ([]int16, tts.Usage, error) {
	s, err := p.Open(ctx, opts)
	if err != nil {
		return nil, tts.Usage{}, err
	}
	defer func() { _ = s.Close() }()
	if err := s.Write(say); err == nil {
		err = s.Finish()
		if err != nil {
			return nil, s.Usage(), err
		}
	}
	var pcm []int16
	for {
		ev, err := s.Recv()
		if errors.Is(err, io.EOF) {
			return pcm, s.Usage(), nil
		}
		if err != nil {
			return pcm, s.Usage(), err
		}
		pcm = append(pcm, ev.PCM...)
		if len(pcm) > 10*60*opts.SampleRate {
			return pcm, s.Usage(), &provider.Error{Kind: provider.KindBadResponse, Message: "too much audio"}
		}
	}
}
