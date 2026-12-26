package api_test

import (
	"bytes"
	"math"
	"mime/multipart"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	ttsfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/tts/fake"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/auditlog"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/voiceclone"
)

// speech is a recording with the pauses that speech has.
func speech(t *testing.T, length time.Duration) []byte {
	t.Helper()
	const rate = 16000
	pcm := make([]int16, int(length.Seconds()*rate))
	for i := range pcm {
		if i/(rate/2)%3 != 2 {
			pcm[i] = int16(8000 * math.Sin(float64(i)*0.2))
		}
	}
	var b bytes.Buffer
	require.NoError(t, audio.WriteWAV(&b, &audio.WAV{SampleRate: rate, Channels: 1, Samples: pcm}))
	return b.Bytes()
}

// cloneForm is the body of POST /voices/clone; change replaces members.
func cloneForm(t *testing.T, recording []byte, change map[string]string) ([]byte, string) {
	t.Helper()
	fields := map[string]string{"name": "Mum", "language": "zh-CN", "consent": "true"}
	for k, v := range change {
		fields[k] = v
	}
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	part, err := m.CreateFormFile("audio", "recording.wav")
	require.NoError(t, err)
	_, err = part.Write(recording)
	require.NoError(t, err)
	for k, v := range fields {
		require.NoError(t, m.WriteField(k, v))
	}
	require.NoError(t, m.Close())
	return b.Bytes(), m.FormDataContentType()
}

// cloningVendor gives the tenant a synthesiser that clones voices.
func (w *world) cloningVendor() *ttsfake.Account {
	name := uuid.NewString()
	w.db().ProviderCredential.Create().SetKind(providercredential.KindTts).SetProvider("fake").SetName("clone").
		SetConfig(map[string]any{"clone_account": name, "per_char_ms": 1}).SaveX(w.f.ctx)
	return ttsfake.AccountNamed(name)
}

// worker does what the worker role does for cloned voices.
func (w *world) worker(t *testing.T) *voiceclone.Service {
	t.Helper()
	s, err := voiceclone.New(blobtrash.Bin{Store: w.s, Blob: w.e.Blob}, credentialOptions().OpenSecret(w.e.Sealer),
		voice.CloneOpener(provider.Env{}),
		voiceclone.Options{Poll: time.Nanosecond, Now: time.Now})
	require.NoError(t, err)
	return s
}

func TestAppVoiceCloning(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{})
		a, _ := w.parent("mum@example.com")

		// Without a vendor that clones, the feature is not there.
		require.NotContains(t, a.do("GET", "/brand", nil).JSON["features"], "voice_clone")
		b, contentType := cloneForm(t, speech(t, 12*time.Second), nil)
		expect(t, a.do("POST", "/voices/clone", b, "Content-Type", contentType), 403, "app.feature_disabled")

		w.cloningVendor()
		r := a.do("GET", "/brand", nil)
		require.Contains(t, r.JSON["features"], "voice_clone")
		require.EqualValues(t, 3, r.JSON["voice_clone_limit"])

		header := []string{"Content-Type", contentType, "Idempotency-Key", "clone-0001"}
		made := expect(t, a.do("POST", "/voices/clone", b, header...), 202, "")
		require.Equal(t, "training", made.String("status"))
		require.Nil(t, made.JSON["sample_url"])
		require.NotEmpty(t, made.String("consented_at"))
		id := made.String("id")
		// The same request again, with another boundary, is the same voice.
		again, againType := cloneForm(t, speech(t, 12*time.Second), nil)
		require.Equal(t, id, expect(t, a.do("POST", "/voices/clone", again, "Content-Type", againType,
			"Idempotency-Key", "clone-0001"), 202, "").String("id"))

		agent := expect(t, a.do("POST", "/agents", body{"name": "x", "persona_prompt": "x"}), 201, "").String("id")
		expect(t, a.do("PATCH", "/agents/"+agent, body{"voice_id": id}), 422, "agent.voice_unavailable")

		worker := w.worker(t)
		for range 2 {
			require.NoError(t, worker.Run(t.Context()))
			time.Sleep(time.Millisecond)
		}
		got := expect(t, a.do("GET", "/voices/"+id, nil), 200, "")
		require.Equal(t, "ready", got.String("status"))
		require.NotEmpty(t, got.String("sample_url"))
		kept := w.e.Blob.Keys()
		require.Len(t, kept, 5, "the recording is gone: the sample and the fillers stay")
		require.Len(t, slices.DeleteFunc(kept, func(k string) bool { return strings.Contains(k, "recording") }), 5)
		expect(t, a.do("PATCH", "/agents/"+agent, body{"voice_id": id}), 200, "")

		// Nobody else sees it.
		dad, _ := w.parent("dad@example.com")
		expect(t, dad.do("GET", "/voices/"+id, nil), 404, "voice.not_found")
		expect(t, dad.do("DELETE", "/voices/"+id, nil), 404, "voice.not_found")
		require.Empty(t, list(dad.do("GET", "/voices?kind=cloned", nil)))

		expect(t, a.do("DELETE", "/voices/"+id, nil), 204, "")
		require.Empty(t, w.e.Blob.Keys())
		require.Nil(t, expect(t, a.do("GET", "/agents/"+agent, nil), 200, "").JSON["voice_id"])
		for _, action := range []string{"voice.clone", "voice.delete"} {
			e := w.db().AuditLog.Query().Where(auditlog.Action(action)).OnlyX(w.f.ctx)
			require.Empty(t, e.Detail, "audit entries hold no content")
		}

		// Deleting the account takes the voices, also one in training.
		b, contentType = cloneForm(t, speech(t, 12*time.Second), nil)
		expect(t, a.do("POST", "/voices/clone", b, "Content-Type", contentType), 202, "")
		require.NotEmpty(t, w.e.Blob.Keys())
		// And the voiceprints of the family with them.
		member := expect(t, a.do("POST", "/members", body{"name": "Mum", "role": "adult"}), 201, "").String("id")
		expect(t, a.enrol(t, member, 300), 200, "")
		expect(t, a.do("DELETE", "/me", nil), 204, "")
		require.Empty(t, w.e.Blob.Keys())
		require.Zero(t, w.db().Voice.Query().CountX(w.f.ctx))
		require.Zero(t, w.db().Voiceprint.Query().CountX(w.f.ctx))
		require.Zero(t, w.db().FamilyMember.Query().CountX(w.f.ctx))
		require.NoError(t, worker.Run(t.Context()))
	})
}

func TestTheNameOfAClonedVoiceIsModerated(t *testing.T) {
	parallel(t)
	w := newWorld(t, storetest.New(t), apitest.Options{})
	a, _ := w.parent("mum@example.com")
	w.cloningVendor()
	b, ct := cloneForm(t, speech(t, 12e9), map[string]string{"name": apitest.Refused})
	r := a.do("POST", "/voices/clone", b, "Content-Type", ct)
	expect(t, r, 422, "agent.content_rejected")
}
