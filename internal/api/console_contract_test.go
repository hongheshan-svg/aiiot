package api_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// The operations of the console beside those of devices: what each needs and
// which of the roles of a tenant have it. The ids lead nowhere.
type adminOperation struct {
	operation
	// The roles beside the tenant administrator that may call it.
	operator, viewer bool
	// granted: no role may, only an account it was granted to.
	granted bool
}

var adminResources = func() []adminOperation {
	id := uuid.NewString()
	all := func(m, p, b string) adminOperation { return adminOperation{operation{m, p, b}, true, true, false} }
	run := func(m, p, b string) adminOperation { return adminOperation{operation{m, p, b}, true, false, false} }
	own := func(m, p, b string) adminOperation { return adminOperation{operation{m, p, b}, false, false, false} }
	read := func(m, p, b string) adminOperation { return adminOperation{operation{m, p, b}, false, false, true} }
	return []adminOperation{
		all("GET", "/overview", ""),
		own("GET", "/audit-logs", ""),
		run("GET", "/app-users", ""), run("POST", "/app-users/lookup", `{}`), run("GET", "/app-users/"+id, ""), run("PATCH", "/app-users/"+id, `{}`),
		run("GET", "/app-users/"+id+"/devices", ""),
		own("POST", "/app-users/"+id+"/erase", `{}`),
		read("GET", "/conversations?device_id="+id, ""), read("GET", "/conversations/"+id, ""),
		read("GET", "/conversations/"+id+"/messages", ""),
		all("GET", "/brands", ""), all("GET", "/brands/"+id, ""), own("PATCH", "/brands/"+id, `{}`),
		own("GET", "/services/catalog", ""), own("GET", "/services", ""),
		own("POST", "/provider-credentials/test", `{}`), own("POST", "/services/try", `{}`),
		own("GET", "/provider-credentials", ""), own("POST", "/provider-credentials", `{}`),
		own("PATCH", "/provider-credentials/"+id, `{}`), own("DELETE", "/provider-credentials/"+id, ""),
		own("GET", "/provider-credentials/"+id+"/voice-slots", ""), own("PUT", "/provider-credentials/"+id+"/voice-slots", `{}`),
		all("GET", "/agent-templates", ""), run("POST", "/agent-templates", `{}`), all("GET", "/agent-templates/"+id, ""),
		run("PATCH", "/agent-templates/"+id, `{}`), run("DELETE", "/agent-templates/"+id, ""),
		all("GET", "/voices", ""), all("GET", "/usage", ""),
		all("GET", "/categories", ""), run("POST", "/categories", `{}`), run("PATCH", "/categories/"+id, `{}`),
		run("DELETE", "/categories/"+id, ""), all("GET", "/group-tree", ""),
		run("POST", "/devices/import", `{}`), run("GET", "/devices/"+id+"/messages", ""),
		// An empty object is a request to these, so none is sent here.
		own("POST", "/devices/"+id+"/reset", ""), own("POST", "/devices/"+id+"/delete", ""),
		all("GET", "/products/"+id+"/wake-words", ""), run("POST", "/products/"+id+"/wake-words", `{}`),
		run("PATCH", "/wake-words/"+id, `{}`), run("POST", "/wake-words/"+id+"/models", `{}`),
		// The file is not JSON, so no body is sent here.
		run("PUT", "/wake-models/"+id+"/file", ""), run("PATCH", "/wake-models/"+id, `{}`),
		all("GET", "/products/"+id+"/wake-settings", ""), run("PUT", "/products/"+id+"/wake-settings", `{}`),
		all("GET", "/products/"+id+"/wake-statistics", ""), all("GET", "/products/"+id+"/wake-recordings", ""),
		read("GET", "/products/"+id+"/wake-samples", ""), read("GET", "/wake-samples/"+id, ""),
		run("POST", "/devices/"+id+"/wake-model", `{}`),
	}
}()

// Each role may call exactly what it should.
func TestConsolePermissions(t *testing.T) {
	parallel(t)
	w := newConsole(t, storetest.New(t))
	for _, q := range adminResources {
		var in any
		if q.body != "" {
			in = q.body
		}
		for _, who := range []struct {
			caller  admin
			allowed bool
		}{{w.eye, q.viewer}, {w.ops, q.operator}, {w.boss, !q.granted}} {
			r := who.caller.do(q.method, q.path, in)
			if who.allowed {
				require.NotEqual(t, 403, r.Status, "%s %s", q.method, q.path)
			} else {
				expect(t, r, 403, "admin.permission_denied")
			}
		}
	}
}

// The answers that the scenarios of the resources do not provoke.
func provokeAdmin(t *testing.T, inAcme admin) {
	t.Helper()
	nowhere := uuid.NewString()
	for _, path := range []string{"/audit-logs?limit=0", "/app-users?limit=0", "/app-users/" + nowhere + "/devices?limit=0",
		"/conversations", "/brands?limit=0", "/provider-credentials?limit=0", "/agent-templates?limit=0",
		"/voices?language=_", "/usage?from=yesterday", "/categories?limit=0", "/group-tree?limit=0",
		"/products/" + nowhere + "/wake-statistics?from=yesterday", "/products/" + nowhere + "/wake-samples?limit=0"} {
		r := inAcme.do("GET", path, nil)
		if r.Status != 404 && r.Status != 403 {
			expect(t, r, 422, "request.validation_failed")
		}
	}
	for name, scenario := range map[string]func(*testing.T){
		"overview":      func(t *testing.T) { overviewScenario(t, storetest.New(t)) },
		"audit":         func(t *testing.T) { auditScenario(t, storetest.New(t)) },
		"app users":     func(t *testing.T) { appUserScenario(t, storetest.New(t)) },
		"conversations": func(t *testing.T) { conversationScenario(t, storetest.New(t)) },
		"brands":        func(t *testing.T) { brandScenario(t, storetest.New(t)) },
		"credentials":   func(t *testing.T) { credentialScenario(t, storetest.New(t)) },
		"characters":    func(t *testing.T) { characterScenario(t, storetest.New(t)) },
		"usage":         func(t *testing.T) { usageScenario(t, storetest.New(t)) },
		"erasure":       func(t *testing.T) { erasureScenario(t, storetest.New(t)) },
		"categories":    func(t *testing.T) { categoryScenario(t, storetest.New(t)) },
		"group tree":    func(t *testing.T) { groupTreeScenario(t, storetest.New(t)) },
		"reset, delete": func(t *testing.T) { lifecycleScenario(t, storetest.New(t)) },
		"import":        func(t *testing.T) { importScenario(t, storetest.New(t)) },
		"services":      func(t *testing.T) { platformServiceScenario(t, storetest.New(t)) },
		"try":           func(t *testing.T) { tryScenario(t, storetest.New(t)) },
		"repeated":      adminRepeatedScenario,
		"wake words":    func(t *testing.T) { wakeScenario(t, storetest.New(t)) },
	} {
		t.Run(name, scenario)
	}
}

func adminRepeatedScenario(t *testing.T) {
	w := newConsoleWith(t, storetest.New(t), credentialOptions())
	for _, q := range []struct {
		path             string
		first, different body
	}{
		{"/provider-credentials", body{"kind": "llm", "provider": "fake", "name": "A"}, body{"kind": "llm", "provider": "fake", "name": "B"}},
		{"/agent-templates", body{"name": "A", "persona_prompt": "kind"}, body{"name": "B", "persona_prompt": "kind"}},
		{"/categories", body{"key": "pump", "names": body{"en": "Pump"}}, body{"key": "fan", "names": body{"en": "Fan"}}},
	} {
		release := w.e.KV.Hold()
		done := make(chan apitest.Response)
		go func() { done <- w.boss.do("POST", q.path, q.first, "Idempotency-Key", "running-0001") }()
		release.Wait()
		expect(t, w.boss.do("POST", q.path, q.first, "Idempotency-Key", "running-0001"), 503, "server.unavailable")
		release.Release()
		first := expect(t, <-done, 201, "")
		require.Equal(t, first.String("id"), expect(t, w.boss.do("POST", q.path, q.first, "Idempotency-Key", "running-0001"), 201, "").String("id"))
		expect(t, w.boss.do("POST", q.path, q.different, "Idempotency-Key", "running-0001"), 409, "request.idempotency_conflict")
	}
}
