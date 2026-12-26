package api_test

import (
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

type operation = struct{ method, path, body string }

// The operations on resources, for the answers every operation has in common.
// The ids lead nowhere.
var consoleResources = func() []operation {
	id := uuid.NewString()
	device := "/devices/" + id
	return []operation{
		{"GET", "/catalog", ""},
		{"GET", "/products", ""}, {"POST", "/products", `{}`}, {"GET", "/products/" + id, ""}, {"PATCH", "/products/" + id, `{}`},
		{"POST", "/products/" + id + "/apply-category-defaults", ""},
		{"GET", "/devices", ""}, {"POST", "/devices", `{}`}, {"GET", device, ""}, {"PATCH", device, `{}`},
		{"PUT", device + "/parent", `{}`}, {"GET", device + "/data", ""}, {"GET", device + "/history", ""},
		{"GET", device + "/history/buckets", ""}, {"POST", device + "/properties", `{}`},
		{"POST", device + "/services/reboot", `{}`}, {"GET", device + "/commands", ""}, {"DELETE", device + "/commands/" + id, ""},
		{"GET", "/alarms", ""}, {"POST", "/alarms/" + id + "/acknowledge", ""}, {"GET", "/alarm-rules", ""},
		{"POST", "/alarm-rules", `{}`}, {"PATCH", "/alarm-rules/" + id, `{}`}, {"DELETE", "/alarm-rules/" + id, ""},
		{"GET", "/groups", ""}, {"POST", "/groups", `{}`}, {"GET", "/groups/" + id, ""}, {"PATCH", "/groups/" + id, `{}`},
		{"DELETE", "/groups/" + id, ""}, {"POST", "/groups/" + id + "/devices", `{}`},
		// An empty object is a request these accept.
		{"GET", "/products/" + id + "/display", ""}, {"PUT", "/products/" + id + "/display", ""},
		{"POST", device + "/claim-code", ""}, {"DELETE", device + "/claim-code", ""}, {"POST", "/claim-codes", `{}`},
		// An upload is not JSON, and an empty object asks for the newest release.
		{"GET", "/firmware-limits", ""}, {"GET", "/firmware-versions", ""}, {"GET", "/firmware", ""}, {"POST", "/firmware", ""}, {"GET", "/firmware/" + id, ""},
		{"PATCH", "/firmware/" + id, `{}`}, {"DELETE", "/firmware/" + id, ""}, {"POST", "/firmware/" + id + "/release", ""},
		{"POST", "/firmware/" + id + "/withdraw", ""}, {"GET", "/firmware-campaigns", ""},
		{"POST", "/firmware-campaigns", `{}`}, {"GET", "/firmware-campaigns/" + id, ""},
		{"PATCH", "/firmware-campaigns/" + id, `{}`}, {"POST", "/firmware-campaigns/" + id + "/start", ""},
		{"POST", "/firmware-campaigns/" + id + "/pause", ""}, {"POST", "/firmware-campaigns/" + id + "/resume", ""},
		{"POST", "/firmware-campaigns/" + id + "/end", ""}, {"GET", "/firmware-campaigns/" + id + "/devices", ""},
		{"GET", device + "/firmware", ""}, {"POST", device + "/firmware/upgrade", ""},
		{"POST", device + "/firmware/cancel", ""},
	}
}()

func consoleOperations() []operation {
	out := slices.Clone(consoleResources)
	for _, q := range adminResources {
		out = append(out, q.operation)
	}
	return out
}

// provokeConsole provokes what the scenarios of the resources do not: the
// answers of their own tests count here too, since the contract records them.
func provokeConsole(t *testing.T, e *apitest.Env, inAcme admin) {
	t.Helper()
	expect(t, inAcme.do("GET", "/catalog", nil), 200, "")
	provokeAdmin(t, inAcme)
	// A query that no list understands.
	for _, path := range []string{"/products?limit=0", "/devices?limit=0", "/alarms?limit=0", "/alarm-rules?limit=0",
		"/groups?limit=0", "/devices/" + uuid.NewString() + "/commands?waiting=maybe"} {
		expect(t, inAcme.do("GET", path, nil), 422, "request.validation_failed")
	}
	// Each has a database of its own. The group returns when all of them have,
	// so that what they provoked is there to be counted.
	t.Run("scenarios", func(t *testing.T) {
		for name, scenario := range map[string]func(*testing.T){
			"products":     func(t *testing.T) { productScenario(t, storetest.New(t)) },
			"devices":      func(t *testing.T) { deviceScenario(t, storetest.New(t)) },
			"alarms":       func(t *testing.T) { alarmScenario(t, storetest.New(t)) },
			"commands":     func(t *testing.T) { commandScenario(t, storetest.New(t)) },
			"repeated":     func(t *testing.T) { repeatedScenario(t) },
			"defaults":     func(t *testing.T) { applyDefaultsScenario(t, storetest.New(t)) },
			"firmware":     func(t *testing.T) { firmwareScenario(t, storetest.New(t)) },
			"messages":     func(t *testing.T) { messageScenario(t, storetest.New(t)) },
			"voice slots":  func(t *testing.T) { voiceSlotScenario(t, storetest.New(t)) },
			"app firmware": func(t *testing.T) { appFirmwareScenario(t, storetest.New(t)) },
		} {
			t.Run(name, func(t *testing.T) {
				parallel(t)
				scenario(t)
			})
		}
	})
}

// Every operation that creates something refuses a key that was used for
// another request, and waits for the same request that is still running.
func repeatedScenario(t *testing.T) {
	w := newConsole(t, storetest.New(t))
	_, device := w.thing("thing")
	meter := w.product(body{"name": "Meter", "category": "modbus_meter",
		"thing_model": body{"properties": []any{body{"id": "volts", "type": "float", "access": "r"}}}})
	for _, q := range []struct {
		path      string
		first     body
		different body
		status    int
	}{
		{"/products", body{"name": "A", "category": "ai_toy", "protocol": "xiaozhi", "capabilities": []string{}},
			body{"name": "B", "category": "ai_toy"}, 201},
		{"/devices", body{"product_id": meter, "device_key": "a"}, body{"product_id": meter, "device_key": "b"}, 201},
		{"/alarm-rules", body{"product_id": meter, "property": "volts", "comparison": ">", "threshold": 1},
			body{"product_id": meter, "property": "volts", "comparison": "<", "threshold": 1}, 201},
		{"/groups", body{"name": "A"}, body{"name": "B"}, 201},
		{"/devices/" + device + "/properties", body{"values": body{"limit": 1}}, body{"values": body{"limit": 2}}, 200},
		{"/devices/" + device + "/services/reboot", body{}, body{"wait_seconds": 1}, 200},
	} {
		release := w.e.KV.Hold()
		done := make(chan apitest.Response)
		go func() { done <- w.boss.do("POST", q.path, q.first, "Idempotency-Key", "running-0001") }()
		release.Wait()
		expect(t, w.boss.do("POST", q.path, q.first, "Idempotency-Key", "running-0001"), 503, "server.unavailable")
		release.Release()
		expect(t, <-done, q.status, "")
		expect(t, w.boss.do("POST", q.path, q.different, "Idempotency-Key", "running-0001"), 409, "request.idempotency_conflict")
	}
}

// The viewer reads everything and changes nothing; the other roles of a tenant
// may do all of it.
func TestResourcePermissions(t *testing.T) {
	parallel(t)
	w := newConsole(t, storetest.New(t))
	for _, q := range consoleResources {
		var in any
		if q.body != "" {
			in = q.body
		}
		r := w.eye.do(q.method, q.path, in)
		if q.method == "GET" {
			require.NotEqual(t, 403, r.Status, "%s %s", q.method, q.path)
		} else {
			expect(t, r, 403, "admin.permission_denied")
		}
		for _, who := range []admin{w.ops, w.boss} {
			require.NotEqual(t, 403, who.do(q.method, q.path, in).Status, "%s %s", q.method, q.path)
		}
	}
}
