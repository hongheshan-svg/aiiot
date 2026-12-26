package adminapi

// The outside services: what can be set up, what is, testing it, and what the
// server itself runs on.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voice"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
)

const (
	// Calls to services cost money and reach outside.
	testsPerMinute = 10
	testsPerHour   = 60
	// Across the accounts of a tenant, so that more of them spend no more.
	testsPerTenantHour = 60

	maxAudioBody   = 2 << 20
	maxAudioLength = 30 * time.Second
	maxTryText     = 500
	// A push token can be long.
	maxRecipient = 4096
)

type serviceKindBody struct {
	Kind      service.Kind          `json:"kind"`
	Providers []serviceProviderBody `json:"providers"`
}

type serviceProviderBody struct {
	Name     string          `json:"name"`
	Title    service.Text    `json:"title"`
	Purpose  service.Text    `json:"purpose"`
	Testable bool            `json:"testable"`
	Fields   []service.Field `json:"fields"`
}

type serviceState struct {
	Kind service.Kind `json:"kind"`
	// Providers says whether there is any that could be set up.
	Providers bool `json:"providers"`
	// Source is tenant, platform, development (the sender that the server's
	// configuration names) or none.
	Source string `json:"source"`
	// State is not_configured, disabled, untested, ok or failing.
	State string `json:"state"`
	// Provider and Reason are of the tenant's own, or of the platform's when
	// the platform is looking: a tenant is not told them of the platform's.
	Provider string     `json:"provider,omitempty"`
	Reason   string     `json:"reason,omitempty"`
	TestedAt *time.Time `json:"tested_at,omitempty"`
	OKSince  *time.Time `json:"ok_since,omitempty"`
}

type serviceFeature struct {
	Feature string `json:"feature"`
	Ready   bool   `json:"ready"`
	// Missing are the kinds, and "voice", that keep it from working.
	Missing []string `json:"missing"`
}

type servicesBody struct {
	// PlatformAllowed: the tenant may use the platform's services.
	PlatformAllowed bool             `json:"platform_allowed"`
	Kinds           []serviceState   `json:"kinds"`
	Features        []serviceFeature `json:"features"`
}

// features says which kinds each feature needs.
var features = []struct {
	name  string
	kinds []service.Kind
}{
	{"conversation", []service.Kind{service.ASR, service.LLM, service.TTS}},
	{"vision", []service.Kind{service.Vision}},
	{"voiceprint", []service.Kind{service.Speaker}},
	{"sms_sign_in", []service.Kind{service.SMS}},
	{"email", []service.Kind{service.Email}},
	{"push", []service.Kind{service.Push}},
}

func overviewOf(kind service.Kind, set serviceconf.Set, tenantView bool) serviceState {
	o := serviceState{Kind: kind, Providers: len(service.Providers(kind)) > 0, Source: "none", State: "not_configured"}
	if set.Source != serviceconf.None {
		o.Source = string(set.Source)
	}
	row := set.Default()
	if row == nil {
		if set.Source == serviceconf.Own {
			o.State = "disabled"
		}
		return o
	}
	status := statusOf(row)
	o.State, o.OKSince = status.State, status.OKSince
	if !tenantView || set.Source == serviceconf.Own {
		o.Provider, o.Reason, o.TestedAt = row.Provider, status.Reason, status.TestedAt
	}
	return o
}

func featuresOf(kinds []serviceState, noVoice bool) []serviceFeature {
	broken := map[service.Kind]bool{}
	for _, k := range kinds {
		broken[k.Kind] = k.State == "not_configured" || k.State == "disabled" || k.State == "failing"
	}
	var out []serviceFeature
	for _, f := range features {
		missing := []string{}
		for _, k := range f.kinds {
			if broken[k] {
				missing = append(missing, string(k))
			}
		}
		if f.name == "conversation" && noVoice && !broken[service.TTS] {
			missing = append(missing, "voice")
		}
		out = append(out, serviceFeature{Feature: f.name, Ready: len(missing) == 0, Missing: missing})
	}
	return out
}

func tenantOverview(c *Call, d *Deps) (servicesBody, error) {
	var out servicesBody
	ctx := c.Context()
	t, _, err := d.IAM.Tenant(ctx, c.Tenant)
	if err != nil {
		return out, err
	}
	out.PlatformAllowed = t.PlatformServices
	sets, err := serviceconf.Load(ctx, d.Infra.Store, service.Kinds()...)
	if err != nil {
		return out, err
	}
	for _, kind := range service.Kinds() {
		o := overviewOf(kind, sets[kind], true)
		if kind == service.SMS && o.Source == "none" && d.Infra.Config.SMS.Driver != "" {
			o.Source, o.State = "development", "untested"
		}
		out.Kinds = append(out.Kinds, o)
	}
	// Speaking needs a voice of the provider that would speak.
	var providers []string
	for _, row := range sets[service.TTS].Rows {
		providers = append(providers, row.Provider)
	}
	speaks, err := d.Infra.Store.Client(ctx).Voice.Query().
		Where(voice.Enabled(true), voice.OwnerUserIDIsNil(), voice.ProviderIn(providers...)).Exist(ctx)
	if err != nil {
		return out, err
	}
	out.Features = featuresOf(out.Kinds, !speaks)
	return out, nil
}

func platformOverview(c *Call, d *Deps) (servicesBody, error) {
	out := servicesBody{PlatformAllowed: true}
	rows, err := d.Infra.Store.Client(c.Context()).ProviderCredential.Query().Where(level(true)).
		Order(providercredential.ByID()).All(c.Context())
	if err != nil {
		return out, err
	}
	sets := map[service.Kind]serviceconf.Set{}
	for _, r := range rows {
		kind := service.Kind(r.Kind)
		set := sets[kind]
		set.Source = serviceconf.Platform
		if r.Enabled {
			set.Rows = append(set.Rows, r)
		}
		sets[kind] = set
	}
	for _, kind := range service.Kinds() {
		set := sets[kind]
		if kind == service.Vision && len(set.Rows) == 0 {
			set = sets[service.LLM]
		}
		o := overviewOf(kind, set, false)
		if o.State == "not_configured" && set.Source == serviceconf.Platform {
			o.State = "disabled"
		}
		out.Kinds = append(out.Kinds, o)
	}
	out.Features = featuresOf(out.Kinds, false)
	return out, nil
}

// readAudio decodes a recording sent as a base64 WAV file.
func readAudio(encoded string) ([]int16, error) {
	refused := rest.Field("audio", iam.InvalidFormat)
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, refused
	}
	wav, err := audio.ReadWAV(bytes.NewReader(raw))
	if err != nil || wav.SampleRate <= 0 {
		return nil, refused
	}
	pcm := wav.Mono()
	if time.Duration(len(pcm))*time.Second/time.Duration(wav.SampleRate) > maxAudioLength {
		return nil, rest.Field("audio", iam.TooLong)
	}
	if pcm, err = audio.Resample(pcm, wav.SampleRate, serviceconf.TryRate); err != nil || len(pcm) == 0 {
		return nil, refused
	}
	return pcm, nil
}

// writeAudio encodes what was synthesised; empty for none.
func writeAudio(pcm []int16) (string, error) {
	if len(pcm) == 0 {
		return "", nil
	}
	var b bytes.Buffer
	if err := audio.WriteWAV(&b, &audio.WAV{SampleRate: serviceconf.TryRate, Channels: 1, Samples: pcm}); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b.Bytes()), nil
}

type testRequest struct {
	CredentialID *string        `json:"credential_id"`
	Kind         *string        `json:"kind"`
	Provider     *string        `json:"provider"`
	Config       jsontext.Value `json:"config"`
	Secret       *string        `json:"secret"`
	To           *string        `json:"to"`
	Voice        *string        `json:"voice"`
	Language     *string        `json:"language"`
	Audio        *string        `json:"audio"`

	id       *uuid.UUID
	settings map[string]any
}

func (b *testRequest) Validate(f *rest.Fields) {
	b.id = bodyID(f, "credential_id", b.CredentialID)
	if b.id == nil {
		f.Required("kind", b.Kind)
		f.Required("provider", b.Provider)
	}
	if b.Secret != nil && len(*b.Secret) > maxSecret {
		f.Add("secret", iam.TooLong)
	}
	if b.To != nil {
		f.Length("to", *b.To, 0, maxRecipient)
	}
	if b.Voice != nil {
		f.Length("voice", *b.Voice, 0, 200)
	}
	if v := value(b.Language); v != "" && core.ParseLanguage(v) != v {
		f.Add("language", iam.InvalidFormat)
	}
	if raw := object(f, "config", b.Config); raw != nil {
		switch {
		case len(raw) > maxSettings:
			f.Add("config", iam.TooLong)
		case json.Unmarshal(raw, &b.settings) != nil:
			f.Add("config", iam.InvalidFormat)
		case hasSecretName(b.settings):
			f.Add("config", iam.NotAllowed)
		}
	}
}

type testBody struct {
	OK bool `json:"ok"`
	// Reason is set when the test failed; Message is what the service said.
	Reason     string `json:"reason,omitempty"`
	Message    string `json:"message,omitempty"`
	DurationMS int64  `json:"duration_ms"`
	FirstMS    int64  `json:"first_ms,omitempty"`
	TooSlow    bool   `json:"too_slow,omitempty"`
	// Text is what was recognised or answered; Audio what was synthesised, a
	// base64 WAV file.
	Text  string `json:"text,omitempty"`
	Audio string `json:"audio,omitempty"`
	// Saved: the stored values were tested, and the result is their status.
	Saved    bool      `json:"saved"`
	TestedAt time.Time `json:"tested_at"`
}

// limitCalls bounds the calls to outside services, of an account and of its
// tenant.
func limitCalls(c *Call, d *Deps) error {
	if err := d.IAM.Limit(c.Context(), "service-test", c.Account.ID.String(), testsPerMinute, time.Minute); err != nil {
		return err
	}
	if err := d.IAM.Limit(c.Context(), "service-test-hour", c.Account.ID.String(), testsPerHour, time.Hour); err != nil {
		return err
	}
	if c.Tenant == uuid.Nil {
		return nil
	}
	return d.IAM.Limit(c.Context(), "service-test-tenant", c.Tenant.String(), testsPerTenantHour, time.Hour)
}

// testCredential makes one small real call with stored or typed values.
func testCredential(c *Call, d *Deps, platform bool) (rest.Response, error) {
	var in testRequest
	if err := c.Decode(&in); err != nil {
		return rest.Response{}, err
	}
	if d.Probe == nil {
		return rest.Response{}, errors.New("adminapi: no test of services is configured")
	}
	ctx := c.Context()
	client := d.Infra.Store.Client(ctx)

	var row *ent.ProviderCredential
	kind, name := value(in.Kind), value(in.Provider)
	id := uuid.New()
	if in.id != nil {
		id = *in.id
		var err error
		row, err = client.ProviderCredential.Query().Where(level(platform), providercredential.ID(id)).Only(ctx)
		if err != nil {
			return rest.Response{}, rest.Visible(err, credentialNotFound)
		}
		if kind != "" && kind != string(row.Kind) {
			return rest.Response{}, rest.Field("kind", iam.NotAllowed)
		}
		if name != "" && name != row.Provider {
			return rest.Response{}, rest.Field("provider", iam.NotAllowed)
		}
		kind, name = string(row.Kind), row.Provider
	}
	if !service.Kind(kind).Valid() {
		return rest.Response{}, rest.Field("kind", iam.NotAllowed)
	}
	description, described := service.Lookup(service.Kind(kind), name)
	if !described || !description.Testable {
		return rest.Response{}, rest.Field("provider", iam.NotAllowed)
	}
	allowed := mayAddress(d, c.Account.Role)
	if err := checkAddresses(allowed, platform, kind, name, in.settings); err != nil {
		return rest.Response{}, err
	}

	// What is tested: the typed values over the stored ones. The settings say
	// where the secret is sent, so whoever types them must know it.
	settings, secret := in.settings, value(in.Secret)
	if row != nil {
		if in.settings != nil && in.Secret == nil && len(row.Secret) > 0 {
			return rest.Response{}, rest.Field("secret", iam.Required)
		}
		if settings == nil {
			settings = row.Config
		} else if !allowed {
			settings = maps.Clone(settings)
			keepAddresses(kind, name, settings, row.Config)
		}
		if in.Secret == nil && len(row.Secret) > 0 {
			if d.OpenSecret == nil {
				return rest.Response{}, errors.New("adminapi: no way to open secrets is configured")
			}
			var err error
			if secret, err = d.OpenSecret(row); err != nil {
				return rest.Response{}, err
			}
		}
	}
	if settings == nil {
		settings = map[string]any{}
	}
	if err := checkForm(kind, name, settings, secret != "", !platform); err != nil {
		return rest.Response{}, err
	}
	if err := check(c, d, CredentialCheck{TenantID: c.Tenant, ID: id, Kind: kind, Provider: name,
		Config: settings, Secret: &secret}); err != nil {
		return rest.Response{}, err
	}

	probe := serviceconf.ProbeInput{To: strings.TrimSpace(value(in.To)), Voice: value(in.Voice), Language: value(in.Language)}
	switch service.Kind(kind) {
	case service.Email:
		// To the operator's own address unless another is typed.
		if probe.To == "" && c.Account.Email != nil {
			probe.To = *c.Account.Email
		}
		if probe.To == "" {
			return rest.Response{}, rest.Field("to", iam.Required)
		}
	case service.SMS, service.Push:
		if probe.To == "" {
			return rest.Response{}, rest.Field("to", iam.Required)
		}
	case service.TTS:
		if probe.Voice == "" && !platform {
			voices, err := client.Voice.Query().Where(voice.Enabled(true), voice.OwnerUserIDIsNil(), voice.Provider(name)).
				Order(voice.ByID()).Limit(1).All(ctx)
			if err != nil {
				return rest.Response{}, err
			}
			if len(voices) > 0 {
				probe.Voice = voices[0].ProviderVoiceID
			}
		}
	}
	if v := value(in.Audio); v != "" {
		pcm, err := readAudio(v)
		if err != nil {
			return rest.Response{}, err
		}
		probe.Audio = pcm
	}
	if probe.Language == "" {
		probe.Language = core.ParseLanguage(c.Header("Accept-Language"))
	}
	if err := limitCalls(c, d); err != nil {
		return rest.Response{}, err
	}

	raw, err := json.Marshal(settings)
	if err != nil {
		return rest.Response{}, err
	}
	result := d.Probe(ctx, service.Kind(kind), name, service.Config{Settings: raw, Secret: secret, Platform: platform}, probe)

	out := testBody{OK: result.Reason == "", Reason: string(result.Reason), Message: result.Message,
		DurationMS: result.Duration.Milliseconds(),
		FirstMS:    result.First.Milliseconds(), TooSlow: result.TooSlow, Text: result.Text,
		Saved: row != nil && in.settings == nil && in.Secret == nil, TestedAt: time.Now().UTC().Truncate(time.Microsecond)}
	if out.Audio, err = writeAudio(result.Audio); err != nil {
		return rest.Response{}, err
	}
	// The call has been made: record it even if the operator has gone.
	done, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	err = d.Infra.Store.WithTx(done, func(ctx context.Context, client *ent.Client) error {
		if out.Saved {
			// Only if the values are still the ones that were tested.
			u := client.ProviderCredential.UpdateOneID(row.ID).
				Where(level(platform), providercredential.UpdatedAt(row.UpdatedAt)).
				SetTestedAt(out.TestedAt).SetTestReason(out.Reason).SetUpdatedAt(row.UpdatedAt)
			switch {
			case !out.OK:
				u.ClearOkSince()
			case row.OkSince == nil:
				u.SetOkSince(out.TestedAt)
			}
			if err := u.Exec(ctx); ent.IsNotFound(err) {
				out.Saved = false
			} else if err != nil {
				return err
			}
		}
		e := event(c, "service.test", "provider_credential", uuid.Nil,
			map[string]any{"kind": kind, "provider": name, "reason": out.Reason})
		if row != nil {
			e.TargetID = row.ID
		}
		e.Failed = !out.OK
		return d.IAM.Audit(ctx, e)
	})
	if err != nil {
		return rest.Response{}, err
	}
	return rest.OK(out)
}

type tryRequest struct {
	AgentID  *string `json:"agent_id"`
	Language *string `json:"language"`
	Text     *string `json:"text"`
	Audio    *string `json:"audio"`

	agent *uuid.UUID
}

func (b *tryRequest) Validate(f *rest.Fields) {
	b.agent = bodyID(f, "agent_id", b.AgentID)
	if strings.TrimSpace(value(b.Text)) == "" && value(b.Audio) == "" {
		f.Add("text", iam.Required)
	}
	if b.Text != nil {
		f.Length("text", *b.Text, 0, maxTryText)
	}
	if v := value(b.Language); v != "" && core.ParseLanguage(v) != v {
		f.Add("language", iam.InvalidFormat)
	}
}

type tryStageBody struct {
	Stage service.Kind `json:"stage"`
	// Source is tenant or platform. Provider and Message are left out for the
	// platform's.
	Source     string `json:"source"`
	Provider   string `json:"provider,omitempty"`
	DurationMS int64  `json:"duration_ms"`
	FirstMS    int64  `json:"first_ms,omitempty"`
	TooSlow    bool   `json:"too_slow,omitempty"`
	OK         bool   `json:"ok"`
	Reason     string `json:"reason,omitempty"`
	Message    string `json:"message,omitempty"`
}

type tryBody struct {
	Heard   string         `json:"heard"`
	Reply   string         `json:"reply"`
	Stages  []tryStageBody `json:"stages"`
	TooSlow bool           `json:"too_slow,omitempty"`
	Audio   string         `json:"audio,omitempty"`
}

func tryConversation(c *Call, d *Deps) (rest.Response, error) {
	var in tryRequest
	if err := c.Decode(&in); err != nil {
		return rest.Response{}, err
	}
	if d.Try == nil {
		return rest.Response{}, errors.New("adminapi: no trial of conversations is configured")
	}
	input := serviceconf.TryInput{Text: value(in.Text), Language: value(in.Language)}
	if in.agent != nil {
		input.AgentID = *in.agent
	}
	if v := value(in.Audio); v != "" {
		var err error
		if input.Audio, err = readAudio(v); err != nil {
			return rest.Response{}, err
		}
	}
	if err := limitCalls(c, d); err != nil {
		return rest.Response{}, err
	}
	result, err := d.Try(c.Context(), input)
	if errors.Is(err, serviceconf.ErrNoCharacter) {
		return rest.Response{}, rest.E(http.StatusNotFound, templateNotFound)
	}
	if err != nil {
		return rest.Response{}, err
	}
	out := tryBody{Heard: result.Heard, Reply: result.Reply, Stages: []tryStageBody{}, TooSlow: result.TooSlow}
	failed := ""
	for _, s := range result.Stages {
		stage := tryStageBody{Stage: s.Stage, Source: string(serviceconf.Own), Provider: s.Provider,
			DurationMS: s.Duration.Milliseconds(), FirstMS: s.First.Milliseconds(), TooSlow: s.TooSlow, OK: s.Reason == "", Reason: string(s.Reason), Message: s.Message}
		if s.Platform {
			stage.Source, stage.Provider, stage.Message = string(serviceconf.Platform), "", ""
		}
		if s.Reason != "" {
			failed = string(s.Stage)
		}
		out.Stages = append(out.Stages, stage)
	}
	if out.Audio, err = writeAudio(result.Audio); err != nil {
		return rest.Response{}, err
	}
	// Nothing of what was said is recorded.
	e := event(c, "service.try", "provider_credential", uuid.Nil, map[string]any{"failed_stage": failed})
	e.Failed = failed != ""
	if err := d.IAM.Audit(context.WithoutCancel(c.Context()), e); err != nil {
		return rest.Response{}, err
	}
	return rest.OK(out)
}

type systemComponent struct {
	Component string `json:"component"`
	Driver    string `json:"driver"`
	Healthy   bool   `json:"healthy"`
}

type systemBody struct {
	Components []systemComponent `json:"components"`
}

// system says which drivers run and whether they answer, and nothing of where
// they are.
func system(c *Call, d *Deps) systemBody {
	ctx, cancel := context.WithTimeout(c.Context(), 3*time.Second)
	defer cancel()
	failing := map[string]bool{}
	var ready *infra.ReadyError
	if err := d.Infra.Ready(ctx); errors.As(err, &ready) {
		for _, name := range ready.Components() {
			failing[name] = true
		}
	}
	if d.TSDB != nil && d.TSDB.Ping(ctx) != nil {
		failing["tsdb"] = true
	}
	cfg := d.Infra.Config
	out := systemBody{}
	for _, p := range [][2]string{
		{"store", cfg.Store.Driver}, {"bus", cfg.Bus.Driver}, {"kv", cfg.KV.Driver},
		{"blob", cfg.Blob.Driver}, {"tsdb", cfg.TSDB.Driver},
	} {
		out.Components = append(out.Components, systemComponent{Component: p[0], Driver: p[1], Healthy: !failing[p[0]]})
	}
	return out
}

func serviceCatalog() []serviceKindBody {
	var out []serviceKindBody
	for _, kind := range service.Kinds() {
		k := serviceKindBody{Kind: kind, Providers: []serviceProviderBody{}}
		for _, p := range service.Providers(kind) {
			k.Providers = append(k.Providers, serviceProviderBody{Name: p.Name, Title: p.Title, Purpose: p.Purpose,
				Testable: p.Testable, Fields: append([]service.Field{}, slices.Clone(p.Fields)...)})
		}
		out = append(out, k)
	}
	return out
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.TenantOrPlatform(http.MethodGet, "/services/catalog", iam.CredentialRead, func(c *Call) (rest.Response, error) {
			return rest.OK(struct {
				Kinds []serviceKindBody `json:"kinds"`
			}{serviceCatalog()})
		})
		rt.Tenant(http.MethodGet, "/services", iam.CredentialRead, func(c *Call) (rest.Response, error) {
			out, err := tenantOverview(c, d)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})
		rt.Platform(http.MethodGet, "/platform/services", iam.PlatformServiceManage, func(c *Call) (rest.Response, error) {
			out, err := platformOverview(c, d)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})
		rt.Platform(http.MethodGet, "/platform/system", iam.PlatformServiceManage, func(c *Call) (rest.Response, error) {
			return rest.OK(system(c, d))
		})
		rt.Tenant(http.MethodPost, "/provider-credentials/test", iam.CredentialManage, func(c *Call) (rest.Response, error) {
			return testCredential(c, d, false)
		}, rest.MaxBody(maxAudioBody))
		rt.Platform(http.MethodPost, "/platform/provider-credentials/test", iam.PlatformServiceManage, func(c *Call) (rest.Response, error) {
			return testCredential(c, d, true)
		}, rest.MaxBody(maxAudioBody))
		rt.Tenant(http.MethodPost, "/services/try", iam.CredentialManage, func(c *Call) (rest.Response, error) {
			return tryConversation(c, d)
		}, rest.MaxBody(maxAudioBody))
	})
}
