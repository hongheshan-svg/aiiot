// Package voice is the capability that holds conversations: it turns the audio
// of a device into text, asks a language model and speaks the answer, and stops
// at once when it is interrupted. Importing it registers "voice".
//
// One goroutine per device, the loop in conversation.go, owns the state. All
// slow work runs in goroutines that report back to it:
//
//	conversation.go  the state machine: messages, timers, interruptions
//	listen.go        one utterance: recognition and the end of speech
//	turn.go          one answer: what it takes, and what is left of it
//	model.go         the model: prompt, tools, sentences, moderation
//	output.go        synthesis, encoding and playout in real time
//	settings.go      agent, voice and vendors of a device, from the database
//	history.go       what the model remembers
//	wake.go          what happens beside the conversation at a wake word
//	recorder.go      writing it all down without anybody waiting for it
//
// README.md describes the states and the timing.
package voice

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"sync"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/enrolment"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/moderation"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/wakecheck"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/wakeword"
)

// Name is what products list to get this capability.
const Name = "voice"

// Tool is something the model can do besides talking.
type Tool struct {
	llm.Tool
	// AdultOnly tools run only when an adult is known to be speaking. Without
	// speaker recognition nobody is, and the model does not even see them.
	AdultOnly bool
}

// Tools is a source of tools for the model.
type Tools interface {
	// List returns the tools for the device of s. It is called for each turn,
	// before the model starts, so it must answer from memory. s may be a device
	// without any. Earlier ones have precedence if there are more than the
	// model can be offered.
	List(ctx context.Context, s capability.Session) ([]Tool, error)
	// Call runs one of them. The model is told about an error, in the words of
	// the error, and may explain it to the user. Calls of one turn run at the
	// same time. ctx ends when the turn is interrupted.
	Call(ctx context.Context, s capability.Session, call llm.ToolCall) (string, error)
}

// Deps are the parts a conversation is made of.
type Deps struct {
	Config  config.Voice
	Metrics prometheus.Registerer
	Log     *slog.Logger

	Settings  Settings
	Archive   Archive
	Moderator moderation.Moderator

	// The rest is optional.

	// Wake counts wake-ups, and holds what says whether their audio is checked
	// a second time or recorded. Without it none of that happens.
	Wake Wakes
	// WakeChecker does the second check; by default it compares what the
	// recogniser hears.
	WakeChecker wakecheck.Checker

	// Tools is what the model can do. The registered capability offers the
	// services of the connected device.
	Tools Tools
	// Speaker recognition is off unless Embedder and Members are set. Then
	// Locks says how a device treats strangers; without it, like everyone.
	Embedder       speaker.Embedder
	Members        speaker.Members
	Locks          speaker.Locks
	Observer       speaker.Observer
	SpeakerOptions speaker.Options
}

var extensions struct {
	sync.Mutex
	list []func(capability.Env, *Deps) error
}

// Extend registers a function that adds to, or replaces, the parts of the
// capability when it is built. Packages call it from init, as with Register, and
// are imported in cmd/aiiotd/plugins.go.
func Extend(f func(env capability.Env, d *Deps) error) {
	extensions.Lock()
	defer extensions.Unlock()
	extensions.list = append(extensions.list, f)
}

func init() { capability.Register(Name, open) }

func open(env capability.Env) (capability.Capability, error) {
	cfg := env.Infra.Config.Voice
	d := Deps{
		Config: cfg, Metrics: env.Metrics, Log: env.Log,
		Settings: NewSettings(env.Infra), Archive: NewArchive(env.Infra.Store),
		Tools: deviceTools{},
		Wake:  wakeword.For(env.Infra, nil),
	}
	// Speaker recognition: a tenant without a speaker service has no enrolled
	// members, and so none of it.
	prints := enrolment.New(env.Infra.Store, env.Infra.Sealer, env.Infra.Bus,
		enrolment.NewServices(env.Infra), nil, env.Log)
	if env.Infra.Bus != nil {
		// Until the process ends, as the bus does.
		if _, err := prints.Listen(); err != nil {
			return nil, fmt.Errorf("voice: listen for changes of families: %w", err)
		}
	}
	d.Embedder, d.Members, d.Locks, d.Observer = prints.Embedder, prints, prints, prints
	var err error
	if d.Moderator, err = words(cfg.WordsDir); err != nil {
		return nil, err
	}
	extensions.Lock()
	list := extensions.list
	extensions.Unlock()
	for _, f := range list {
		if err := f(env, &d); err != nil {
			return nil, fmt.Errorf("voice: %w", err)
		}
	}
	return New(d)
}

// Capability implements capability.Capability.
type Capability struct {
	d       Deps
	metrics *metrics
	phrases *phraseAudio
	broken  brokenVoices
	// failing: speaker services that are not waited for.
	failing breaker
	// wakeChecks holds a place for each second check that runs on this node.
	wakeChecks chan struct{}
}

var _ capability.Capability = (*Capability)(nil)

// New builds the capability from its parts.
func New(d Deps) (*Capability, error) {
	if d.Settings == nil || d.Archive == nil || d.Moderator == nil || d.Metrics == nil {
		return nil, errors.New("voice: Settings, Archive, Moderator and Metrics are required")
	}
	if d.Log == nil {
		d.Log = slog.New(slog.DiscardHandler)
	}
	m, err := newMetrics(d.Metrics)
	if err != nil {
		return nil, fmt.Errorf("voice: metrics: %w", err)
	}
	if d.WakeChecker == nil {
		d.WakeChecker = wakecheck.Recognized{}
	}
	return &Capability{d: d, metrics: m, phrases: newPhraseAudio(), wakeChecks: make(chan struct{}, maxWakeChecks)}, nil
}

// Name implements capability.Capability.
func (c *Capability) Name() string { return Name }

// Attach implements capability.Capability. It starts reading the settings but
// does not wait for them.
func (c *Capability) Attach(ctx context.Context, s capability.Session) (capability.Handler, error) {
	if p, ok := s.(capability.PersistentSession); ok && p.Persistent() {
		return &persistent{c: c, s: s}, nil
	}
	return newConversation(ctx, c, s), nil
}

// recognizesSpeakers reports whether the feature is available.
func (d *Deps) recognizesSpeakers() bool { return d.Embedder != nil && d.Members != nil }

// words is the word filter, with the lists of dir if one is configured.
func words(dir string) (moderation.Moderator, error) {
	var extra fs.FS
	if dir != "" {
		// os.DirFS reports a missing directory as an empty one.
		if _, err := os.Stat(dir); err != nil {
			return nil, fmt.Errorf("voice: words_dir: %w", err)
		}
		extra = os.DirFS(dir)
	}
	k, err := moderation.NewKeywords(extra)
	if err != nil {
		return nil, fmt.Errorf("voice: %w", err)
	}
	return k, nil
}
