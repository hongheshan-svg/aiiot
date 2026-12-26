package api_test

// The statuses of the app's resources, for TestResponsesMatchTheContracts.

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	ttsfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/tts/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// The operations of the app's resources, with a path that exists as far as the
// router goes.
var resourceOperations = []string{
	"DELETE /agents/{agent_id}", "DELETE /devices/{device_id}/binding", "DELETE /me", "DELETE /members/{member_id}",
	"DELETE /sessions/{session_id}", "DELETE /voices/{voice_id}", "GET /agents", "GET /agents/{agent_id}",
	"GET /devices", "GET /devices/{device_id}", "GET /devices/{device_id}/services", "GET /devices/{device_id}/sessions",
	"GET /devices/{device_id}/firmware", "POST /devices/{device_id}/firmware/upgrade",
	"GET /devices/{device_id}/shadow", "GET /members", "GET /sessions/{session_id}",
	"GET /sessions/{session_id}/messages", "POST /voices/clone", "GET /voices", "GET /voices/{voice_id}", "PATCH /agents/{agent_id}",
	"PATCH /devices/{device_id}", "PATCH /members/{member_id}", "POST /agents", "POST /devices/bind",
	"POST /devices/{device_id}/services/{service_id}/invoke", "POST /members", "POST /uploads/images",
	"PUT /devices/{device_id}/properties", "GET /alarms", "GET /devices/{device_id}/alarms",
	"GET /devices/{device_id}/children", "GET /devices/{device_id}/history", "POST /alarms/{alarm_id}/acknowledge",
	"GET /devices/{device_id}/wake-word", "PUT /devices/{device_id}/wake-word/sensitivity",
	"PUT /devices/{device_id}/wake-word/recording-consent", "DELETE /devices/{device_id}/wake-word/recording-consent",
	"PUT /devices/{device_id}/wake-word/second-check-consent", "DELETE /devices/{device_id}/wake-word/second-check-consent",
	"PUT /me/push/phones/{installation_id}", "DELETE /me/push/phones/{installation_id}", "GET /me/push/preferences",
	"PATCH /me/push/preferences", "PUT /devices/{device_id}/push-mute", "DELETE /devices/{device_id}/push-mute",
	"PUT /members/{member_id}/voiceprint", "DELETE /members/{member_id}/voiceprint",
}

// The ones that can be repeated with an Idempotency-Key, which is the only way
// any is found overloaded.
var idempotentOperations = map[string]bool{
	"POST /agents": true, "POST /devices/bind": true, "POST /members": true, "POST /uploads/images": true,
	"POST /voices/clone": true,
	"POST /devices/{device_id}/services/{service_id}/invoke": true, "POST /devices/{device_id}/firmware/upgrade": true,
}

// Lists take parameters that can be refused.
var listOperations = map[string]bool{
	"GET /agents": true, "GET /devices": true, "GET /devices/{device_id}/services": true,
	"GET /devices/{device_id}/sessions": true, "GET /members": true, "GET /sessions/{session_id}/messages": true,
	"GET /voices": true, "GET /alarms": true, "GET /devices/{device_id}/alarms": true,
	"GET /devices/{device_id}/children": true, "GET /devices/{device_id}/history": true,
	// Not a list: its path can be refused.
	"DELETE /me/push/phones/{installation_id}": true,
}

func init() {
	limited := map[string]bool{
		"POST /devices/bind": true, "POST /uploads/images": true, "POST /voices/clone": true,
		"POST /devices/{device_id}/services/{service_id}/invoke": true, "PUT /members/{member_id}/voiceprint": true,
	}
	for _, op := range resourceOperations {
		method, _, _ := strings.Cut(op, " ")
		var never []int
		// A GET or DELETE has no body to be malformed or refused.
		if method == "GET" || method == "DELETE" {
			never = append(never, 400)
			if !listOperations[op] {
				never = append(never, 422)
			}
		}
		if !limited[op] {
			never = append(never, 429)
		}
		if !idempotentOperations[op] {
			never = append(never, 503)
		}
		unreachable[op] = never
	}
	// Acknowledging has no body and nothing else to refuse.
	unreachable["POST /alarms/{alarm_id}/acknowledge"] = append(unreachable["POST /alarms/{alarm_id}/acknowledge"], 400, 422)
	// Muting has no body either.
	unreachable["PUT /devices/{device_id}/push-mute"] = append(unreachable["PUT /devices/{device_id}/push-mute"], 400, 422)
	// Firmware has no body to read.
	unreachable["POST /devices/{device_id}/firmware/upgrade"] = append(unreachable["POST /devices/{device_id}/firmware/upgrade"], 400)
}

type resources struct {
	// broken is called once the database is gone.
	broken func()
}

func provokeResources(t *testing.T, s *store.Store) resources {
	t.Helper()
	// The gateway and what it brought: a database of its own.
	t.Run("gateway", func(t *testing.T) { gatewayScenario(t, storetest.New(t)) })
	// A server of its own on the same database, with every feature, for a
	// tenant of its own.
	w := newWorld(t, s, apitest.Options{CallTimeout: 2 * time.Second}, "home")
	a, userID := w.parent("contract@example.com")
	dad, dadID := w.parent("contract-dad@example.com")

	deviceID := w.bind(a, "cc:01")
	w.member(deviceID, dadID)
	toy := w.fake(deviceID)
	devicePath := "/devices/" + deviceID
	invoke := devicePath + "/services/reboot/invoke"
	template := w.db().Agent.Create().SetName("Story").SetIsTemplate(true).SaveX(w.f.ctx)
	preset := w.preset("warm", "zh-CN", true)
	chat := w.db().ChatSession.Create().SetDeviceID(uuid.MustParse(deviceID)).SetUserID(userID).SaveX(w.f.ctx)
	chatPath := "/sessions/" + chat.ID.String()
	agentID := expect(t, a.do("POST", "/agents", body{"name": "x", "persona_prompt": "x"}), 201, "").String("id")
	memberID := expect(t, a.do("POST", "/members", body{"name": "Ann", "role": "child"}), 201, "").String("id")

	// Cloning a voice, and its refusals.
	vendor := w.cloningVendor()
	recorded, recordedType := cloneForm(t, speech(t, 12*time.Second), nil)
	cloning := []string{"Content-Type", recordedType}
	expect(t, a.do("POST", "/voices/clone", recorded, cloning...), 202, "")
	expect(t, a.do("POST", "/voices/clone", "{"), 400, "request.malformed")
	refused := func(audio []byte, fields map[string]string, status int, code string) {
		b, contentType := cloneForm(t, audio, fields)
		expect(t, a.do("POST", "/voices/clone", b, "Content-Type", contentType), status, code)
	}
	refused(speech(t, 12*time.Second), map[string]string{"consent": "false"}, 422, "request.validation_failed")
	refused([]byte("text"), nil, 415, "upload.unsupported_type")
	refused(make([]byte, 10_000_001), nil, 413, "upload.too_large")
	require.NoError(t, w.f.brand(t, w.e).SetVoiceCloneLimit(0).Exec(w.f.ctx))
	refused(speech(t, 12*time.Second), nil, 409, "voice.limit_reached")
	require.NoError(t, w.f.brand(t, w.e).SetVoiceCloneLimit(20).Exec(w.f.ctx))
	vendor.Set(ttsfake.CloneScript{Slots: true})
	refused(speech(t, 12*time.Second), nil, 503, "voice.clone_unavailable")
	vendor.Set(ttsfake.CloneScript{})
	require.NoError(t, w.f.brand(t, w.e).SetFeatures([]string{"custom_agents", "voiceprint"}).Exec(w.f.ctx))
	refused(speech(t, 12*time.Second), nil, 403, "app.feature_disabled")
	require.NoError(t, w.f.brand(t, w.e).SetFeatures(everything).Exec(w.f.ctx))

	// Successes.
	for _, path := range []string{"/agents", "/agents/" + agentID, "/devices", devicePath, devicePath + "/services",
		devicePath + "/sessions", devicePath + "/shadow", "/members", chatPath, chatPath + "/messages", "/voices",
		"/voices/" + preset.ID.String()} {
		expect(t, a.do("GET", path, nil), 200, "")
	}
	expect(t, a.do("PATCH", "/agents/"+agentID, body{"name": "y"}), 200, "")
	expect(t, a.do("PATCH", devicePath, body{"name": "y"}), 200, "")
	expect(t, a.do("PATCH", "/members/"+memberID, body{"name": "y"}), 200, "")
	expect(t, a.do("PUT", devicePath+"/properties", body{"volume": 5}), 200, "")
	expect(t, a.do("POST", invoke, body{"arguments": body{}}), 200, "")
	expect(t, a.upload(t, pngImage(t, 8, 8)), 201, "")

	// Pushes.
	phone := "/me/push/phones/installation-1"
	expect(t, a.do("PUT", phone, body{"platform": "ios", "channel": "apns", "token": "contract-token", "locale": "en",
		"timezone": "UTC"}), 200, "")
	expect(t, a.do("GET", "/me/push/preferences", nil), 200, "")
	expect(t, a.do("PATCH", "/me/push/preferences", body{"min_severity": "warning"}), 200, "")
	expect(t, a.do("PUT", devicePath+"/push-mute", nil), 204, "")
	muted := expect(t, a.do("GET", "/me/push/preferences", nil), 200, "")
	require.Contains(t, string(muted.Raw), deviceID)
	require.NotContains(t, string(muted.Raw), "contract-token")
	expect(t, a.do("DELETE", devicePath+"/push-mute", nil), 204, "")
	expect(t, a.do("DELETE", phone, nil), 204, "")
	expect(t, a.do("DELETE", "/me/push/phones/short", nil), 422, "request.validation_failed")
	for _, q := range []string{"PUT " + phone, "PATCH /me/push/preferences"} {
		method, path, _ := strings.Cut(q, " ")
		expect(t, a.do(method, path, "{"), 400, "request.malformed")
		expect(t, a.do(method, path, "{}"), 422, "request.validation_failed")
	}
	for _, method := range []string{"PUT", "DELETE"} {
		expect(t, a.do(method, "/devices/"+uuid.NewString()+"/push-mute", nil), 404, "device.not_found")
	}

	// Refusals of requests.
	for _, path := range []string{"/agents", "/devices", "/members", "/voices", devicePath + "/services",
		devicePath + "/sessions", chatPath + "/messages"} {
		expect(t, a.do("GET", path+"?limit=0", nil), 422, "request.validation_failed")
	}
	bodies := map[string]string{
		"PATCH /agents/" + agentID: "", "PATCH " + devicePath: "", "PATCH /members/" + memberID: "",
		"PUT " + devicePath + "/properties": "", "POST /agents": "", "POST /members": "", "POST /devices/bind": "",
		"POST " + invoke: "",
	}
	for q := range bodies {
		method, path, _ := strings.Cut(q, " ")
		expect(t, a.do(method, path, "{"), 400, "request.malformed")
		expect(t, a.do(method, path, "{}"), 422, "request.validation_failed")
	}
	expect(t, a.do("POST", "/uploads/images", "{"), 400, "request.malformed")
	b, contentType := form(t, "other", []byte("x"))
	expect(t, a.do("POST", "/uploads/images", b, "Content-Type", contentType), 422, "request.validation_failed")
	expect(t, a.upload(t, []byte("text")), 415, "upload.unsupported_type")
	expect(t, a.upload(t, make([]byte, 6<<20)), 413, "upload.too_large")

	// What is not there.
	nothing := uuid.NewString()
	for _, q := range []string{"GET /agents/", "PATCH /agents/", "DELETE /agents/", "GET /voices/", "DELETE /voices/",
		"PATCH /members/", "DELETE /members/", "GET /sessions/", "DELETE /sessions/", "GET /devices/", "PATCH /devices/"} {
		method, path, _ := strings.Cut(q, " ")
		var in any
		if method == "PATCH" {
			in = body{"name": "x"}
		}
		require.Equal(t, 404, a.do(method, path+nothing, in).Status, q)
	}
	for _, q := range []string{"DELETE /binding", "GET /services", "GET /sessions", "GET /shadow", "PUT /properties", "POST /services/reboot/invoke",
		"GET /firmware", "POST /firmware/upgrade"} {
		method, path, _ := strings.Cut(q, " ")
		expect(t, a.do(method, "/devices/"+nothing+path, body{}), 404, "device.not_found")
	}
	expect(t, a.do("GET", "/sessions/"+nothing+"/messages", nil), 404, "chat.session_not_found")

	// Permissions.
	expect(t, a.do("PATCH", "/agents/"+template.ID.String(), body{"name": "x"}), 403, "agent.template_read_only")
	expect(t, a.do("DELETE", "/agents/"+template.ID.String(), nil), 403, "agent.template_read_only")
	expect(t, a.do("DELETE", "/voices/"+preset.ID.String(), nil), 403, "voice.preset_read_only")
	expect(t, dad.do("PATCH", devicePath, body{"name": "x"}), 403, "device.owner_required")
	expect(t, dad.do("DELETE", chatPath, nil), 403, "device.owner_required")

	provokeVoiceprints(t, w, a, devicePath)

	// Firmware: nothing is released for the toy.
	expect(t, a.do("GET", devicePath+"/firmware", nil), 200, "")
	expect(t, a.do("POST", devicePath+"/firmware/upgrade", nil), 409, "firmware.nothing_to_upgrade")
	expect(t, dad.do("POST", devicePath+"/firmware/upgrade", nil), 403, "device.owner_required")
	expect(t, a.do("POST", devicePath+"/firmware/upgrade", nil, "Idempotency-Key", "short"), 422, "request.validation_failed")

	// Conflicts and failures of the device.
	expect(t, a.do("PATCH", devicePath, body{"voice_lock": "soft"}), 409, "device.voice_lock_requires_voiceprint")
	_, code := w.code("cc:02")
	expect(t, a.do("POST", "/devices/bind", body{"activation_code": other(code)}), 404, "device.activation_code_invalid")
	for range 19 {
		expect(t, a.do("POST", "/agents", body{"name": "x", "persona_prompt": "x"}), 201, "")
	}
	expect(t, a.do("POST", "/agents", body{"name": "x", "persona_prompt": "x"}), 409, "agent.limit_reached")
	for range 9 {
		expect(t, a.do("POST", "/members", body{"name": "x", "role": "child"}), 201, "")
	}
	expect(t, a.do("POST", "/members", body{"name": "x", "role": "child"}), 409, "member.limit_reached")
	for code, status := range map[downlink.Code]int{"failed": 500, "unsupported": 502, "timeout": 504, "busy": 429, "offline": 409} {
		toy.set(downlink.Response{Code: code})
		require.Equal(t, status, a.do("POST", invoke, body{"arguments": body{}}).Status, "%s", code)
	}
	toy.set(downlink.Response{Reply: &core.ServiceReply{}})

	// Identical requests still running.
	file, fileType := form(t, "file", pngImage(t, 9, 9))
	for _, q := range []struct {
		path   string
		in     any
		header []string
		status int
	}{
		{"/agents", body{"name": "x", "persona_prompt": "x"}, nil, 409},
		{"/members", body{"name": "x", "role": "child"}, nil, 409},
		{"/devices/bind", body{"activation_code": code}, nil, 201},
		{invoke, body{"arguments": body{}}, nil, 200},
		{devicePath + "/firmware/upgrade", nil, nil, 409},
		{"/uploads/images", file, []string{"Content-Type", fileType}, 201},
		{"/voices/clone", recorded, cloning, 202},
	} {
		header := append([]string{"Idempotency-Key", "contract-0001"}, q.header...)
		release := w.e.KV.Hold()
		done := make(chan apitest.Response)
		go func() { done <- a.do("POST", q.path, q.in, header...) }()
		release.Wait()
		expect(t, a.do("POST", q.path, q.in, header...), 503, "server.unavailable")
		release.Release()
		require.Equal(t, q.status, (<-done).Status, q.path)
	}
	expect(t, a.upload(t, pngImage(t, 3, 3), "Idempotency-Key", "contract-0001"), 409, "request.idempotency_conflict")
	_, expired := w.code("cc:03")

	// A device that the operator has disabled.
	_, disabled := w.code("cc:04")
	devices := func(key string, status entdevice.Status) {
		require.NoError(t, w.db().Device.Update().Where(entdevice.DeviceKey(key)).SetStatus(status).Exec(w.f.ctx))
	}
	devices("cc:04", entdevice.StatusDisabled)
	expect(t, a.do("POST", "/devices/bind", body{"activation_code": disabled}), 409, "device.disabled")
	devices("cc:01", entdevice.StatusDisabled)
	expect(t, a.do("PUT", devicePath+"/properties", body{"volume": 5}), 409, "device.disabled")
	devices("cc:01", entdevice.StatusActive)

	// Deleting.
	expect(t, a.do("DELETE", "/agents/"+agentID, nil), 204, "")
	expect(t, a.do("DELETE", "/members/"+memberID, nil), 204, "")
	expect(t, a.do("DELETE", "/voices/"+w.cloned(userID, "c", "ready").ID.String(), nil), 204, "")
	expect(t, a.do("DELETE", chatPath, nil), 204, "")

	// The limits.
	var last apitest.Response
	for range 31 {
		last = a.upload(t, pngImage(t, 4, 4))
	}
	expect(t, last, 429, "request.rate_limited")
	for range 31 {
		last = a.do("POST", "/devices/bind", body{"activation_code": "000000"})
	}
	expect(t, last, 429, "request.rate_limited")

	for range 11 {
		last = a.do("POST", "/voices/clone", recorded, cloning...)
	}
	expect(t, last, 429, "request.rate_limited")

	// Refused callers.
	each := func(do func(method, path string), ops []string) {
		for _, op := range ops {
			method, path, _ := strings.Cut(op, " ")
			path = strings.NewReplacer("{agent_id}", nothing, "{device_id}", deviceID, "{member_id}", nothing,
				"{session_id}", nothing, "{installation_id}", "installation-1", "{alarm_id}", nothing, "{voice_id}", nothing, "{service_id}", "reboot").Replace(path)
			do(method, path)
		}
	}
	each(func(method, path string) {
		expect(t, app{e: w.e, key: w.f.appKey}.do(method, path, nil), 401, "auth.token_invalid")
		expect(t, app{e: w.e, key: "nobody", token: a.token}.do(method, path, nil), 403, "app.unknown_key")
	}, resourceOperations)

	w.e.Clock.Advance(11 * time.Minute)
	login := func(email string) app {
		return w.anon.as(expect(t, w.anon.do("POST", "/auth/email/login", body{"email": email, "password": userPassword}), 200, ""))
	}
	a = login("contract@example.com")
	expect(t, a.do("POST", "/devices/bind", body{"activation_code": expired}), 410, "device.activation_code_expired")

	expect(t, a.do("DELETE", devicePath+"/binding", nil), 204, "")
	leaving := login("contract-dad@example.com")
	expect(t, leaving.do("DELETE", "/me", nil), 204, "")

	return resources{broken: func() {
		each(func(method, path string) {
			var in any
			var header []string
			switch {
			case path == "/uploads/images":
				in, header = file, []string{"Content-Type", fileType}
			case path == "/voices/clone":
				in, header = recorded, cloning
			case path == "/devices/bind":
				in = body{"activation_code": "000000"}
			case method == "PUT":
				in = body{"volume": 5}
			case method == "POST" && strings.HasSuffix(path, "/invoke"):
				in = body{"arguments": body{}}
			case method == "POST" && path == "/agents":
				in = body{"name": "x", "persona_prompt": "x"}
			case method == "POST":
				in = body{"name": "x", "role": "child"}
			case method == "PATCH":
				in = body{"name": "x"}
			}
			expect(t, a.do(method, path, in, header...), 500, "server.internal")
		}, resourceOperations)
	}}
}
