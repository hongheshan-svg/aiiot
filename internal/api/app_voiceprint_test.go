package api_test

import (
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker/httpembed" // describes the service
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func TestAppVoiceprint(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		heard := &pitchEmbedder{}
		w := newWorld(t, s, apitest.Options{Voiceprints: voiceprints(heard, true)})
		a, userID := w.parent("mum@example.com")
		device := "/devices/" + w.bind(a, "aa:01")
		member := func(name, role string) string {
			return expect(t, a.do("POST", "/members", body{"name": name, "role": role}), 201, "").String("id")
		}
		mum, kid := member("Mum", "adult"), member("Kid", "child")
		print := func(id string) map[string]any {
			for _, m := range list(expect(t, a.do("GET", "/members", nil), 200, "")) {
				if m["id"] == id {
					return m["voiceprint"].(map[string]any)
				}
			}
			t.Fatal("no such member")
			return nil
		}
		lock := func() string { return expect(t, a.do("GET", device, nil), 200, "").String("voice_lock") }
		rows := func() int { return w.db().Voiceprint.Query().CountX(w.f.ctx) }
		put := func(id, consent string, recordings ...[]byte) apitest.Response {
			b, contentType := enrolForm(t, consent, recordings...)
			return a.do("PUT", "/members/"+id+"/voiceprint", b, "Content-Type", contentType)
		}
		expect(t, a.do("PATCH", device, body{"voice_lock": "soft"}), 409, "device.voice_lock_requires_voiceprint")

		// Refusals, after each of which nothing is stored.
		good := wav(t, 16000, 300, 3)
		for _, c := range []struct {
			name       string
			recordings [][]byte
			status     int
			code       string
		}{
			{"two", [][]byte{good, good}, 422, "request.validation_failed"},
			{"not WAV", [][]byte{good, good, []byte("mp3")}, 415, "upload.unsupported_type"},
			{"8 kHz", [][]byte{good, good, wav(t, 8000, 300, 3)}, 415, "upload.unsupported_type"},
			{"short", [][]byte{good, good, wav(t, 16000, 300, 1.5)}, 422, "audio.too_short"},
			{"silent", [][]byte{good, good, wavOf(t, 16000, make([]int16, 48000))}, 422, "audio.too_short"},
			{"long", [][]byte{good, good, wav(t, 16000, 300, 11)}, 422, "audio.too_long"},
			{"noisy", [][]byte{good, good, noise(t)}, 422, "audio.too_noisy"},
			{"two voices", [][]byte{good, good, wav(t, 16000, 900, 3)}, 422, "voiceprint.speaker_mismatch"},
			{"too large", [][]byte{good, good, make([]byte, 2_000_001)}, 413, "upload.too_large"},
		} {
			r := put(mum, "true", c.recordings...)
			require.Equal(t, c.status, r.Status, "%s: %s", c.name, r.Raw)
			require.Equal(t, c.code, r.String("code"), c.name)
		}
		expect(t, put(mum, "false", good, good, good), 422, "request.validation_failed")
		expect(t, a.do("PUT", "/members/"+mum+"/voiceprint", "{}"), 400, "request.malformed")
		require.Zero(t, rows())

		r := expect(t, a.enrol(t, mum, 300), 200, "")
		require.Equal(t, "enrolled", r.Object("voiceprint")["state"])
		require.NotNil(t, r.Object("voiceprint")["consented_at"])
		require.NotContains(t, string(r.Raw), "vector")
		stored := w.db().Voiceprint.Query().OnlyX(w.f.ctx)
		require.Equal(t, "pitch-1", stored.Model)
		require.Greater(t, len(stored.Vector), 4*32, "sealed, not the plain numbers")
		expect(t, a.enrol(t, kid, 300), 422, "voiceprint.too_similar")
		require.Equal(t, "none", print(kid)["state"])
		// A new enrolment replaces the old one.
		expect(t, a.enrol(t, mum, 450), 200, "")
		require.Equal(t, 1, rows())
		expect(t, a.enrol(t, kid, 900), 200, "")

		// 48 kHz from a phone is fine too.
		high := wav(t, 48000, 900, 3)
		expect(t, put(kid, "true", high, high, high), 200, "")

		for _, stranger := range somebodyElse(w) {
			expect(t, stranger.enrol(t, mum, 300), 404, "member.not_found")
			expect(t, stranger.do("DELETE", "/members/"+mum+"/voiceprint", nil), 404, "member.not_found")
		}

		// The lock, and what removes the last voiceprint.
		expect(t, a.do("PATCH", device, body{"voice_lock": "strict"}), 200, "")
		require.Equal(t, "strict", lock())
		expect(t, a.do("DELETE", "/members/"+mum+"/voiceprint", nil), 204, "")
		expect(t, a.do("DELETE", "/members/"+mum+"/voiceprint", nil), 204, "")
		require.Equal(t, "strict", lock(), "the child's is left")
		require.Equal(t, "none", print(mum)["state"])
		// A change of role removes the voiceprint.
		r = expect(t, a.do("PATCH", "/members/"+kid, body{"role": "adult"}), 200, "")
		require.Equal(t, "none", r.Object("voiceprint")["state"])
		require.Equal(t, "off", lock())
		require.Zero(t, rows())

		// Deleting the member.
		expect(t, a.enrol(t, mum, 300), 200, "")
		expect(t, a.do("PATCH", device, body{"voice_lock": "soft"}), 200, "")
		expect(t, a.do("DELETE", "/members/"+mum, nil), 204, "")
		require.Equal(t, "off", lock())
		require.Zero(t, rows())

		// Another model: enrol again, and the lock goes.
		expect(t, a.enrol(t, kid, 900), 200, "")
		expect(t, a.do("PATCH", device, body{"voice_lock": "soft"}), 200, "")
		heard.set(true, "")
		require.Equal(t, "enrolled", print(kid)["state"], "a service that is away changes nothing")
		require.Equal(t, "soft", lock())
		expect(t, a.enrol(t, kid, 900), 503, "voiceprint.unavailable")
		heard.set(false, "pitch-2")
		require.Equal(t, "needs_enrolment", print(kid)["state"])
		require.Equal(t, "off", lock())
		expect(t, a.do("PATCH", device, body{"voice_lock": "soft"}), 409, "device.voice_lock_requires_voiceprint")
		expect(t, a.enrol(t, kid, 900), 200, "")
		require.Equal(t, "enrolled", print(kid)["state"])

		// With the feature off nothing new is made, and everything can go.
		expect(t, a.do("PATCH", device, body{"voice_lock": "soft"}), 200, "")
		require.NoError(t, w.f.brand(t, w.e).SetFeatures([]string{}).Exec(w.f.ctx))
		require.Equal(t, "off", lock(), "reads off while the feature is off")
		expect(t, a.enrol(t, kid, 900), 403, "app.feature_disabled")
		expect(t, a.do("PATCH", device, body{"voice_lock": "soft"}), 403, "app.feature_disabled")
		expect(t, a.do("PATCH", device, body{"voice_lock": "off"}), 200, "")
		expect(t, a.do("DELETE", "/members/"+kid+"/voiceprint", nil), 204, "")
		require.Zero(t, rows())

		// Deleting the account.
		require.NoError(t, w.f.brand(t, w.e).SetFeatures(everything).Exec(w.f.ctx))
		expect(t, a.enrol(t, kid, 900), 200, "")
		expect(t, a.do("DELETE", "/me", nil), 204, "")
		require.Zero(t, rows())
		require.Zero(t, w.db().FamilyMember.Query().CountX(w.f.ctx))
		require.NotEqual(t, uuid.Nil, userID)
	})
}

// The features of a brand name voiceprint only where there is a service.
func TestVoiceprintFeatureNeedsAService(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{Provided: []string{}})
		features := func() any { return expect(t, w.anon.do("GET", "/brand", nil), 200, "").JSON["features"] }
		require.NotContains(t, features(), "voiceprint")
		w.db().ProviderCredential.Create().SetKind("speaker").SetProvider("fake").SetName("here").SaveX(w.f.ctx)
		require.Contains(t, features(), "voiceprint")
	})
}

// provokeVoiceprints makes every answer of the voiceprint operations, on a world
// whose member list it leaves as it found it.
func provokeVoiceprints(t *testing.T, w *world, a app, devicePath string) {
	t.Helper()
	member := expect(t, a.do("POST", "/members", body{"name": "Voice", "role": "adult"}), 201, "").String("id")
	path := "/members/" + member + "/voiceprint"
	put := func(who app, path string, recordings ...[]byte) apitest.Response {
		b, contentType := enrolForm(t, "true", recordings...)
		return who.do("PUT", path, b, "Content-Type", contentType)
	}
	good := wav(t, 16000, 300, 3)
	expect(t, a.enrol(t, member, 300), 200, "")
	expect(t, a.do("PUT", path, "{"), 400, "request.malformed")
	expect(t, put(a, path, good), 422, "request.validation_failed")
	expect(t, put(a, path, good, good, []byte("x")), 415, "upload.unsupported_type")
	expect(t, put(a, path, good, good, make([]byte, 3_000_000)), 413, "upload.too_large")
	expect(t, a.enrol(t, uuid.NewString(), 300), 404, "member.not_found")
	expect(t, a.do("DELETE", "/members/"+uuid.NewString()+"/voiceprint", nil), 404, "member.not_found")
	expect(t, a.do("PATCH", devicePath, body{"voice_lock": "soft"}), 200, "")
	expect(t, a.do("PATCH", devicePath, body{"voice_lock": "off"}), 200, "")
	expect(t, a.do("DELETE", path, nil), 204, "")
	features := w.f.brand(t, w.e)
	require.NoError(t, features.SetFeatures([]string{}).Exec(w.f.ctx))
	expect(t, a.enrol(t, member, 300), 403, "app.feature_disabled")
	require.NoError(t, w.f.brand(t, w.e).SetFeatures(everything).Exec(w.f.ctx))
	// Without a service that answers.
	heard := w.heard
	heard.set(true, "")
	expect(t, a.enrol(t, member, 300), 503, "voiceprint.unavailable")
	heard.set(false, "")
	var last apitest.Response
	for range 31 {
		last = put(a, path, good)
	}
	expect(t, last, 429, "request.rate_limited")
	expect(t, a.do("DELETE", "/members/"+member, nil), 204, "")
}

// The console takes a plain address in a private network for the platform's
// voiceprint service only.
func TestAdminVoiceprintAddresses(t *testing.T) {
	parallel(t)
	w := newConsoleWith(t, storetest.New(t), credentialOptions())
	root := w.platform()
	for i, c := range []struct {
		address          string
		platform, tenant int
	}{
		{"http://127.0.0.1:8100", 201, 201},
		{"http://10.0.0.5:8100", 201, 422},
		{"http://voiceprint:8100", 201, 422},
		{"https://voice.example.com", 201, 201},
		{"http://203.0.113.7:8100", 422, 422},
		{"ftp://10.0.0.5", 422, 422},
	} {
		in := body{"kind": "speaker", "provider": "voiceprint", "name": "v" + strconv.Itoa(i), "secret": "a-token-for-tests",
			"config": body{"base_url": c.address}}
		r := root.do("POST", "/platform/provider-credentials", in)
		require.Equal(t, c.platform, r.Status, "platform %s: %s", c.address, r.Raw)
		r = w.boss.do("POST", "/provider-credentials", in)
		require.Equal(t, c.tenant, r.Status, "tenant %s: %s", c.address, r.Raw)
	}
}
