package api_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// somebodyElse is a user of the same tenant and one of another: to both, what
// belongs to the first does not exist.
func somebodyElse(w *world) []app {
	other, _ := w.parent("other@example.com")
	beta := newTenant(w.t, w.e, "beta")
	r := register(w.t, app{e: w.e, key: beta.appKey}, "elsewhere@example.com")
	return []app{other, app{e: w.e, key: beta.appKey}.as(r)}
}

func TestAppBind(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{})
		a, userID := w.parent("mum@example.com")
		dev, code := w.code("aa:01")

		expect(t, a.do("POST", "/devices/bind", body{"activation_code": other(code)}), 404, "device.activation_code_invalid")
		for _, in := range []body{{}, {"activation_code": "12"}, {"activation_code": "abcdef"}, {"activation_code": code, "name": "   "}} {
			expect(t, a.do("POST", "/devices/bind", in), 422, "request.validation_failed")
		}
		in := body{"activation_code": code, "name": "  Bear  "}
		r := expect(t, a.do("POST", "/devices/bind", in, "Idempotency-Key", "bind-0001"), 201, "")
		require.Equal(t, "Bear", r.String("name"))
		require.Equal(t, "owner", r.String("binding_role"))
		require.Equal(t, "active", r.String("status"))
		require.Equal(t, dev.ID.String(), r.String("id"))
		again := expect(t, a.do("POST", "/devices/bind", in, "Idempotency-Key", "bind-0001"), 201, "")
		require.Equal(t, r.String("id"), again.String("id"))
		expect(t, a.do("POST", "/devices/bind", body{"activation_code": code}, "Idempotency-Key", "bind-0001"), 409, "request.idempotency_conflict")
		require.Equal(t, 1, w.db().DeviceBinding.Query().CountX(w.f.ctx))
		require.Equal(t, userID, w.db().DeviceBinding.Query().OnlyX(w.f.ctx).UserID)

		// Without a name, the product's.
		second := w.bind(a, "aa:02")
		r = expect(t, a.do("GET", "/devices/"+second, nil), 200, "")
		require.Equal(t, "Talking Bear", r.String("name"))

		b, _ := w.parent("dad@example.com")
		_, code = w.code("aa:03")
		require.NoError(t, w.db().Device.Update().Where(entdevice.DeviceKey("aa:03")).SetStatus(entdevice.StatusDisabled).Exec(w.f.ctx))
		expect(t, b.do("POST", "/devices/bind", body{"activation_code": code}), 409, "device.disabled")

		_, code = w.code("aa:04")
		w.e.Clock.Advance(11 * time.Minute)
		fresh := b.as(expect(t, w.anon.do("POST", "/auth/email/login", body{"email": "dad@example.com", "password": userPassword}), 200, ""))
		expect(t, fresh.do("POST", "/devices/bind", body{"activation_code": code}), 410, "device.activation_code_expired")

		// A code from before the product came to require proof.
		_, code = w.code("aa:05")
		require.NoError(t, w.db().Product.UpdateOne(w.product).SetRequireProof(true).Exec(w.f.ctx))
		expect(t, fresh.do("POST", "/devices/bind", body{"activation_code": code}), 409, "device.proof_required")

		// Guessing codes is limited.
		var last apitest.Response
		for range 12 {
			last = fresh.do("POST", "/devices/bind", body{"activation_code": "000000"})
		}
		expect(t, last, 429, "request.rate_limited")
	})
}

func TestAppDevices(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{})
		a, userID := w.parent("mum@example.com")
		template := w.db().Agent.Create().SetName("Story").SetIsTemplate(true).SaveX(w.f.ctx)
		w.db().VoiceProductSetting.Create().SetProduct(w.product).SetDefaultAgent(template).ExecX(w.f.ctx)

		var want []string
		for _, key := range []string{"aa:01", "aa:02", "aa:03"} {
			want = append([]string{w.bind(a, key)}, want...)
		}
		require.Equal(t, want, pages(t, a, "/devices", 2, "id"), "most recently bound first")
		r := expect(t, a.do("GET", "/devices", nil), 200, "")
		require.Equal(t, template.ID.String(), list(r)[0]["agent"].(map[string]any)["id"])

		id := want[0]
		path := "/devices/" + id
		r = expect(t, a.do("GET", path, nil), 200, "")
		require.Len(t, r.JSON["properties"], 6)

		// Another user and another tenant see nothing and change nothing.
		for _, stranger := range somebodyElse(w) {
			require.Empty(t, list(expect(t, stranger.do("GET", "/devices", nil), 200, "")))
			for _, q := range []struct {
				method, path string
				in           any
			}{
				{"GET", path, nil}, {"PATCH", path, body{"name": "Mine"}}, {"DELETE", path + "/binding", nil},
				{"GET", path + "/shadow", nil}, {"PUT", path + "/properties", body{"volume": 5}},
				{"GET", path + "/services", nil}, {"POST", path + "/services/reboot/invoke", body{"arguments": body{}}},
				{"GET", path + "/sessions", nil},
			} {
				expect(t, stranger.do(q.method, q.path, q.in), 404, "device.not_found")
			}
		}
		expect(t, a.do("GET", "/devices/nonsense", nil), 404, "device.not_found")

		own := w.db().Agent.Create().SetName("Mine").SetOwnerUserID(userID).SaveX(w.f.ctx)
		r = expect(t, a.do("PATCH", path, body{"name": "Nursery", "agent_id": own.ID.String(), "voice_lock": "off"}), 200, "")
		require.Equal(t, "Nursery", r.String("name"))
		require.Equal(t, own.ID.String(), r.Object("agent")["id"])
		r = expect(t, a.do("PATCH", path, body{"agent_id": template.ID.String()}), 200, "")
		require.Equal(t, template.ID.String(), r.Object("agent")["id"])

		_, strangerID := w.parent("stranger@example.com")
		theirs := w.db().Agent.Create().SetName("Theirs").SetOwnerUserID(strangerID).SaveX(w.f.ctx)
		expect(t, a.do("PATCH", path, body{"name": "Changed", "agent_id": theirs.ID.String()}), 404, "agent.not_found")
		require.Equal(t, "Nursery", expect(t, a.do("GET", path, nil), 200, "").String("name"), "nothing is half done")
		expect(t, a.do("PATCH", path, body{"voice_lock": "soft"}), 409, "device.voice_lock_requires_voiceprint")
		expect(t, a.do("PATCH", path, body{"voice_lock": "hard"}), 422, "request.validation_failed")
		expect(t, a.do("PATCH", path, "{}"), 422, "request.validation_failed")
		require.NoError(t, w.f.brand(t, w.e).SetFeatures([]string{"custom_agents"}).Exec(w.f.ctx))
		expect(t, a.do("PATCH", path, body{"voice_lock": "strict"}), 403, "app.feature_disabled")

		// A member sees and controls, but does not manage.
		dad, dadID := w.parent("dad@example.com")
		w.member(id, dadID)
		r = expect(t, dad.do("GET", path, nil), 200, "")
		require.Equal(t, "member", r.String("binding_role"))
		expect(t, dad.do("PATCH", path, body{"name": "Dad's"}), 403, "device.owner_required")
		expect(t, dad.do("GET", path+"/shadow", nil), 200, "")
		expect(t, dad.do("PUT", path+"/properties", body{"volume": 5}), 200, "")
		expect(t, dad.do("DELETE", path+"/binding", nil), 204, "")
		expect(t, dad.do("GET", path, nil), 404, "device.not_found")
		expect(t, a.do("GET", path, nil), 200, "")
	})
}

func TestAppProperties(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{})
		a, _ := w.parent("mum@example.com")
		id := w.bind(a, "aa:01")
		path := "/devices/" + id

		r := expect(t, a.do("GET", path+"/shadow", nil), 200, "")
		require.Empty(t, r.Object("reported"))
		require.Empty(t, r.Object("desired"))

		r = expect(t, a.do("PUT", path+"/properties", body{"volume": 55, "label": "x", "theme": "dark"}), 200, "")
		require.Equal(t, map[string]any{"volume": 55.0, "label": "x", "theme": "dark"}, r.Object("desired"))
		// Nobody is connected: the change waits.
		r = expect(t, a.do("PUT", path+"/properties", body{"volume": 60, "light": true}), 200, "")
		require.Equal(t, 2.0, r.JSON["version"])
		require.Equal(t, 60.0, r.Object("desired")["volume"])
		waiting := w.db().PendingCommand.Query().Where(pendingcommand.StatusEQ(pendingcommand.StatusPending)).AllX(w.f.ctx)
		require.Len(t, waiting, 1, "waiting changes are folded together")
		var sent map[string]any
		require.NoError(t, json.Unmarshal(waiting[0].Arguments, &sent))
		require.Equal(t, map[string]any{"volume": 60.0, "label": "x", "theme": "dark", "light": true}, sent)

		// What the device reports is not pending any more.
		row := w.db().DeviceShadow.Query().OnlyX(w.f.ctx)
		row.Update().SetReported(map[string]json.RawMessage{"volume": json.RawMessage(`60.0`), "battery": json.RawMessage(`80`)}).
			ExecX(w.f.ctx)
		r = expect(t, a.do("GET", path+"/shadow", nil), 200, "")
		require.NotContains(t, r.Object("desired"), "volume")
		require.Equal(t, 80.0, r.Object("reported")["battery"])

		for in, want := range map[string]string{
			`{"volume":101}`: "volume:out_of_range", `{"volume":-5}`: "volume:out_of_range",
			`{"volume":7}`: "volume:out_of_range", `{"volume":5.5}`: "volume:invalid_format",
			`{"volume":"5"}`: "volume:invalid_format", `{"volume":null}`: "volume:invalid_format",
			`{"volume":1e999999}`: "volume:out_of_range", `{"light":1}`: "light:invalid_format",
			`{"theme":"blue"}`: "theme:not_allowed", `{"battery":1}`: "battery:read_only",
			`{"nothing":1}`: "nothing:unknown", `{"label":"a\u0000"}`: "label:invalid_format",
		} {
			r = expect(t, a.do("PUT", path+"/properties", in), 422, "request.validation_failed")
			require.Equal(t, []string{want}, r.Fields(), in)
		}
		r = expect(t, a.do("PUT", path+"/properties", body{"gain": 1.5, "battery": 1, "nothing": 2}), 422, "request.validation_failed")
		require.Equal(t, []string{"battery:read_only", "nothing:unknown"}, r.Fields())
		require.NotContains(t, expect(t, a.do("GET", path+"/shadow", nil), 200, "").Object("desired"), "gain", "all or nothing")
		expect(t, a.do("PUT", path+"/properties", "{}"), 422, "request.validation_failed")
		expect(t, a.do("PUT", path+"/properties", "[1]"), 400, "request.malformed")

		require.NoError(t, w.db().Device.Update().SetStatus(entdevice.StatusDisabled).Exec(w.f.ctx))
		expect(t, a.do("PUT", path+"/properties", body{"volume": 5}), 409, "device.disabled")
	})
}

func TestAppServices(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{CallTimeout: 2 * time.Second})
		a, _ := w.parent("mum@example.com")
		id := w.bind(a, "aa:01")
		path := "/devices/" + id + "/services"
		invoke := path + "/self.audio.set_volume/invoke"
		args := body{"arguments": body{"volume": 10}}

		require.Equal(t, []string{"self.audio.set_volume", "reboot", "remote_ref"}, pages(t, a, path, 1, "id"))
		r := expect(t, a.do("GET", path, nil), 200, "")
		require.Equal(t, "reboot", list(r)[1]["name"])

		expect(t, a.do("POST", invoke, args), 409, "device.offline")
		expect(t, a.do("POST", path+"/nothing/invoke", args), 404, "device.service_not_found")
		for in, want := range map[string]string{
			`{}`: "arguments:required", `{"arguments":null}`: "arguments:required", `{"arguments":[]}`: "arguments:invalid_format",
			`{"arguments":{}}`: "arguments.volume:required", `{"arguments":{"volume":101}}`: "arguments.volume:out_of_range",
			`{"arguments":{"volume":"x"}}`: "arguments.volume:invalid_format",
		} {
			r = expect(t, a.do("POST", invoke, in), 422, "request.validation_failed")
			require.Equal(t, []string{want}, r.Fields(), in)
		}
		r = expect(t, a.do("POST", path+"/reboot/invoke", body{"arguments": body{"now": true}}), 422, "request.validation_failed")
		require.Equal(t, []string{"arguments:not_allowed"}, r.Fields())

		toy := w.fake(id)
		toy.set(downlink.Response{Reply: &core.ServiceReply{Result: json.RawMessage(`"{\"ok\":1}"`)}})
		r = expect(t, a.do("POST", invoke, args, "Idempotency-Key", "call-0001"), 200, "")
		require.Equal(t, map[string]any{"ok": 1.0}, r.Object("result"), "the text of a tool is parsed")
		expect(t, a.do("POST", invoke, args, "Idempotency-Key", "call-0001"), 200, "")
		require.Len(t, toy.received(), 1, "a repeated call is not repeated on the device")
		require.JSONEq(t, `{"volume":10}`, string(toy.received()[0].Arguments))
		expect(t, a.do("POST", invoke, body{"arguments": body{"volume": 11}}, "Idempotency-Key", "call-0001"), 409, "request.idempotency_conflict")
		// A schema that points elsewhere is not followed, and what cannot be
		// checked is not sent.
		r = expect(t, a.do("POST", path+"/remote_ref/invoke", body{"arguments": body{"a": 1}}), 422, "request.validation_failed")
		require.Equal(t, []string{"arguments:not_allowed"}, r.Fields())
		require.Len(t, toy.received(), 1)

		// A refusal keeps its code, whatever it is.
		toy.set(downlink.Response{Reply: &core.ServiceReply{Error: &core.ServiceError{Code: "insecure_link", Message: "no"}}})
		r = expect(t, a.do("POST", invoke, args), 502, "device.service_failed")
		require.Contains(t, r.String("detail"), "(insecure_link)")
		for code, want := range map[downlink.Code]struct {
			status int
			code   string
		}{
			"timeout": {504, "device.timeout"}, "busy": {429, "request.rate_limited"},
			"unsupported": {502, "device.service_failed"}, "failed": {500, "server.internal"},
		} {
			toy.set(downlink.Response{Code: code})
			expect(t, a.do("POST", invoke, args), want.status, want.code)
		}

		// A session that will not control the device over an unencrypted link
		// says so in either way; neither is a fault of the server.
		for _, refusal := range []downlink.Response{
			{Reply: &core.ServiceReply{Error: &core.ServiceError{Code: core.CodeLinkNotEncrypted, Message: "no"}}},
			{Code: downlink.CodeLinkNotEncrypted},
		} {
			toy.set(refusal)
			r = expect(t, a.do("POST", invoke, args), 502, "device.service_failed")
			require.Contains(t, r.String("detail"), "(link_not_encrypted)")
		}

		require.NoError(t, w.db().Device.Update().SetStatus(entdevice.StatusDisabled).Exec(w.f.ctx))
		expect(t, a.do("POST", invoke, args), 409, "device.disabled")
	})
}

func TestAppUnbind(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{})
		a, userID := w.parent("mum@example.com")
		dad, dadID := w.parent("dad@example.com")
		id := w.bind(a, "aa:01")
		deviceID := uuid.MustParse(id)
		w.member(id, dadID)
		path := "/devices/" + id
		template := w.db().Agent.Create().SetName("Story").SetIsTemplate(true).SaveX(w.f.ctx)
		expect(t, a.do("PATCH", path, body{"name": "Nursery", "agent_id": template.ID.String()}), 200, "")
		expect(t, a.do("PUT", path+"/properties", body{"volume": 5}), 200, "")
		session := w.db().ChatSession.Create().SetDeviceID(deviceID).SetUserID(userID).SaveX(w.f.ctx)
		_, err := w.e.Blob.Put(t.Context(), "audio/1.wav", strings.NewReader("wave"), 4, blob.PutOptions{})
		require.NoError(t, err)
		w.db().ChatMessage.Create().SetSession(session).SetRole(chatmessage.RoleUser).SetText("hi").
			SetAudioKey("audio/1.wav").ExecX(w.f.ctx)
		// A member who leaves takes nothing along.
		uncle, uncleID := w.parent("uncle@example.com")
		w.member(id, uncleID)
		expect(t, uncle.do("DELETE", path+"/binding", nil), 204, "")
		require.Equal(t, 1, w.db().ChatSession.Query().CountX(w.f.ctx))
		require.Equal(t, 1, w.db().ChatMessage.Query().CountX(w.f.ctx))
		_, err = w.e.Blob.Stat(t.Context(), "audio/1.wav")
		require.NoError(t, err)
		toy := w.fake(id)
		before := w.db().Device.GetX(w.f.ctx, deviceID)

		expect(t, a.do("DELETE", path+"/binding", nil), 204, "")
		require.Eventually(t, func() bool { return toy.nudges.Load() > 0 }, 5*time.Second, 10*time.Millisecond)
		expect(t, a.do("DELETE", path+"/binding", nil), 404, "device.not_found")
		expect(t, dad.do("GET", path, nil), 404, "device.not_found")
		expect(t, a.do("GET", "/sessions/"+session.ID.String(), nil), 404, "chat.session_not_found")

		after := w.db().Device.GetX(w.f.ctx, deviceID)
		require.Equal(t, entdevice.StatusInactive, after.Status)
		require.Empty(t, after.Name)
		require.Nil(t, after.ActivatedAt)
		require.False(t, after.Online)
		require.Greater(t, after.CredentialEpoch, before.CredentialEpoch, "tokens are revoked")
		require.Zero(t, w.db().DeviceBinding.Query().CountX(w.f.ctx))
		require.Zero(t, w.db().DeviceShadow.Query().CountX(w.f.ctx))
		require.Zero(t, w.db().VoiceDeviceSetting.Query().CountX(w.f.ctx))
		require.Zero(t, w.db().PendingCommand.Query().Where(pendingcommand.StatusEQ(pendingcommand.StatusPending)).CountX(w.f.ctx))
		require.Zero(t, w.db().ChatSession.Query().CountX(w.f.ctx), "the conversations go with the binding")
		require.Zero(t, w.db().ChatMessage.Query().CountX(w.f.ctx))
		_, err = w.e.Blob.Stat(t.Context(), "audio/1.wav")
		require.Error(t, err, "and so do the recordings")
		require.Zero(t, w.db().BlobDeletion.Query().CountX(w.f.ctx))

		// The next owner starts afresh.
		b, _ := w.parent("next@example.com")
		st, err := w.devices.CheckIn(w.f.ctx, w.product.ID, device.Report{Key: "aa:01", ClientID: "client-aa:01", Source: "x"})
		require.NoError(t, err)
		require.NotNil(t, st.Activation)
		r := expect(t, b.do("POST", "/devices/bind", body{"activation_code": st.Activation.Code}), 201, "")
		require.Equal(t, "Talking Bear", r.String("name"))
		require.Nil(t, r.JSON["agent"])
		require.Empty(t, list(expect(t, b.do("GET", path+"/sessions", nil), 200, "")))
		expect(t, b.do("GET", "/sessions/"+session.ID.String(), nil), 404, "chat.session_not_found")
	})
}
