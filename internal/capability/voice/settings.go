package voice

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/text/language"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/credential"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	"github.com/hongheshan-svg/aiiot/internal/catalog"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voice"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voicedevicesetting"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voiceproductsetting"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
)

// errNotConfigured: the tenant has no usable vendor for a kind of work.
var errNotConfigured = errors.New("voice: no provider configured")

// Vendor is a provider ready for use, or the reason why there is none.
type Vendor[T any] struct {
	Name     string // of the provider, for metrics
	Provider T
	Err      error
	// Platform: the account is the platform's, which usage records.
	Platform bool
}

// Filler is audio said before an answer that is on its way.
type Filler struct {
	Text string
	PCM  []int16 // mono
	Rate int
	// load, if set, reads the audio, which is not held here: it must not
	// outlive the voice by more than the settings' age.
	load func(context.Context) (Filler, error)
}

// SettingsValue is all that a conversation needs to know about its device. It
// is read-only.
type SettingsValue struct {
	AgentID uuid.UUID // zero: no agent, only defaults
	UserID  uuid.UUID // owner of the device; zero: none

	AgentName string
	Persona   string
	Greeting  string
	// QuietOnWake: the character does not answer a wake word.
	QuietOnWake bool
	// NoInstantReply: the character's answers are not started before the end of
	// speech is certain.
	NoInstantReply bool
	// Remember says whether anything is kept beyond the connection's own turns.
	Remember bool
	// Language of the conversation, a canonical BCP 47 tag.
	Language string
	Zone     *time.Location // of the tenant

	ASR Vendor[asr.Provider]
	LLM Vendor[llm.Provider]
	TTS Vendor[tts.Provider]
	// Voice is the vendor's id of the voice.
	Voice string
	// VoiceKey identifies the voice and the vendor account behind it.
	VoiceKey string
	// Cloned says that Voice is a parent's own, and Fallback is then the voice
	// that speaks if it cannot.
	Cloned   bool
	Fallback *Speaker
	// Fillers are short things said in the cloned voice, in the language of the
	// conversation, while the answer is on its way. They are the owner's only.
	Fillers []Filler
}

// Speaker is a voice and the synthesiser that has it.
type Speaker struct {
	TTS             Vendor[tts.Provider]
	Voice, VoiceKey string
}

// Settings finds the settings of a device.
type Settings interface {
	// Load reads them. deviceLanguage is what the device reports; it may be
	// empty. A missing vendor is reported in the Vendor, not as an error.
	Load(ctx context.Context, d core.DeviceRef, deviceLanguage string) (*SettingsValue, error)
}

// settings reads from the database. Opened providers are shared by all
// conversations of the node and replaced when their credential changes.
type settings struct {
	store  *store.Store
	sealer *crypto.Sealer
	env    provider.Env

	blob blob.Store

	mu     sync.Mutex
	opened map[uuid.UUID]opened
	// fillers holds the audio read, by object key, each for maxAge: a key
	// names one object of one voice, so only its owner's settings lead to it,
	// and none of a deleted voice stays.
	fillers map[string]Filler
	maxAge  time.Duration
}

type opened struct {
	fingerprint string
	provider    any
	used        time.Time
}

// maxOpened bounds the providers kept open.
const maxOpened = 1024

// NewSettings returns the Settings that uses the stored agents, voices and
// credentials.
func NewSettings(i *infra.Infra) Settings {
	s := &settings{store: i.Store, sealer: i.Sealer, blob: i.Blob, maxAge: defaultMaxAge, opened: map[uuid.UUID]opened{}, env: driver.Env{Logger: i.Log}}
	if i.Config != nil {
		s.env.NodeID, s.env.DataDir = i.Config.Node.ID, i.Config.DataDir
		s.maxAge = i.Config.Voice.SettingsMaxAge
	}
	return s
}

func (s *settings) Load(ctx context.Context, ref core.DeviceRef, deviceLanguage string) (*SettingsValue, error) {
	c := s.store.Client(ctx)
	d, err := c.Device.Query().Where(device.ID(ref.DeviceID)).
		WithBindings(func(q *ent.DeviceBindingQuery) { q.Where(devicebinding.RoleEQ(devicebinding.RoleOwner)) }).
		Only(ctx)
	if err != nil {
		return nil, fmt.Errorf("voice: load device: %w", err)
	}
	agent, err := agentOf(ctx, c, d)
	if err != nil {
		return nil, fmt.Errorf("voice: load agent: %w", err)
	}
	t, err := c.Tenant.Query().Only(ctx)
	if err != nil {
		return nil, fmt.Errorf("voice: load tenant: %w", err)
	}
	v := &SettingsValue{Remember: true}
	if v.Zone, err = time.LoadLocation(t.Timezone); err != nil {
		v.Zone = time.UTC
	}
	if len(d.Edges.Bindings) > 0 {
		v.UserID = d.Edges.Bindings[0].UserID
	}
	var preferred *ent.Voice
	var profile *ent.ProviderCredential
	if agent != nil {
		v.AgentID, v.AgentName, v.Persona, v.Greeting = agent.ID, agent.Name, agent.PersonaPrompt, agent.Greeting
		v.Remember = agent.MemoryEnabled
		v.QuietOnWake = !agent.WakeReply
		v.NoInstantReply = !agent.InstantReply
		v.Language = core.ParseLanguage(agent.Language)
		preferred, profile = agent.Edges.Voice, agent.Edges.LlmProfile
		// A cloned voice is only for the characters of its owner.
		if preferred != nil && preferred.Kind == voice.KindCloned && !sameUser(agent.OwnerUserID, preferred.OwnerUserID) {
			preferred = nil
		}
	}
	v.Language = cmp.Or(v.Language, deviceLanguage, t.DefaultLocale)
	if err := s.vendors(ctx, v, preferred, profile); err != nil {
		return nil, err
	}
	return v, nil
}

// vendors fills in the providers and the voice for v.Language. preferred and
// profile are the agent's choices, nil for none.
func (s *settings) vendors(ctx context.Context, v *SettingsValue, preferred *ent.Voice, profile *ent.ProviderCredential) error {
	sets, err := serviceconf.Load(ctx, s.store, service.ASR, service.LLM, service.TTS)
	if err != nil {
		return err
	}
	var credentials []*ent.ProviderCredential
	for _, kind := range []service.Kind{service.ASR, service.LLM, service.TTS} {
		credentials = append(credentials, sets[kind].Rows...)
	}

	v.ASR = vendor(ctx, s, asr.Open, speechAccount(credentials, v.Language))
	if profile == nil || !profile.Enabled || profile.Kind != providercredential.KindLlm {
		profile = pick(credentials, providercredential.KindLlm, "", v.Language)
	}
	v.LLM = vendor(ctx, s, llm.Open, profile)

	chosen, account, err := s.voice(ctx, nil, credentials, v.Language)
	if preferred != nil && preferred.Kind == voice.KindPreset {
		chosen, account, err = s.voice(ctx, preferred, credentials, v.Language)
	}
	if err != nil {
		return err
	}
	standard := s.speaker(ctx, chosen, account, v.Language)
	v.TTS, v.Voice, v.VoiceKey = standard.TTS, standard.Voice, standard.VoiceKey

	if preferred == nil || preferred.Kind != voice.KindCloned {
		return nil
	}
	account, err = s.cloned(ctx, preferred, v.UserID, sets[service.TTS].Rows)
	if err != nil || account == nil {
		return err
	}
	own := s.speaker(ctx, preferred, account, v.Language)
	if own.TTS.Err != nil {
		return nil
	}
	// The row is part of the key: a speaker slot is used again for other people.
	own.VoiceKey += "/" + preferred.ID.String()
	v.TTS, v.Voice, v.VoiceKey = own.TTS, own.Voice, own.VoiceKey
	v.Cloned, v.Fallback = true, &standard
	v.Fillers = s.fillersOf(ctx, preferred, v.Language)
	return nil
}

const (
	// maxFillers bounds the audio kept: a filler is about 100 KB.
	maxFillers = 256
	// defaultMaxAge is how long a filler is kept where nothing is configured.
	defaultMaxAge = 30 * time.Second
)

// fillersOf names the fillers of a voice in the language of a conversation,
// chosen as the platform's phrases are, and reads them ahead. One that cannot
// be read is left out.
func (s *settings) fillersOf(ctx context.Context, v *ent.Voice, lang string) []Filler {
	chosen := catalog.Match(lang, "en")
	var out []Filler
	for i, key := range v.FillerKeys[chosen] {
		if i >= len(catalog.Fillers) {
			break
		}
		if _, err := s.clip(ctx, key); err != nil {
			s.env.Logger.Warn("cannot read a filler of a voice", "voice_id", v.ID, "error", err)
			continue
		}
		text := catalog.Text(chosen, catalog.Fillers[i])
		out = append(out, Filler{Text: text, load: func(ctx context.Context) (Filler, error) {
			f, err := s.clip(ctx, key)
			f.Text = text
			return f, err
		}})
	}
	return out
}

// clip returns the audio of an object, from memory for at most maxAge.
func (s *settings) clip(ctx context.Context, key string) (Filler, error) {
	s.mu.Lock()
	f, ok := s.fillers[key]
	s.mu.Unlock()
	if ok {
		return f, nil
	}
	f, err := s.readFiller(ctx, key)
	if err != nil {
		return Filler{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fillers == nil || len(s.fillers) >= maxFillers {
		s.fillers = map[string]Filler{}
	}
	s.fillers[key] = f
	time.AfterFunc(s.maxAge, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if kept, ok := s.fillers[key]; ok && &kept.PCM[0] == &f.PCM[0] {
			delete(s.fillers, key)
		}
	})
	return f, nil
}

func (s *settings) readFiller(ctx context.Context, key string) (Filler, error) {
	if s.blob == nil {
		return Filler{}, errors.New("no object store")
	}
	r, _, err := s.blob.Get(ctx, key)
	if err != nil {
		return Filler{}, err
	}
	defer r.Close()
	w, err := audio.ReadWAV(r)
	if err != nil {
		return Filler{}, err
	}
	pcm := w.Mono()
	if len(pcm) == 0 {
		return Filler{}, errors.New("the filler is empty")
	}
	return Filler{PCM: pcm, Rate: w.SampleRate}, nil
}

func (s *settings) speaker(ctx context.Context, v *ent.Voice, account *ent.ProviderCredential, lang string) Speaker {
	out := Speaker{TTS: vendor(ctx, s, tts.Open, account)}
	if v != nil && account != nil {
		out.Voice = v.ProviderVoiceID
		out.VoiceKey = fingerprint(account) + "/" + v.ProviderVoiceID + "/" + lang
	}
	return out
}

func sameUser(a, b *uuid.UUID) bool { return a != nil && b != nil && *a == *b }

// cloned returns the account of a cloned voice if the voice can speak on a
// device of the user: it is theirs and ready, an app of the tenant has the feature, and
// the set-up that made it still serves the tenant. Otherwise it returns nil.
func (s *settings) cloned(ctx context.Context, v *ent.Voice, userID uuid.UUID, credentials []*ent.ProviderCredential) (*ent.ProviderCredential, error) {
	if !v.Enabled || v.Status != voice.StatusReady || v.ProviderVoiceID == "" || v.CredentialID == nil ||
		!sameUser(v.OwnerUserID, &userID) {
		return nil, nil
	}
	i := slices.IndexFunc(credentials, func(c *ent.ProviderCredential) bool {
		return c.ID == *v.CredentialID && c.Provider == v.Provider
	})
	if i < 0 {
		return nil, nil
	}
	// Users belong to the tenant, not to one of its apps, so the feature is off
	// only when no app of the tenant has it.
	brands, err := s.store.Client(ctx).Brand.Query().All(ctx)
	if err != nil {
		return nil, fmt.Errorf("voice: load brands: %w", err)
	}
	if !slices.ContainsFunc(brands, func(b *ent.Brand) bool { return slices.Contains(b.Features, "voice_clone") }) {
		return nil, nil
	}
	return credentials[i], nil
}

func speechAccount(credentials []*ent.ProviderCredential, lang string) *ent.ProviderCredential {
	return pick(credentials, providercredential.KindAsr, "", lang)
}

// SpeechProvider returns a function that names the recogniser which the audio
// of a device goes to, going by the language it last reported: its id and its
// display name, both "" if there is none. It opens no provider.
func SpeechProvider(i *infra.Infra) func(context.Context, uuid.UUID) (string, string, error) {
	return func(ctx context.Context, deviceID uuid.UUID) (string, string, error) {
		c := i.Store.Client(ctx)
		d, err := c.Device.Query().Where(device.ID(deviceID)).Only(ctx)
		if err != nil {
			return "", "", fmt.Errorf("voice: load device: %w", err)
		}
		agent, err := agentOf(ctx, c, d)
		if err != nil {
			return "", "", fmt.Errorf("voice: load agent: %w", err)
		}
		t, err := c.Tenant.Query().Only(ctx)
		if err != nil {
			return "", "", fmt.Errorf("voice: load tenant: %w", err)
		}
		sets, err := serviceconf.Load(ctx, i.Store, service.ASR)
		if err != nil {
			return "", "", fmt.Errorf("voice: load credentials: %w", err)
		}
		var lang string
		if agent != nil {
			lang = core.ParseLanguage(agent.Language)
		}
		account := speechAccount(sets[service.ASR].Rows, cmp.Or(lang, d.Language, t.DefaultLocale))
		if account == nil {
			return "", "", nil
		}
		return account.Provider, asr.DisplayName(account.Provider), nil
	}
}

// agentOf returns the character a device talks as: its own, else the default of
// its product, else nil.
func agentOf(ctx context.Context, c *ent.Client, d *ent.Device) (*ent.Agent, error) {
	full := func(q *ent.AgentQuery) { q.WithVoice().WithLlmProfile() }
	own, err := c.VoiceDeviceSetting.Query().Where(voicedevicesetting.DeviceID(d.ID)).WithAgent(full).Only(ctx)
	switch {
	case ent.IsNotFound(err):
	case err != nil:
		return nil, err
	case own.Edges.Agent != nil:
		return own.Edges.Agent, nil
	}
	product, err := c.VoiceProductSetting.Query().Where(voiceproductsetting.ProductID(d.ProductID)).
		WithDefaultAgent(full).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return product.Edges.DefaultAgent, nil
}

// voice returns the agent's voice, or if it is not usable another one that
// speaks the language, with the account that provides it.
func (s *settings) voice(ctx context.Context, preferred *ent.Voice, credentials []*ent.ProviderCredential, lang string) (*ent.Voice, *ent.ProviderCredential, error) {
	account := func(v *ent.Voice) *ent.ProviderCredential {
		return pick(credentials, providercredential.KindTts, v.Provider, lang)
	}
	if preferred != nil && preferred.Enabled {
		if a := account(preferred); a != nil {
			return preferred, a, nil
		}
	}
	// Only presets: nobody may end up with somebody else's cloned voice.
	voices, err := s.store.Client(ctx).Voice.Query().
		Where(voice.Enabled(true), voice.KindEQ(voice.KindPreset)).Order(voice.ByID()).All(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("voice: load voices: %w", err)
	}
	var best *ent.Voice
	var bestAccount *ent.ProviderCredential
	score := 0
	for _, v := range voices {
		if n := matches(v.Language, lang); n > score {
			if a := account(v); a != nil {
				best, bestAccount, score = v, a, n
			}
		}
	}
	return best, bestAccount, nil
}

// matches compares two tags: 2 for the same, 1 for the same language elsewhere,
// 0 for another language.
func matches(a, b string) int {
	ta, errA := language.Parse(a)
	tb, errB := language.Parse(b)
	if errA != nil || errB != nil {
		return 0
	}
	if ta == tb {
		return 2
	}
	x, _ := ta.Base()
	y, _ := tb.Base()
	if x == y {
		return 1
	}
	return 0
}

// pick chooses the credential for a language: one for exactly this tag, then
// one for the language, then the tenant's default, then any without languages.
// With a provider name, only that provider's count. The list is ordered by age.
func pick(list []*ent.ProviderCredential, kind providercredential.Kind, name, lang string) *ent.ProviderCredential {
	var best *ent.ProviderCredential
	score := 0
	for _, c := range list {
		if c.Kind != kind || name != "" && c.Provider != name {
			continue
		}
		n := 0
		for _, l := range c.Languages {
			n = max(n, 10*matches(l, lang))
		}
		if c.IsDefault {
			n += 5
		}
		if len(c.Languages) == 0 {
			n++
		}
		if name != "" && n == 0 {
			n = 1 // the voice needs this provider, whatever its languages
		}
		if n > score {
			best, score = c, n
		}
	}
	return best
}

func fingerprint(c *ent.ProviderCredential) string {
	h := sha256.New()
	b, _ := json.Marshal(c.Config) // came from JSON
	fmt.Fprintf(h, "%s\n%s\n%s\n", c.ID, c.Provider, b)
	h.Write(c.Secret)
	return hex.EncodeToString(h.Sum(nil))
}

func vendor[T any](ctx context.Context, s *settings, open func(context.Context, string, provider.Config, provider.Env) (T, error), c *ent.ProviderCredential) Vendor[T] {
	if c == nil {
		return Vendor[T]{Err: errNotConfigured}
	}
	v := Vendor[T]{Name: c.Provider, Platform: c.TenantID == nil}
	current := fingerprint(c)
	s.mu.Lock()
	o, ok := s.opened[c.ID]
	if ok && o.fingerprint == current {
		o.used = time.Now()
		s.opened[c.ID] = o
		s.mu.Unlock()
		v.Provider = o.provider.(T)
		return v
	}
	s.mu.Unlock()

	secret, err := credential.OpenFor(s.sealer, serviceconf.Owner(c), c.ID, c.Secret)
	if err != nil {
		v.Err = err
		return v
	}
	raw, err := json.Marshal(c.Config)
	if err != nil {
		v.Err = err
		return v
	}
	// Two conversations may open the same one at the same time; either will do.
	if v.Provider, v.Err = open(ctx, c.Provider, provider.Config{Settings: raw, Secret: secret}, s.env); v.Err != nil {
		return v
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.opened) >= maxOpened {
		oldest := slices.MinFunc(keys(s.opened), func(a, b uuid.UUID) int { return s.opened[a].used.Compare(s.opened[b].used) })
		delete(s.opened, oldest)
	}
	s.opened[c.ID] = opened{current, v.Provider, time.Now()}
	return v
}

func keys[K comparable, V any](m map[K]V) []K {
	out := make([]K, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// secrets lists the secrets of the set-ups that apply to the tenant ctx is bound
// to, so that what a vendor says can be cleaned of them.
func (s *settings) secrets(ctx context.Context) []string {
	sets, err := serviceconf.Load(ctx, s.store, service.ASR, service.LLM, service.TTS)
	if err != nil {
		return nil
	}
	var out []string
	for _, set := range sets {
		for _, c := range set.Rows {
			if secret, err := credential.OpenFor(s.sealer, serviceconf.Owner(c), c.ID, c.Secret); err == nil && secret != "" {
				out = append(out, secret)
			}
		}
	}
	return out
}
