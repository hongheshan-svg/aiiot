package api_test

import (
	"bytes"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/agent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voice"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func names(t *testing.T, a app, path string, limit int) []string {
	return pages(t, a, path, limit, "name")
}

func TestAppAgents(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{})
		a, userID := w.parent("mum@example.com")
		t1 := w.db().Agent.Create().SetName("T1").SetIsTemplate(true).SetPersonaPrompt("secret of the tenant").SaveX(w.f.ctx)
		w.db().Agent.Create().SetName("T2").SetIsTemplate(true).ExecX(w.f.ctx)
		preset := w.preset("warm", "zh-CN", true)
		disabled := w.preset("gone", "zh-CN", false)
		clone := w.cloned(userID, "dads", voice.StatusReady)
		training := w.cloned(userID, "soon", voice.StatusTraining)

		in := body{"name": "Explorer", "persona_prompt": "Be kind.", "voice_id": preset.ID.String()}
		r := expect(t, a.do("POST", "/agents", in, "Idempotency-Key", "agent-0001"), 201, "")
		id := r.String("id")
		require.Equal(t, "", r.String("language"), "it follows the device")
		require.Equal(t, true, r.JSON["memory_enabled"])
		require.Equal(t, id, expect(t, a.do("POST", "/agents", in, "Idempotency-Key", "agent-0001"), 201, "").String("id"))
		expect(t, a.do("POST", "/agents", body{"name": "Other", "persona_prompt": "x"}, "Idempotency-Key", "agent-0001"), 409, "request.idempotency_conflict")
		expect(t, a.do("POST", "/agents", body{"name": "Second", "persona_prompt": "x", "voice_id": clone.ID.String()}), 201, "")
		expect(t, a.do("POST", "/agents", body{"name": "Third", "persona_prompt": "x"}), 201, "")

		for _, v := range []string{disabled.ID.String(), training.ID.String(), uuid.NewString()} {
			expect(t, a.do("POST", "/agents", body{"name": "x", "persona_prompt": "x", "voice_id": v}), 422, "agent.voice_unavailable")
		}
		for _, field := range []string{"name", "persona_prompt", "greeting", "description"} {
			in := body{"name": "x", "persona_prompt": "x", field: apitest.Refused}
			expect(t, a.do("POST", "/agents", in), 422, "agent.content_rejected")
			expect(t, a.do("PATCH", "/agents/"+id, body{field: apitest.Refused}), 422, "agent.content_rejected")
		}
		for _, bad := range []body{
			{"name": "x"}, {"persona_prompt": "x"}, {"name": strings.Repeat("x", 25), "persona_prompt": "x"},
			{"name": "x", "persona_prompt": "x", "language": "not a tag"}, {"name": "x", "persona_prompt": "x", "voice_id": "1"},
			{"name": "x", "persona_prompt": "x", "avatar_url": "https://example.com/a.png"},
		} {
			expect(t, a.do("POST", "/agents", bad), 422, "request.validation_failed")
		}

		// Own ones, newest first, then the templates in their order.
		want := []string{"Third", "Second", "Explorer", "T1", "T2"}
		for _, limit := range []int{1, 2, 3, 4, 100} {
			require.Equal(t, want, names(t, a, "/agents", limit), "limit %d", limit)
		}
		require.Equal(t, want[:3], names(t, a, "/agents?scope=mine", 2))
		require.Equal(t, want[3:], names(t, a, "/agents?scope=template", 1))
		expect(t, a.do("GET", "/agents?scope=any", nil), 422, "request.validation_failed")
		expect(t, a.do("GET", "/agents?cursor=junk", nil), 422, "request.validation_failed")

		r = expect(t, a.do("GET", "/agents/"+t1.ID.String(), nil), 200, "")
		require.Nil(t, r.JSON["persona_prompt"])
		require.Equal(t, "Be kind.", expect(t, a.do("GET", "/agents/"+id, nil), 200, "").String("persona_prompt"))
		expect(t, a.do("PATCH", "/agents/"+t1.ID.String(), body{"name": "x"}), 403, "agent.template_read_only")
		expect(t, a.do("DELETE", "/agents/"+t1.ID.String(), nil), 403, "agent.template_read_only")

		for _, stranger := range somebodyElse(w) {
			expect(t, stranger.do("GET", "/agents/"+id, nil), 404, "agent.not_found")
			expect(t, stranger.do("PATCH", "/agents/"+id, body{"name": "x"}), 404, "agent.not_found")
			expect(t, stranger.do("DELETE", "/agents/"+id, nil), 404, "agent.not_found")
			require.NotContains(t, names(t, stranger, "/agents", 100), "Explorer")
			expect(t, stranger.do("POST", "/agents", body{"name": "x", "persona_prompt": "x", "voice_id": clone.ID.String()}), 422, "agent.voice_unavailable")
		}

		r = expect(t, a.do("PATCH", "/agents/"+id, body{"voice_id": "", "language": "", "memory_enabled": false, "greeting": "Hi"}), 200, "")
		require.Nil(t, r.JSON["voice_id"])
		require.Equal(t, "", r.String("language"))
		require.Equal(t, false, r.JSON["memory_enabled"])
		expect(t, a.do("PATCH", "/agents/"+id, "{}"), 422, "request.validation_failed")

		for range 17 {
			expect(t, a.do("POST", "/agents", body{"name": "more", "persona_prompt": "x"}), 201, "")
		}
		expect(t, a.do("POST", "/agents", body{"name": "more", "persona_prompt": "x"}), 409, "agent.limit_reached")

		// The brand switches making characters off: deleting stays.
		require.NoError(t, w.f.brand(t, w.e).SetFeatures([]string{}).Exec(w.f.ctx))
		expect(t, a.do("POST", "/agents", body{"name": "x", "persona_prompt": "x"}), 403, "agent.customization_disabled")
		expect(t, a.do("PATCH", "/agents/"+id, body{"name": "x"}), 403, "agent.customization_disabled")

		deviceID := w.bind(a, "aa:01")
		require.NoError(t, w.f.brand(t, w.e).SetFeatures(everything).Exec(w.f.ctx))
		expect(t, a.do("PATCH", "/devices/"+deviceID, body{"agent_id": id}), 200, "")
		w.db().ChatSession.Create().SetDeviceID(uuid.MustParse(deviceID)).SetUserID(userID).SetAgentID(uuid.MustParse(id)).ExecX(w.f.ctx)
		expect(t, a.do("DELETE", "/agents/"+id, nil), 204, "")
		expect(t, a.do("DELETE", "/agents/"+id, nil), 404, "agent.not_found")
		require.Nil(t, expect(t, a.do("GET", "/devices/"+deviceID, nil), 200, "").JSON["agent"])
		require.Nil(t, list(expect(t, a.do("GET", "/devices/"+deviceID+"/sessions", nil), 200, ""))[0]["agent"])
	})
}

func TestAppBrandFeaturesByDefault(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		e := apitest.New(t, s, apitest.Options{})
		f := newTenant(t, e, "acme")
		r := expect(t, app{e: e, key: f.appKey}.do("GET", "/brand", nil), 200, "")
		require.Contains(t, r.JSON["features"], "custom_agents")
		require.NotContains(t, r.JSON["features"], "voiceprint")
	})
}

func TestAppMembers(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{})
		a, _ := w.parent("mum@example.com")
		r := expect(t, a.do("POST", "/members", body{"name": "  Ann ", "role": "child"}, "Idempotency-Key", "member-001"), 201, "")
		id := r.String("id")
		require.Equal(t, "Ann", r.String("name"))
		require.Equal(t, "none", r.Object("voiceprint")["state"])
		require.Equal(t, id, expect(t, a.do("POST", "/members", body{"name": "  Ann ", "role": "child"}, "Idempotency-Key", "member-001"), 201, "").String("id"))
		expect(t, a.do("POST", "/members", body{"name": apitest.Refused, "role": "child"}), 422, "member.content_rejected")
		expect(t, a.do("PATCH", "/members/"+id, body{"name": apitest.Refused}), 422, "member.content_rejected")
		for _, bad := range []body{{"name": "x"}, {"role": "child"}, {"name": " ", "role": "child"}, {"name": "x", "role": "cat"}} {
			expect(t, a.do("POST", "/members", bad), 422, "request.validation_failed")
		}
		r = expect(t, a.do("PATCH", "/members/"+id, body{"name": "Annie", "role": "adult"}), 200, "")
		require.Equal(t, "Annie", r.String("name"))
		require.Equal(t, "adult", r.String("role"))
		expect(t, a.do("PATCH", "/members/"+id, "{}"), 422, "request.validation_failed")

		for _, stranger := range somebodyElse(w) {
			require.Empty(t, list(expect(t, stranger.do("GET", "/members", nil), 200, "")))
			expect(t, stranger.do("PATCH", "/members/"+id, body{"name": "x"}), 404, "member.not_found")
			expect(t, stranger.do("DELETE", "/members/"+id, nil), 404, "member.not_found")
		}
		for range 9 {
			expect(t, a.do("POST", "/members", body{"name": "more", "role": "adult"}), 201, "")
		}
		expect(t, a.do("POST", "/members", body{"name": "more", "role": "adult"}), 409, "member.limit_reached")
		all := pages(t, a, "/members", 3, "id")
		require.Len(t, all, 10)
		require.Equal(t, id, all[0], "oldest first")

		require.NoError(t, w.f.brand(t, w.e).SetFeatures([]string{}).Exec(w.f.ctx))
		expect(t, a.do("POST", "/members", body{"name": "x", "role": "adult"}), 403, "app.feature_disabled")
		expect(t, a.do("PATCH", "/members/"+id, body{"name": "x"}), 403, "app.feature_disabled")
		require.Len(t, list(expect(t, a.do("GET", "/members", nil), 200, "")), 10)
		expect(t, a.do("DELETE", "/members/"+id, nil), 204, "")
		expect(t, a.do("DELETE", "/members/"+id, nil), 404, "member.not_found")
	})
}

// Without a voiceprint service, which is how the server runs now, members
// cannot be made whatever the brand says.
func TestAppMembersWithoutVoiceprint(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{Provided: []string{}})
		a, _ := w.parent("mum@example.com")
		expect(t, a.do("POST", "/members", body{"name": "Ann", "role": "child"}), 403, "app.feature_disabled")
		expect(t, a.do("GET", "/members", nil), 200, "")
	})
}

func TestAppSessions(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{})
		a, userID := w.parent("mum@example.com")
		id := w.bind(a, "aa:01")
		deviceID := uuid.MustParse(id)
		template := w.db().Agent.Create().SetName("Story").SetIsTemplate(true).SaveX(w.f.ctx)
		var ids []string
		for range 3 {
			c := w.db().ChatSession.Create().SetDeviceID(deviceID).SetUserID(userID).SetAgent(template).SetTurnCount(1).SaveX(w.f.ctx)
			ids = append([]string{c.ID.String()}, ids...)
		}
		// Of an earlier owner: nobody bound now sees it.
		_, earlierID := w.parent("earlier@example.com")
		old := w.db().ChatSession.Create().SetDeviceID(deviceID).SetUserID(earlierID).SaveX(w.f.ctx)

		require.Equal(t, ids, pages(t, a, "/devices/"+id+"/sessions", 2, "id"))
		path := "/sessions/" + ids[0]
		session := uuid.MustParse(ids[0])
		_, err := w.e.Blob.Put(t.Context(), "audio/1.wav", bytes.NewReader([]byte("wave")), 4, blob.PutOptions{})
		require.NoError(t, err)
		w.db().ChatMessage.Create().SetSessionID(session).SetRole(chatmessage.RoleUser).SetText("hello").SetAudioKey("audio/1.wav").ExecX(w.f.ctx)
		w.db().ChatMessage.Create().SetSessionID(session).SetRole(chatmessage.RoleTool).SetText(`{"raw":1}`).SetToolName("set_volume").ExecX(w.f.ctx)
		w.db().ChatMessage.Create().SetSessionID(session).SetRole(chatmessage.RoleAssistant).SetText("hi").SetEmotion("happy").ExecX(w.f.ctx)

		r := expect(t, a.do("GET", path, nil), 200, "")
		require.Equal(t, template.ID.String(), r.Object("agent")["id"])
		r = expect(t, a.do("GET", path+"/messages", nil), 200, "")
		m := list(r)
		require.Len(t, m, 3)
		require.Equal(t, "hello", m[0]["text"])
		require.True(t, strings.HasPrefix(m[0]["audio_url"].(string), "https://files.example.com/"))
		require.Equal(t, "", m[1]["text"], "what a tool returned is not shown")
		require.Nil(t, m[1]["audio_url"])
		require.Len(t, pages(t, a, path+"/messages", 2, "id"), 3)
		expect(t, a.do("GET", "/sessions/"+old.ID.String(), nil), 404, "chat.session_not_found")

		for _, stranger := range somebodyElse(w) {
			expect(t, stranger.do("GET", path, nil), 404, "chat.session_not_found")
			expect(t, stranger.do("GET", path+"/messages", nil), 404, "chat.session_not_found")
			expect(t, stranger.do("DELETE", path, nil), 404, "chat.session_not_found")
		}

		dad, dadID := w.parent("dad@example.com")
		w.member(id, dadID)
		// A member sees what was said since joining.
		require.Empty(t, pages(t, dad, "/devices/"+id+"/sessions", 10, "id"))
		expect(t, dad.do("GET", path, nil), 404, "chat.session_not_found")
		later := w.db().ChatSession.Create().SetDeviceID(deviceID).SetUserID(userID).SaveX(w.f.ctx)
		require.Equal(t, []string{later.ID.String()}, pages(t, dad, "/devices/"+id+"/sessions", 10, "id"))
		expect(t, dad.do("GET", "/sessions/"+later.ID.String(), nil), 200, "")
		expect(t, dad.do("DELETE", "/sessions/"+later.ID.String(), nil), 403, "device.owner_required")

		expect(t, a.do("DELETE", path, nil), 204, "")
		expect(t, a.do("GET", path, nil), 404, "chat.session_not_found")
		require.Zero(t, w.db().ChatMessage.Query().CountX(w.f.ctx))
		_, err = w.e.Blob.Stat(t.Context(), "audio/1.wav")
		require.Error(t, err, "the recording goes with it")
	})
}

func TestAppVoices(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{})
		a, userID := w.parent("mum@example.com")
		p1 := w.preset("P1", "zh-CN", true)
		w.preset("P2", "en-US", true)
		off := w.preset("P3", "zh-CN", false)
		c1 := w.cloned(userID, "C1", voice.StatusFailed)
		c2 := w.cloned(userID, "C2", voice.StatusReady)

		want := []string{"C2", "C1", "P1", "P2"}
		for _, limit := range []int{1, 2, 3, 10} {
			require.Equal(t, want, names(t, a, "/voices", limit), "limit %d", limit)
		}
		require.Equal(t, want[:2], names(t, a, "/voices?kind=cloned", 1))
		require.Equal(t, want[2:], names(t, a, "/voices?kind=preset", 1))
		require.Equal(t, []string{"P2"}, names(t, a, "/voices?language=en", 10))
		require.Equal(t, []string{"C2", "C1", "P1"}, names(t, a, "/voices?language=zh-CN", 2))
		expect(t, a.do("GET", "/voices?kind=other", nil), 422, "request.validation_failed")
		expect(t, a.do("GET", "/voices?language=%21", nil), 422, "request.validation_failed")

		r := expect(t, a.do("GET", "/voices/"+c2.ID.String(), nil), 200, "")
		require.NotEmpty(t, r.String("sample_url"))
		require.Equal(t, "neutral", r.String("gender"))
		r = expect(t, a.do("GET", "/voices/"+c1.ID.String(), nil), 200, "")
		require.Equal(t, "audio_unusable", r.String("failure_code"))
		require.Nil(t, r.JSON["sample_url"])
		expect(t, a.do("GET", "/voices/"+off.ID.String(), nil), 404, "voice.not_found")

		for _, stranger := range somebodyElse(w) {
			expect(t, stranger.do("GET", "/voices/"+c2.ID.String(), nil), 404, "voice.not_found")
			expect(t, stranger.do("DELETE", "/voices/"+c2.ID.String(), nil), 404, "voice.not_found")
			require.NotContains(t, names(t, stranger, "/voices", 10), "C2")
		}

		mine := w.db().Agent.Create().SetName("Mine").SetOwnerUserID(userID).SetVoiceID(c2.ID).SaveX(w.f.ctx)
		require.NoError(t, w.f.brand(t, w.e).SetFeatures([]string{"custom_agents"}).Exec(w.f.ctx))
		require.Len(t, names(t, a, "/voices", 10), 4, "cloned voices are listed with cloning off")
		expect(t, a.do("POST", "/agents", body{"name": "x", "persona_prompt": "x", "voice_id": c2.ID.String()}), 422, "agent.voice_unavailable")
		expect(t, a.do("DELETE", "/voices/"+p1.ID.String(), nil), 403, "voice.preset_read_only")
		expect(t, a.do("DELETE", "/voices/"+c2.ID.String(), nil), 204, "")
		expect(t, a.do("GET", "/voices/"+c2.ID.String(), nil), 404, "voice.not_found")
		require.Nil(t, w.db().Agent.Query().Where(agent.ID(mine.ID)).OnlyX(w.f.ctx).VoiceID)
		_, err := w.e.Blob.Stat(t.Context(), "samples/C2.mp3")
		require.Error(t, err)
	})
}

// objectKey is the key of the object behind the address of an upload.
func (w *world) objectKey(address string) string {
	w.t.Helper()
	_, fragment, _ := strings.Cut(address, "#")
	return w.db().ImageUpload.GetX(w.f.ctx, uuid.MustParse(fragment)).BlobKey
}

func TestAppImages(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{})
		a, userID := w.parent("mum@example.com")
		r := expect(t, a.upload(t, pngImage(t, 2000, 500), "Idempotency-Key", "upload-001"), 201, "")
		address := r.String("url")
		key := w.objectKey(address)
		obj, _, err := w.e.Blob.Get(t.Context(), key)
		require.NoError(t, err)
		cfg, format, err := image.DecodeConfig(obj)
		require.NoError(t, err)
		require.NoError(t, obj.Close())
		require.Equal(t, "jpeg", format)
		require.Equal(t, [2]int{1024, 256}, [2]int{cfg.Width, cfg.Height})
		// The boundary of the form differs, the file does not.
		require.Equal(t, address, expect(t, a.upload(t, pngImage(t, 2000, 500), "Idempotency-Key", "upload-001"), 201, "").String("url"))
		expect(t, a.upload(t, pngImage(t, 10, 10), "Idempotency-Key", "upload-001"), 409, "request.idempotency_conflict")

		expect(t, a.upload(t, []byte("GIF89a, not one of them")), 415, "upload.unsupported_type")
		expect(t, a.upload(t, []byte("\x89PNG\r\n\x1a\nbroken")), 415, "upload.unsupported_type")
		expect(t, a.upload(t, make([]byte, 5<<20+1)), 413, "upload.too_large")
		expect(t, a.upload(t, make([]byte, 6<<20)), 413, "upload.too_large")
		b, contentType := form(t, "picture", pngImage(t, 10, 10))
		expect(t, a.do("POST", "/uploads/images", b, "Content-Type", contentType), 422, "request.validation_failed")
		expect(t, a.do("POST", "/uploads/images", body{}), 400, "request.malformed")

		// An avatar is an upload of one's own.
		r = expect(t, a.do("PATCH", "/me", body{"avatar_url": address}), 200, "")
		require.Equal(t, key, w.objectKey(r.String("avatar_url")))
		require.Equal(t, key, w.objectKey(expect(t, a.do("GET", "/me", nil), 200, "").String("avatar_url")))
		agentID := expect(t, a.do("POST", "/agents", body{"name": "x", "persona_prompt": "x", "avatar_url": address}), 201, "").String("id")
		r = expect(t, a.do("POST", "/members", body{"name": "x", "role": "child", "avatar_url": address}), 201, "")
		require.Equal(t, key, w.objectKey(r.String("avatar_url")))
		other, _ := w.parent("other@example.com")
		expect(t, other.do("PATCH", "/me", body{"avatar_url": address}), 422, "request.validation_failed")
		expect(t, a.do("PATCH", "/me", body{"avatar_url": "https://example.com/tracker.png"}), 422, "request.validation_failed")
		require.Nil(t, expect(t, a.do("PATCH", "/me", body{"avatar_url": ""}), 200, "").JSON["avatar_url"])

		// What nothing refers to goes after a day, with the next upload.
		unused := w.objectKey(expect(t, a.upload(t, pngImage(t, 10, 10)), 201, "").String("url"))
		w.e.Clock.Advance(25 * time.Hour)
		a = w.anon.as(expect(t, w.anon.do("POST", "/auth/email/login", body{"email": "mum@example.com", "password": userPassword}), 200, ""))
		expect(t, a.upload(t, pngImage(t, 11, 11)), 201, "")
		_, err = w.e.Blob.Stat(t.Context(), unused)
		require.Error(t, err)
		_, err = w.e.Blob.Stat(t.Context(), key)
		require.NoError(t, err, "an agent still uses it")
		expect(t, a.do("DELETE", "/agents/"+agentID, nil), 204, "")

		require.Equal(t, 1, w.db().EndUser.Query().Where(enduser.ID(userID)).CountX(w.f.ctx))
		var last apitest.Response
		for range 31 {
			last = a.upload(t, pngImage(t, 5, 5))
		}
		expect(t, last, 429, "request.rate_limited")
	})
}

func TestAppDeleteAccount(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{})
		a, userID := w.parent("mum@example.com")
		dad, dadID := w.parent("dad@example.com")
		id := w.bind(a, "aa:01")
		w.member(id, dadID)
		theirs := w.bind(dad, "aa:02")
		w.member(theirs, userID)

		address := expect(t, a.upload(t, pngImage(t, 20, 20)), 201, "").String("url")
		expect(t, a.do("PATCH", "/me", body{"avatar_url": address}), 200, "")
		clone := w.cloned(userID, "C1", voice.StatusReady)
		agentID := expect(t, a.do("POST", "/agents", body{"name": "x", "persona_prompt": "x", "voice_id": clone.ID.String()}), 201, "").String("id")
		expect(t, a.do("PATCH", "/devices/"+id, body{"agent_id": agentID}), 200, "")
		expect(t, a.do("POST", "/members", body{"name": "Ann", "role": "child"}), 201, "")
		_, err := w.e.Blob.Put(t.Context(), "audio/1.wav", bytes.NewReader([]byte("wave")), 4, blob.PutOptions{})
		require.NoError(t, err)
		chat := w.db().ChatSession.Create().SetDeviceID(uuid.MustParse(id)).SetUserID(userID).SaveX(w.f.ctx)
		w.db().ChatMessage.Create().SetSession(chat).SetRole(chatmessage.RoleUser).SetAudioKey("audio/1.wav").ExecX(w.f.ctx)
		kept := w.db().ChatSession.Create().SetDeviceID(uuid.MustParse(theirs)).SetUserID(dadID).SaveX(w.f.ctx)
		second := w.anon.as(expect(t, w.anon.do("POST", "/auth/email/login", body{"email": "mum@example.com", "password": userPassword}), 200, ""))

		avatarKey := w.objectKey(address)
		expect(t, a.do("DELETE", "/me", nil), 204, "")
		for _, gone := range []app{a, second} {
			expect(t, gone.do("GET", "/me", nil), 401, "auth.token_invalid")
		}
		expect(t, w.anon.do("POST", "/auth/email/login", body{"email": "mum@example.com", "password": userPassword}), 422, "auth.invalid_credentials")

		u := w.db().EndUser.GetX(w.f.ctx, userID)
		require.Equal(t, enduser.StatusDeleted, u.Status)
		require.Nil(t, u.Email)
		require.Nil(t, u.Phone)
		require.Nil(t, u.PasswordHash)
		require.Empty(t, u.Nickname+u.AvatarURL+u.Locale+u.Country)
		require.Zero(t, w.db().Agent.Query().CountX(w.f.ctx))
		require.Zero(t, w.db().Voice.Query().CountX(w.f.ctx))
		require.Zero(t, w.db().FamilyMember.Query().CountX(w.f.ctx))
		require.Zero(t, w.db().ImageUpload.Query().CountX(w.f.ctx))
		require.Zero(t, w.db().ChatMessage.Query().CountX(w.f.ctx))
		require.Equal(t, []uuid.UUID{kept.ID}, w.db().ChatSession.Query().IDsX(w.f.ctx))
		for _, key := range []string{"audio/1.wav", "samples/C1.mp3", avatarKey} {
			_, err := w.e.Blob.Stat(t.Context(), key)
			require.Error(t, err, key)
		}
		// Their device is free; the other one stays with its owner.
		require.Equal(t, 1, w.db().DeviceBinding.Query().CountX(w.f.ctx))
		expect(t, dad.do("GET", "/devices/"+id, nil), 404, "device.not_found")
		expect(t, dad.do("GET", "/devices/"+theirs, nil), 200, "")
		// The address is free again.
		register(t, w.anon, "mum@example.com")
	})
}
