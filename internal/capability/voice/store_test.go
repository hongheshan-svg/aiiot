package voice_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/app"
	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/credential"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/tts/fake"

	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/token"
	"github.com/hongheshan-svg/aiiot/internal/httpserver"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	entvoice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voice"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

func init() { protocol.Register(gatewaytest.Protocol, gatewaytest.New) }

// world is a tenant with a toy.
type world struct {
	t      *testing.T
	ctx    context.Context
	s      *store.Store
	c      *ent.Client
	sealer *crypto.Sealer
	device *ent.Device
	ref    core.DeviceRef
}

func newWorld(t *testing.T, s *store.Store) *world {
	ctx := storetest.Tenant(t, s)
	sealer, err := crypto.NewSealer(make([]byte, 32))
	require.NoError(t, err)
	w := &world{t: t, ctx: ctx, s: s, c: s.Client(ctx), sealer: sealer}
	p := w.c.Product.Create().SetKey("toy-" + uuid.NewString()).SetName("Toy").SetCategory("ai_toy").
		SetProtocol(gatewaytest.Protocol).SetCapabilities([]string{voice.Name}).SaveX(ctx)
	w.device = w.c.Device.Create().SetProductID(p.ID).SetDeviceKey("k").SetStatus("active").SaveX(ctx)
	w.ref = core.DeviceRef{TenantID: w.device.TenantID, ProductID: p.ID, DeviceID: w.device.ID, Epoch: core.Epoch(w.device.CredentialEpoch)}
	return w
}

func (w *world) credential(kind providercredential.Kind, settings map[string]any, secret string, languages ...string) *ent.ProviderCredential {
	id := store.NewID()
	sealed, err := credential.Seal(w.sealer, w.ref.TenantID, id, secret)
	require.NoError(w.t, err)
	return w.c.ProviderCredential.Create().SetID(id).SetKind(kind).SetProvider("fake").SetName(id.String()).
		SetConfig(settings).SetSecret(sealed).SetLanguages(languages).SaveX(w.ctx)
}

func (w *world) infra(cfg *config.Config) *infra.Infra {
	return &infra.Infra{
		Config: cfg, Log: slog.New(slog.DiscardHandler), Store: w.s, Sealer: w.sealer,
		Bus: infratest.NewBus(), KV: infratest.NewKV(), Blob: infratest.NewBlob(""),
	}
}

func (w *world) load(s voice.Settings, language string) *voice.SettingsValue {
	w.t.Helper()
	v, err := s.Load(w.ctx, w.ref, language)
	require.NoError(w.t, err)
	return v
}

func TestSettings(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		settings := voice.NewSettings(w.infra(nil))

		// Nothing is configured: no error, but no vendors either.
		v := w.load(settings, "")
		require.Error(t, v.ASR.Err)
		require.Error(t, v.LLM.Err)
		require.Error(t, v.TTS.Err)
		require.Equal(t, "zh-CN", v.Language, "the tenant's")
		require.Equal(t, "Asia/Shanghai", v.Zone.String())

		zh := w.credential(providercredential.KindAsr, map[string]any{"text": "zh"}, "s1", "zh-CN")
		w.credential(providercredential.KindAsr, map[string]any{"text": "en"}, "s2", "en-US", "en-GB")
		w.credential(providercredential.KindLlm, nil, "s3")
		w.credential(providercredential.KindTts, nil, "s4")
		w.c.Voice.Create().SetProvider("fake").SetProviderVoiceID("zh-voice").SetName("Zh").SetLanguage("zh-CN").ExecX(w.ctx)
		en := w.c.Voice.Create().SetProvider("fake").SetProviderVoiceID("en-voice").SetName("En").SetLanguage("en-US").SaveX(w.ctx)
		mine := w.c.Voice.Create().SetProvider("fake").SetProviderVoiceID("cloned-1").SetName("Mine").SetLanguage("en-US").SaveX(w.ctx)

		chinese := w.load(settings, "")
		require.NoError(t, chinese.ASR.Err)
		require.Equal(t, "zh-voice", chinese.Voice)

		// The device's language, in a variety that nobody lists.
		english := w.load(settings, "en-AU")
		require.Equal(t, "en-AU", english.Language)
		require.Equal(t, "en-voice", english.Voice)
		require.NotSame(t, chinese.ASR.Provider, english.ASR.Provider)
		require.Same(t, english.ASR.Provider, w.load(settings, "en-US").ASR.Provider, "providers are shared")

		// The product's agent, then the device's own.
		a := w.c.Agent.Create().SetIsTemplate(true).SetName("A").SetLanguage("en-GB").SetVoiceID(mine.ID).SaveX(w.ctx)
		w.c.VoiceProductSetting.Create().SetProductID(w.ref.ProductID).SetDefaultAgentID(a.ID).ExecX(w.ctx)
		v = w.load(settings, "zh-CN")
		require.Equal(t, "A", v.AgentName)
		require.Equal(t, "en-GB", v.Language, "the agent's wins")
		require.Equal(t, "cloned-1", v.Voice)
		own := w.c.Agent.Create().SetIsTemplate(true).SetName("B").SetLanguage("").SetVoiceID(en.ID).SetMemoryEnabled(false).SaveX(w.ctx)
		w.c.VoiceDeviceSetting.Create().SetDeviceID(w.ref.DeviceID).SetAgentID(own.ID).ExecX(w.ctx)
		v = w.load(settings, "en-US")
		require.Equal(t, "B", v.AgentName)
		require.Equal(t, "en-US", v.Language)
		require.False(t, v.Remember)

		// Settings without a character fall back to the product's.
		w.c.VoiceDeviceSetting.Update().ClearAgentID().ExecX(w.ctx)
		require.Equal(t, "A", w.load(settings, "en-US").AgentName)
		w.c.VoiceDeviceSetting.Update().SetAgentID(own.ID).ExecX(w.ctx)

		// A disabled voice is replaced by another of the language.
		w.c.Voice.UpdateOneID(en.ID).SetEnabled(false).ExecX(w.ctx)
		require.Equal(t, "cloned-1", w.load(settings, "en-US").Voice)

		// A changed credential takes effect; one sealed for another row does not.
		before := w.load(settings, "zh-CN").ASR.Provider
		zh.Update().SetConfig(map[string]any{"text": "new"}).ExecX(w.ctx)
		require.NotSame(t, before, w.load(settings, "zh-CN").ASR.Provider)
		moved, err := credential.Seal(w.sealer, w.ref.TenantID, uuid.New(), "s1")
		require.NoError(t, err)
		zh.Update().SetSecret(moved).ExecX(w.ctx)
		require.Error(t, w.load(settings, "zh-CN").ASR.Err)
	})
}

func TestArchive(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		a := voice.NewArchive(s)
		agent := w.c.Agent.Create().SetIsTemplate(true).SetName("A").SaveX(w.ctx)
		key := voice.MemoryKey{DeviceID: w.ref.DeviceID, AgentID: agent.ID}
		start := time.Now().UTC().Truncate(time.Second)
		save := func(c voice.Chat, user, answer string) []voice.Entry {
			e := []voice.Entry{
				{ID: store.NewID(), At: start, Role: chatmessage.RoleUser, Text: user},
				{ID: store.NewID(), At: start, Role: chatmessage.RoleAssistant, Text: answer, Latency: map[string]int64{"first_frame": 700}},
			}
			require.NoError(t, a.SaveTurn(w.ctx, c, e))
			return e
		}
		first := voice.Chat{ID: store.NewID(), Key: key, StartedAt: start}
		e := save(first, "one", "1")
		require.NoError(t, a.SaveTurn(w.ctx, first, e), "again")
		require.NoError(t, a.SaveSummary(w.ctx, first, key, "Counts."))
		require.NoError(t, a.EndChat(w.ctx, first, start.Add(time.Minute)))
		second := voice.Chat{ID: store.NewID(), Key: key, StartedAt: start}
		save(second, "two", "2")
		save(second, "three", "Let's not talk about that. What else would you like to do?")

		m, err := a.Recall(w.ctx, key, 10)
		require.NoError(t, err)
		require.Equal(t, voice.Memory{Summary: "Counts.", Recent: []voice.Exchange{{User: "one", Assistant: "1"}, {User: "two", Assistant: "2"}}}, m)
		row := w.c.ChatSession.GetX(w.ctx, first.ID)
		require.Equal(t, 1, row.TurnCount)
		require.True(t, start.Add(time.Minute).Equal(*row.EndedAt))
		require.EqualValues(t, 700, w.c.ChatMessage.GetX(w.ctx, e[1].ID).LatencyMs["first_frame"])

		// Others remember nothing of it.
		for _, k := range []voice.MemoryKey{{DeviceID: key.DeviceID}, {DeviceID: key.DeviceID, AgentID: agent.ID, UserID: uuid.New()}} {
			m, err := a.Recall(w.ctx, k, 10)
			require.NoError(t, err)
			require.Empty(t, m)
		}
		other := storetest.Tenant(t, s)
		m, err = a.Recall(other, key, 10)
		require.NoError(t, err)
		require.Empty(t, m)

		// The agent is deleted while it talks.
		gone := voice.Chat{ID: store.NewID(), Key: voice.MemoryKey{DeviceID: key.DeviceID, AgentID: uuid.New()}, StartedAt: start}
		save(gone, "still", "here")
		require.Nil(t, w.c.ChatSession.GetX(w.ctx, gone.ID).AgentID)
	})
}

func TestUsage(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		a := voice.NewArchive(s)
		var wg sync.WaitGroup
		errs := make([]error, 8)
		for i := range errs {
			wg.Go(func() {
				errs[i] = a.AddUsage(w.ctx, w.ref.DeviceID, "2026-03-01", voice.Usage{RecognizedSeconds: 1.5, SynthesizedCharacters: 10, InputTokens: 100, OutputTokens: 5})
			})
		}
		wg.Wait()
		require.NoError(t, errors.Join(errs...))
		require.NoError(t, a.AddUsage(w.ctx, w.ref.DeviceID, "2026-03-02", voice.Usage{InputTokens: 1}))
		rows := w.c.UsageRecord.Query().Order(ent.Asc("day")).AllX(w.ctx)
		require.Len(t, rows, 2)
		require.InDelta(t, 12, rows[0].AsrSeconds, 1e-9)
		require.EqualValues(t, 80, rows[0].TtsChars)
		require.EqualValues(t, 800, rows[0].LlmInputTokens)
		require.EqualValues(t, 40, rows[0].LlmOutputTokens)
	})
}

// From the socket of the device to the database and back, in real time and with
// nothing replaced but the vendors.
func TestEndToEnd(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		w.credential(providercredential.KindAsr, map[string]any{"text": "What do rabbits eat?"}, "s")
		w.credential(providercredential.KindLlm, map[string]any{"turns": []map[string]any{{"chunks": []map[string]any{{"text": "😊 They eat fresh carrots."}}, "usage": map[string]any{"InputTokens": 9, "OutputTokens": 4}}}}, "s")
		w.credential(providercredential.KindTts, nil, "s")
		w.c.Voice.Create().SetProvider("fake").SetProviderVoiceID("v").SetName("V").SetLanguage("en-US").ExecX(w.ctx)
		w.c.Tenant.UpdateOneID(w.ref.TenantID).SetDefaultLocale("en-US").ExecX(tenancy.Bypass(w.ctx, tenancy.Background))

		cfg, err := config.Load("", config.WithEnviron([]string{"AIIOT_DATA_DIR=" + t.TempDir(), "AIIOT_HTTP__LISTEN=127.0.0.1:0"}))
		require.NoError(t, err)
		require.NoError(t, cfg.Prepare())
		inf := w.infra(cfg)
		srv, err := httpserver.New(inf)
		require.NoError(t, err)
		metrics := httpserver.NewMetrics()
		role, err := gateway.New(app.Host{Infra: inf, Router: srv.Router(), API: srv.API(), Metrics: metrics})
		require.NoError(t, err)
		require.NoError(t, role.Start(t.Context()))
		require.NoError(t, srv.Start(t.Context()))
		secret, err := cfg.Security.JWTSecretBytes()
		require.NoError(t, err)
		signer, err := token.NewSigner(secret)
		require.NoError(t, err)
		tok, err := signer.Issue(gatewaytest.Protocol, w.ref, time.Minute)
		require.NoError(t, err)

		ctx, cancel := context.WithTimeout(w.ctx, 30*time.Second)
		defer cancel()
		c, _, err := gatewaytest.Dial(ctx, "http://"+srv.Addr().String(), tok)
		require.NoError(t, err)
		require.NoError(t, c.Send(ctx, core.MediaOpen{Direction: core.Up, Mode: core.ListenManual}))
		for _, f := range tone(t, time.Second) {
			require.NoError(t, c.Send(ctx, core.MediaFrame{Payload: f}))
		}
		require.NoError(t, c.Send(ctx, core.MediaClose{Direction: core.Up}))
		var got []core.Message
		frames := 0
		for len(got) == 0 || got[len(got)-1] != (core.MediaClose{Direction: core.Down}) {
			m, err := c.Recv(ctx)
			require.NoError(t, err)
			if _, ok := m.(core.MediaFrame); ok {
				frames++
				continue
			}
			got = append(got, m)
		}
		require.Len(t, got, 6)
		require.Equal(t, core.Transcript{Role: core.RoleUser, Text: "What do rabbits eat?"}, got[0])
		require.Equal(t, "happy", got[2].(core.Emotion).Name)
		require.Equal(t, core.Transcript{Role: core.RoleAssistant, Text: "They eat fresh carrots."}, got[4])
		require.Greater(t, frames, 20)

		stop, cancelStop := context.WithTimeout(w.ctx, 15*time.Second)
		defer cancelStop()
		require.NoError(t, srv.Stop(stop))
		go func() {
			for {
				if _, err := c.Recv(ctx); err != nil {
					return
				}
			}
		}()
		require.NoError(t, role.Stop(stop))

		require.Equal(t, 2, w.c.ChatMessage.Query().CountX(w.ctx))
		chat := w.c.ChatSession.Query().OnlyX(w.ctx)
		require.NotNil(t, chat.EndedAt)
		require.Equal(t, w.ref.DeviceID, chat.DeviceID)
		u := w.c.UsageRecord.Query().OnlyX(w.ctx)
		require.EqualValues(t, 9, u.LlmInputTokens)
		require.InDelta(t, 1, u.AsrSeconds, 0.1)
		b, err := json.Marshal(w.c.ChatMessage.Query().Where(chatmessage.RoleEQ(chatmessage.RoleAssistant)).OnlyX(w.ctx).LatencyMs)
		require.NoError(t, err)
		t.Logf("latency: %s", b)
		families, err := metrics.Gather()
		require.NoError(t, err)
		stages := 0
		for _, f := range families {
			if f.GetName() == "aiiot_voice_stage_seconds" {
				stages = len(f.GetMetric())
			}
		}
		require.Greater(t, stages, 4)
	})
}

func tone(t *testing.T, d time.Duration) [][]byte {
	enc, err := audio.NewFrameEncoder(audio.FrameEncoderConfig{SampleRate: 16000, FrameDuration: 60 * time.Millisecond})
	require.NoError(t, err)
	defer enc.Close()
	pcm := make([]int16, int(d.Seconds()*16000))
	for i := range pcm {
		pcm[i] = int16(9000 * math.Sin(2*math.Pi*300*float64(i)/16000))
	}
	out, err := enc.Write(pcm)
	require.NoError(t, err)
	return out
}

// A cloned voice is heard only from the characters of its owner on their own
// toys, while it can be; otherwise a preset speaks.
func TestSettingsClonedVoice(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		settings := voice.NewSettings(w.infra(nil))
		account := w.credential(providercredential.KindTts, nil, "s")
		brand := w.c.Brand.Create().SetName("App").SetAppKey(uuid.NewString()).SetFeatures([]string{"voice_clone"}).SaveX(w.ctx)
		mum := w.c.EndUser.Create().SetEmail("mum@example.com").SaveX(w.ctx)
		other := w.c.EndUser.Create().SetEmail("other@example.com").SaveX(w.ctx)
		binding := w.c.DeviceBinding.Create().SetDeviceID(w.device.ID).SetUserID(mum.ID).SetRole(devicebinding.RoleOwner).SaveX(w.ctx)
		w.c.Voice.Create().SetProvider("fake").SetProviderVoiceID("preset").SetName("P").SetLanguage("en-US").ExecX(w.ctx)
		cloned := func(owner uuid.UUID, speaker string) *ent.Voice {
			return w.c.Voice.Create().SetProvider("fake").SetProviderVoiceID(speaker).SetName("Mum").SetLanguage("en-US").
				SetKind(entvoice.KindCloned).SetOwnerUserID(owner).SetStatus(entvoice.StatusReady).
				SetCredentialID(account.ID).SaveX(w.ctx)
		}
		// Somebody else's is never the default, however well it matches.
		theirs := cloned(other.ID, "theirs")
		require.Equal(t, "preset", w.load(settings, "en-US").Voice)

		mine := cloned(mum.ID, "mine")
		require.Equal(t, "preset", w.load(settings, "en-US").Voice, "a clone is only spoken when chosen")
		a := w.c.Agent.Create().SetOwnerUserID(mum.ID).SetName("A").SetVoiceID(mine.ID).SaveX(w.ctx)
		w.c.VoiceDeviceSetting.Create().SetDeviceID(w.ref.DeviceID).SetAgentID(a.ID).ExecX(w.ctx)

		v := w.load(settings, "en-US")
		require.Equal(t, "mine", v.Voice)
		require.True(t, v.Cloned)
		require.Equal(t, "preset", v.Fallback.Voice)
		require.Contains(t, v.VoiceKey, mine.ID.String(), "kept audio is not shared with the next voice of the slot")

		preset := func(why string) {
			t.Helper()
			v := w.load(settings, "en-US")
			require.Equal(t, "preset", v.Voice, why)
			require.False(t, v.Cloned, why)
		}
		a.Update().SetVoiceID(theirs.ID).ExecX(w.ctx)
		preset("another user's voice")
		a.Update().SetVoiceID(mine.ID).ExecX(w.ctx)
		brand.Update().SetFeatures(nil).ExecX(w.ctx)
		preset("feature off")
		brand.Update().SetFeatures([]string{"voice_clone"}).ExecX(w.ctx)
		mine.Update().SetStatus(entvoice.StatusTraining).ExecX(w.ctx)
		preset("not ready")
		mine.Update().SetStatus(entvoice.StatusReady).SetCredentialID(uuid.New()).ExecX(w.ctx)
		preset("the vendor has changed")
		mine.Update().SetCredentialID(account.ID).ExecX(w.ctx)
		require.Equal(t, "mine", w.load(settings, "en-US").Voice)
		w.c.DeviceBinding.DeleteOne(binding).ExecX(w.ctx)
		w.c.DeviceBinding.Create().SetDeviceID(w.device.ID).SetUserID(other.ID).SetRole(devicebinding.RoleOwner).ExecX(w.ctx)
		preset("the toy is somebody else's")
	})
}
