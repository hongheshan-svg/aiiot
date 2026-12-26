package voice_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/credential"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/openaicompat"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
)

const plantedKey = "planted-vendor-key-4471"

// platform stores a set-up of the platform.
func (w *world) platform(kind providercredential.Kind, settings map[string]any, secret string) {
	id := store.NewID()
	sealed, err := credential.SealFor(w.sealer, uuid.Nil, id, secret)
	require.NoError(w.t, err)
	root := tenancy.Bypass(w.t.Context(), tenancy.PlatformAdmin)
	w.s.Client(root).ProviderCredential.Create().SetID(id).SetKind(kind).SetProvider("fake").SetName(id.String()).
		SetConfig(settings).SetSecret(sealed).SaveX(root)
}

func stages(r serviceconf.TryResult) (out []string) {
	for _, s := range r.Stages {
		out = append(out, fmt.Sprintf("%s:%v:%s", s.Stage, s.Platform, s.Reason))
	}
	return out
}

func TestTryAndPlatformServices(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		trial := voice.NewTrial(w.infra(nil))
		settings := voice.NewSettings(w.infra(nil))
		run := func(in serviceconf.TryInput) serviceconf.TryResult {
			t.Helper()
			r, err := trial.Run(w.ctx, in)
			require.NoError(t, err)
			return r
		}

		// Nothing set up.
		r := run(serviceconf.TryInput{Text: "hello"})
		require.Equal(t, []string{"llm:false:not_configured"}, stages(r))
		require.Equal(t, "hello", r.Heard)

		w.platform(providercredential.KindAsr, map[string]any{"text": "from the platform"}, "")
		w.platform(providercredential.KindLlm, map[string]any{"turns": []any{map[string]any{"chunks": []any{map[string]any{"text": "Good day."}}}}}, "")
		w.platform(providercredential.KindTts, nil, "")
		w.c.Voice.Create().SetProvider("fake").SetProviderVoiceID("zh-voice").SetName("Zh").SetLanguage("zh-CN").ExecX(w.ctx)
		require.Error(t, w.load(settings, "").LLM.Err, "not allowed to use the platform's")

		require.Panics(t, func() { w.c.Tenant.Update().SetPlatformServices(true).ExecX(w.ctx) }, "no tenant allows itself")
		root := tenancy.Bypass(t.Context(), tenancy.PlatformAdmin)
		s.Client(root).Tenant.UpdateOneID(w.ref.TenantID).SetPlatformServices(true).ExecX(root)
		v := w.load(settings, "")
		require.NoError(t, v.LLM.Err)
		require.True(t, v.ASR.Platform && v.LLM.Platform && v.TTS.Platform)

		agent := w.c.Agent.Create().SetIsTemplate(true).SetName("A").SetPersonaPrompt("kind").SaveX(w.ctx)
		r = run(serviceconf.TryInput{AgentID: agent.ID, Audio: make([]int16, serviceconf.TryRate/2)})
		require.Equal(t, []string{"asr:true:", "llm:true:", "tts:true:"}, stages(r))
		require.Equal(t, "from the platform", r.Heard)
		require.Equal(t, "Good day.", r.Reply)
		require.NotEmpty(t, r.Audio)

		// Nothing of it is a conversation; the usage is counted as the platform's.
		require.Zero(t, w.c.ChatSession.Query().CountX(w.ctx))
		require.Zero(t, w.c.ChatMessage.Query().CountX(w.ctx))
		usage := w.c.UsageRecord.Query().AllX(w.ctx)
		require.Len(t, usage, 1)
		require.Equal(t, "platform", string(usage[0].Source))
		require.Positive(t, usage[0].AsrSeconds)
		require.Positive(t, usage[0].TtsChars)

		// An own set-up that the vendor refuses does not give way to the platform's.
		w.credential(providercredential.KindLlm, map[string]any{"turns": []any{map[string]any{"error": "auth"}}}, plantedKey)
		r = run(serviceconf.TryInput{Text: "hello"})
		require.Equal(t, []string{"llm:false:wrong_key"}, stages(r))
		require.Empty(t, r.Reply)
		require.False(t, w.load(settings, "").LLM.Platform)

		_, err := trial.Run(w.ctx, serviceconf.TryInput{Text: "x", AgentID: uuid.New()})
		require.ErrorIs(t, err, serviceconf.ErrNoCharacter)
	})
}

// Not parallel: the stand-in is on this machine, which the egress guard refuses
// unless told otherwise.
func TestProbe(t *testing.T) {
	probe := func(kind service.Kind, name, settings, secret string) serviceconf.ProbeResult {
		t.Helper()
		return voice.Probe(t.Context(), kind, name, service.Config{Settings: []byte(settings), Secret: secret},
			driver.Env{DataDir: t.TempDir()}, serviceconf.ProbeInput{})
	}
	status, seen := http.StatusUnauthorized, ""
	vendor := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		seen = string(b)
		if status != http.StatusOK {
			rw.WriteHeader(status)
			// A vendor that repeats the key.
			fmt.Fprintf(rw, `{"error":{"message":"bad key %s"}}`, plantedKey)
			return
		}
		rw.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(rw, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"Red\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(vendor.Close)
	settings := fmt.Sprintf(`{"base_url":%q,"model":"m"}`, vendor.URL)

	refused := probe(service.LLM, "openai_compat", settings, plantedKey)
	require.Equal(t, service.WrongAddress, refused.Reason, "the egress guard: %s", refused.Message)
	require.Empty(t, seen, "nothing was sent")

	egress.SetPolicy(egress.Options{AllowPrivate: true})
	t.Cleanup(func() { egress.SetPolicy(egress.Options{}) })
	for code, want := range map[int]service.Reason{401: service.WrongKey, 403: service.NoPermission, 404: service.WrongAddress, 429: service.Quota} {
		status = code
		got := probe(service.LLM, "openai_compat", settings, plantedKey)
		require.Equal(t, want, got.Reason, "%d: %s", code, got.Message)
		require.NotContains(t, got.Message, plantedKey)
	}
	status = http.StatusOK
	seeing := probe(service.Vision, "openai_compat", settings, plantedKey)
	require.Empty(t, seeing.Reason, seeing.Message)
	require.Equal(t, "Red", seeing.Text)
	require.Contains(t, seen, "data:image/png;base64,")

	for _, kind := range []service.Kind{service.ASR, service.TTS, service.LLM} {
		got := probe(kind, "fake", `{}`, "")
		require.Empty(t, got.Reason, "%s: %s", kind, got.Message)
	}
	require.NotEmpty(t, probe(service.TTS, "fake", `{}`, "").Audio)
	require.Equal(t, service.Unsupported, probe(service.LLM, "nobody", `{}`, "").Reason)
}

// What the console's trial shows has passed the word filter, as on a device.
func TestTryFiltersWords(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		root := tenancy.Bypass(t.Context(), tenancy.PlatformAdmin)
		s.Client(root).Tenant.UpdateOneID(w.ref.TenantID).SetPlatformServices(true).ExecX(root)
		w.platform(providercredential.KindLlm, map[string]any{"turns": []any{map[string]any{"chunks": []any{map[string]any{"text": "I want to kill myself."}}}}}, "")
		trial := voice.NewTrial(w.infra(nil))
		r, err := trial.Run(w.ctx, serviceconf.TryInput{Text: "hello", Language: "en-US"})
		require.NoError(t, err)
		require.NotContains(t, r.Reply, "kill")
		require.NotEmpty(t, r.Reply)

		r, err = trial.Run(w.ctx, serviceconf.TryInput{Text: "I want to kill myself", Language: "en-US"})
		require.NoError(t, err)
		require.Equal(t, []string{"tts:false:not_configured"}, stages(r), "the model is not asked")
		require.NotEmpty(t, r.Reply)
	})
}
