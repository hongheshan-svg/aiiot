package api_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
)

// The descriptions that the providers give where they register; this package
// may not import them.
func init() {
	text := service.T("名称", "Name")
	secret := service.Field{ID: service.SecretID, Type: service.String, Secret: true, Name: text}
	service.Describe(service.Provider{Name: "openai_compat", Kinds: []service.Kind{service.LLM, service.Vision}, Testable: true,
		Title: text, Purpose: text, Fields: []service.Field{
			{ID: "base_url", Type: service.URL, Name: text, Schemes: []string{"https", "http"}},
			{ID: "model", Type: service.String, Name: text}, secret}})
	service.Describe(service.Provider{Name: "doubao", Kinds: []service.Kind{service.ASR, service.TTS}, Testable: true,
		Title: text, Purpose: text, SampleVoice: "sample", Fields: []service.Field{secret}})
	service.Describe(service.Provider{Name: "smtp", Kinds: []service.Kind{service.Email}, Testable: true,
		Title: text, Purpose: text, Fields: []service.Field{{ID: "host", Type: service.Host, Required: true, Name: text}, secret}})
	// As the mail driver describes itself to tenants.
	password := secret
	password.RequiredOfTenants = true
	service.Describe(service.Provider{Name: "mail_login", Kinds: []service.Kind{service.Email}, Testable: true,
		Title: text, Purpose: text, Fields: []service.Field{
			{ID: "security", Type: service.Choice, Default: "tls", Name: text,
				Choices: []service.Option{{Value: "tls", Name: text}, {Value: "none", Name: text, PlatformOnly: true}}},
			{ID: "username", Type: service.String, Name: text, RequiredOfTenants: true}, password}})
}

// probes stands for the calls to services.
type probes struct {
	mu     sync.Mutex
	calls  []probed
	result serviceconf.ProbeResult
	trial  serviceconf.TryResult
	tried  []serviceconf.TryInput
	err    error
}

type probed struct {
	kind service.Kind
	name string
	cfg  service.Config
	in   serviceconf.ProbeInput
}

func (p *probes) probe(_ context.Context, kind service.Kind, name string, cfg service.Config,
	in serviceconf.ProbeInput,
) serviceconf.ProbeResult {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, probed{kind, name, cfg, in})
	return p.result
}

func (p *probes) try(_ context.Context, in serviceconf.TryInput) (serviceconf.TryResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tried = append(p.tried, in)
	return p.trial, p.err
}

func (p *probes) answer(r serviceconf.ProbeResult) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.result = r
}

func (p *probes) last(t *testing.T) probed {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	require.NotEmpty(t, p.calls)
	return p.calls[len(p.calls)-1]
}

func (p *probes) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.calls)
}

func serviceWorld(t *testing.T, s *store.Store) (*consoleWorld, admin, *probes) {
	t.Helper()
	p := &probes{}
	o := credentialOptions()
	o.Probe, o.Try = p.probe, p.try
	w := newConsoleWith(t, s, o)
	return w, w.platform(), p
}

// state is what an overview says of one kind.
func state(t *testing.T, r apitest.Response, kind string) map[string]any {
	t.Helper()
	list, _ := r.JSON["kinds"].([]any)
	for _, v := range list {
		if m := v.(map[string]any); m["kind"] == kind {
			return m
		}
	}
	require.Failf(t, "no kind", "%s in %s", kind, r.Raw)
	return nil
}

func feature(t *testing.T, r apitest.Response, name string) map[string]any {
	t.Helper()
	list, _ := r.JSON["features"].([]any)
	for _, v := range list {
		if m := v.(map[string]any); m["feature"] == name {
			return m
		}
	}
	require.Failf(t, "no feature", "%s in %s", name, r.Raw)
	return nil
}

const (
	platformKey = "planted-platform-secret-7f3a"
	tenantKey   = "planted-tenant-secret-91bc"
	typedKey    = "planted-typed-secret-55de"
)

func TestPlatformAndTenantServices(t *testing.T) {
	parallel(t)
	storetest.Each(t, platformServiceScenario)
}

func platformServiceScenario(t *testing.T, s *store.Store) {
	w, inTenant, p := serviceWorld(t, s)
	root := inTenant.without()
	w.e.Secret(platformKey, tenantKey, typedKey)
	// Nothing any answer may hold.
	var answers strings.Builder
	call := func(who admin, method, path string, in any, status int, code string) apitest.Response {
		t.Helper()
		r := expect(t, who.do(method, path, in), status, code)
		answers.Write(r.Raw)
		return r
	}
	rows := func() int {
		all := tenancy.Bypass(t.Context(), tenancy.Background)
		return s.Client(all).ProviderCredential.Query().CountX(all)
	}

	catalog := call(w.boss, "GET", "/services/catalog", nil, 200, "")
	require.Len(t, catalog.JSON["kinds"], len(service.Kinds()))
	call(root, "GET", "/services/catalog", nil, 200, "")

	// The platform's are for the platform to see and to change.
	for _, who := range []admin{w.boss, w.ops, w.eye} {
		for _, path := range []string{"/platform/services", "/platform/system", "/platform/provider-credentials"} {
			call(who, "GET", path, nil, 403, "admin.permission_denied")
		}
		call(who, "POST", "/platform/provider-credentials", body{"kind": "llm", "provider": "openai_compat", "name": "x"}, 403, "admin.permission_denied")
		call(who, "POST", "/platform/provider-credentials/test", body{"kind": "llm", "provider": "openai_compat"}, 403, "admin.permission_denied")
	}
	call(w.eye, "POST", "/provider-credentials/test", body{"kind": "llm", "provider": "openai_compat"}, 403, "admin.permission_denied")
	call(w.eye, "POST", "/services/try", body{"text": "hi"}, 403, "admin.permission_denied")

	llmConfig := body{"base_url": "https://models.example.com/v1", "model": "m-platform"}
	platformID := call(root, "POST", "/platform/provider-credentials", body{"kind": "llm", "provider": "openai_compat", "name": "Main",
		"config": llmConfig, "secret": platformKey, "is_default": true}, 201, "").String("id")
	platformPath := "/platform/provider-credentials/" + platformID
	call(root, "POST", "/platform/provider-credentials", body{"kind": "llm", "provider": "openai_compat", "name": "Main",
		"config": llmConfig, "secret": platformKey}, 409, "credential.name_taken")

	// Without the platform's leave a tenant has nothing.
	over := call(w.boss, "GET", "/services", nil, 200, "")
	require.Equal(t, false, over.JSON["platform_allowed"])
	require.Equal(t, "not_configured", state(t, over, "llm")["state"])
	require.Equal(t, []any{"asr", "llm", "tts"}, feature(t, over, "conversation")["missing"])
	require.Empty(t, entries(call(w.boss, "GET", "/provider-credentials", nil, 200, "")))
	require.Len(t, entries(call(root, "GET", "/platform/provider-credentials", nil, 200, "")), 1)

	call(inTenant, "PATCH", "/tenants/"+w.f.id.String(), body{}, 422, "request.validation_failed")
	call(w.boss, "PATCH", "/tenants/"+w.f.id.String(), body{"platform_services": true}, 403, "admin.permission_denied")
	allowed := call(root, "PATCH", "/tenants/"+w.f.id.String(), body{"platform_services": true}, 200, "")
	require.Equal(t, true, allowed.JSON["platform_services"])
	require.Equal(t, "active", allowed.JSON["status"])

	// The tenant learns that the platform's is used, and nothing of it.
	over = call(w.boss, "GET", "/services", nil, 200, "")
	llm := state(t, over, "llm")
	require.Equal(t, map[string]any{"kind": "llm", "providers": true, "source": "platform", "state": "untested"}, llm)
	require.Equal(t, "platform", state(t, over, "vision")["source"], "images fall back to the language model")
	require.Empty(t, entries(call(w.boss, "GET", "/provider-credentials", nil, 200, "")))
	// Another tenant was not allowed.
	require.Equal(t, "not_configured", state(t, call(w.stranger, "GET", "/services", nil, 200, ""), "llm")["state"])

	// The tenant's operations do not reach the platform's rows.
	for _, who := range []admin{w.boss, inTenant} {
		call(who, "PATCH", "/provider-credentials/"+platformID, body{"name": "Mine"}, 404, "credential.not_found")
		call(who, "DELETE", "/provider-credentials/"+platformID, nil, 404, "credential.not_found")
		call(who, "POST", "/provider-credentials/test", body{"credential_id": platformID}, 404, "credential.not_found")
	}

	ownID := call(w.boss, "POST", "/provider-credentials", body{"kind": "llm", "provider": "openai_compat", "name": "Main",
		"config": body{"base_url": "https://own.example.com/v1", "model": "m-own"}, "secret": tenantKey, "is_default": true}, 201, "").String("id")
	ownPath := "/provider-credentials/" + ownID
	// Nor the platform's operations the tenant's rows.
	call(root, "PATCH", "/platform/provider-credentials/"+ownID, body{"name": "Taken"}, 404, "credential.not_found")
	call(root, "DELETE", "/platform/provider-credentials/"+ownID, nil, 404, "credential.not_found")
	call(root, "POST", "/platform/provider-credentials/test", body{"credential_id": ownID}, 404, "credential.not_found")
	require.Len(t, entries(call(root, "GET", "/platform/provider-credentials", nil, 200, "")), 1)
	// One default per level: neither takes the other's away.
	call(root, "PATCH", platformPath, body{"is_default": true}, 200, "")
	require.Equal(t, true, entries(call(w.boss, "GET", "/provider-credentials", nil, 200, ""))[0]["is_default"])
	require.Equal(t, true, entries(call(root, "GET", "/platform/provider-credentials", nil, 200, ""))[0]["is_default"])

	over = call(w.boss, "GET", "/services", nil, 200, "")
	require.Equal(t, "tenant", state(t, over, "llm")["source"])
	require.Equal(t, "openai_compat", state(t, over, "llm")["provider"])
	// Switched off, it is still the tenant's own: nothing falls back.
	call(w.boss, "PATCH", ownPath, body{"enabled": false}, 200, "")
	over = call(w.boss, "GET", "/services", nil, 200, "")
	require.Equal(t, "tenant", state(t, over, "llm")["source"])
	require.Equal(t, "disabled", state(t, over, "llm")["state"])
	require.Contains(t, feature(t, over, "conversation")["missing"], "llm")
	call(w.boss, "PATCH", ownPath, body{"enabled": true}, 200, "")

	// Testing the stored values uses the stored secret and keeps the result.
	p.answer(serviceconf.ProbeResult{Reason: service.WrongKey, Message: "invalid api key", Duration: 120 * time.Millisecond})
	failed := call(w.boss, "POST", "/provider-credentials/test", body{"credential_id": ownID}, 200, "")
	require.Equal(t, false, failed.JSON["ok"])
	require.Equal(t, "wrong_key", failed.JSON["reason"])
	require.Equal(t, true, failed.JSON["saved"])
	require.Equal(t, float64(120), failed.JSON["duration_ms"])
	require.Equal(t, tenantKey, p.last(t).cfg.Secret)
	over = call(w.boss, "GET", "/services", nil, 200, "")
	require.Equal(t, "failing", state(t, over, "llm")["state"])
	require.Equal(t, "wrong_key", state(t, over, "llm")["reason"])
	require.Equal(t, "tenant", state(t, over, "llm")["source"], "a failing one does not give way to the platform's")
	require.Contains(t, feature(t, over, "conversation")["missing"], "llm")

	p.answer(serviceconf.ProbeResult{Text: "OK", Audio: []int16{1, 2, 3}})
	call(w.boss, "POST", "/provider-credentials/test", body{"credential_id": ownID}, 200, "")
	since := state(t, call(w.boss, "GET", "/services", nil, 200, ""), "llm")
	require.Equal(t, "ok", since["state"])
	call(w.boss, "POST", "/provider-credentials/test", body{"credential_id": ownID}, 200, "")
	require.Equal(t, since["ok_since"], state(t, call(w.boss, "GET", "/services", nil, 200, ""), "llm")["ok_since"])

	// Typed values: whoever says where the secret goes must know it.
	typed := body{"base_url": "https://elsewhere.example.com/v1", "model": "m"}
	count := p.count()
	refused := call(w.boss, "POST", "/provider-credentials/test", body{"credential_id": ownID, "config": typed}, 422, "request.validation_failed")
	require.Contains(t, refusedFields(refused), "secret")
	require.Equal(t, count, p.count(), "nothing was sent anywhere")
	tried := call(w.boss, "POST", "/provider-credentials/test", body{"credential_id": ownID, "config": typed, "secret": typedKey}, 200, "")
	require.Equal(t, false, tried.JSON["saved"])
	require.Equal(t, typedKey, p.last(t).cfg.Secret)
	p.answer(serviceconf.ProbeResult{Reason: service.Network})
	call(w.boss, "POST", "/provider-credentials/test", body{"kind": "llm", "provider": "openai_compat", "config": typed, "secret": typedKey}, 200, "")
	require.Equal(t, "ok", state(t, call(w.boss, "GET", "/services", nil, 200, ""), "llm")["state"], "typed values are no status")
	// Addresses are checked before anything is sent.
	call(w.boss, "POST", "/provider-credentials/test", body{"kind": "llm", "provider": "openai_compat",
		"config": body{"base_url": "ftp://example.com", "model": "m"}, "secret": typedKey}, 422, "request.validation_failed")

	// A change of where or what is sent forgets the result.
	call(w.boss, "PATCH", ownPath, body{"secret": tenantKey}, 200, "")
	require.Equal(t, "untested", state(t, call(w.boss, "GET", "/services", nil, 200, ""), "llm")["state"])

	// Mail goes to the operator or to whom they name.
	p.answer(serviceconf.ProbeResult{})
	mail := body{"kind": "email", "provider": "smtp", "config": body{"host": "mail.example.com"}, "secret": typedKey}
	refused = call(w.boss, "POST", "/provider-credentials/test", mail, 422, "request.validation_failed")
	require.Contains(t, refusedFields(refused), "to")
	refused = call(w.boss, "POST", "/provider-credentials/test", body{"kind": "email", "provider": "smtp", "secret": typedKey,
		"to": "me@example.com"}, 422, "request.validation_failed")
	require.Contains(t, refusedFields(refused), "config.host", "what the provider says it needs")
	mail["to"] = "me@example.com"
	call(w.boss, "POST", "/provider-credentials/test", mail, 200, "")
	require.Equal(t, "me@example.com", p.last(t).in.To)

	// A recording is read as WAV.
	var wav bytes.Buffer
	require.NoError(t, audio.WriteWAV(&wav, &audio.WAV{SampleRate: 8000, Channels: 1, Samples: make([]int16, 800)}))
	asr := body{"kind": "asr", "provider": "doubao", "secret": typedKey, "audio": base64.StdEncoding.EncodeToString(wav.Bytes())}
	call(w.boss, "POST", "/provider-credentials/test", asr, 200, "")
	require.Len(t, p.last(t).in.Audio, 1600)
	asr["audio"] = "not audio"
	call(w.boss, "POST", "/provider-credentials/test", asr, 422, "request.validation_failed")

	// The platform's own test uses the platform's secret.
	call(root, "POST", "/platform/provider-credentials/test", body{"credential_id": platformID}, 200, "")
	require.Equal(t, platformKey, p.last(t).cfg.Secret)
	require.Equal(t, "ok", state(t, call(root, "GET", "/platform/services", nil, 200, ""), "llm")["state"])
	p.answer(serviceconf.ProbeResult{Reason: service.Quota})
	call(root, "POST", "/platform/provider-credentials/test", body{"credential_id": platformID}, 200, "")
	require.Equal(t, "quota", state(t, call(root, "GET", "/platform/services", nil, 200, ""), "llm")["reason"])
	// A tenant that uses it sees that it fails, not why.
	call(w.boss, "DELETE", ownPath, nil, 204, "")
	llm = state(t, call(w.boss, "GET", "/services", nil, 200, ""), "llm")
	require.Equal(t, "failing", llm["state"])
	require.NotContains(t, llm, "reason")
	require.NotContains(t, llm, "provider")

	// Calls that cost money are limited.
	p.answer(serviceconf.ProbeResult{})
	var last apitest.Response
	for range 12 {
		last = w.boss.do("POST", "/provider-credentials/test", body{"kind": "llm", "provider": "openai_compat", "config": typed, "secret": typedKey})
		answers.Write(last.Raw)
	}
	expect(t, last, 429, "request.rate_limited")
	call(w.boss, "POST", "/services/try", body{"text": "hi"}, 429, "request.rate_limited")

	system := call(root, "GET", "/platform/system", nil, 200, "")
	require.Len(t, system.JSON["components"], 5)
	require.NotContains(t, string(system.Raw), "://")

	second := call(root, "POST", "/platform/provider-credentials", body{"kind": "llm", "provider": "openai_compat", "name": "Spare",
		"config": llmConfig, "secret": platformKey}, 201, "").String("id")
	call(root, "PATCH", "/platform/provider-credentials/"+second, body{"name": "Main"}, 409, "credential.name_taken")
	// The same request while it still runs.
	spare := body{"kind": "llm", "provider": "openai_compat", "name": "Held", "config": llmConfig, "secret": platformKey}
	release := w.e.KV.Hold()
	done := make(chan apitest.Response)
	go func() {
		done <- root.do("POST", "/platform/provider-credentials", spare, "Idempotency-Key", "held-0001")
	}()
	release.Wait()
	expect(t, root.do("POST", "/platform/provider-credentials", spare, "Idempotency-Key", "held-0001"), 503, "server.unavailable")
	release.Release()
	held := expect(t, <-done, 201, "").String("id")
	expect(t, root.do("POST", "/platform/provider-credentials", body{"kind": "llm", "provider": "openai_compat", "name": "Else",
		"config": llmConfig, "secret": platformKey}, "Idempotency-Key", "held-0001"), 409, "request.idempotency_conflict")
	call(root, "DELETE", "/platform/provider-credentials/"+held, nil, 204, "")
	call(root, "DELETE", "/platform/provider-credentials/"+second, nil, 204, "")
	for range 12 {
		last = root.do("POST", "/platform/provider-credentials/test", body{"credential_id": platformID})
	}
	expect(t, last, 429, "request.rate_limited")

	call(root, "DELETE", platformPath, nil, 204, "")
	call(root, "DELETE", platformPath, nil, 404, "credential.not_found")
	require.Zero(t, rows())

	for _, secret := range []string{platformKey, tenantKey, typedKey} {
		require.NotContains(t, answers.String(), secret, "a secret was served")
	}
	require.NotContains(t, answers.String(), "m-platform")
	// The audit log has the tests; checkSecrets searches it when the test ends.
	all := tenancy.Bypass(t.Context(), tenancy.Background)
	var actions []string
	for _, r := range s.Client(all).AuditLog.Query().AllX(all) {
		actions = append(actions, r.Action)
	}
	for _, want := range []string{"service.test", "tenant.platform_services_on"} {
		require.True(t, slices.Contains(actions, want), want)
	}
}

func TestTryConversation(t *testing.T) {
	parallel(t)
	tryScenario(t, storetest.New(t))
}

func tryScenario(t *testing.T, s *store.Store) {
	w, root, p := serviceWorld(t, s)
	p.trial = serviceconf.TryResult{Heard: "hi", Reply: "hello", Audio: []int16{1, 2},
		Stages: []serviceconf.TryStage{
			{Stage: service.LLM, Provider: "their-vendor", Platform: true, Reason: service.Quota, Message: "their words"},
			{Stage: service.TTS, Provider: "doubao", Duration: time.Second},
		}}
	r := expect(t, w.boss.do("POST", "/services/try", body{"text": "hi", "agent_id": uuid.NewString()}), 200, "")
	require.Equal(t, "hello", r.String("reply"))
	require.NotEmpty(t, r.String("audio"))
	// Of the platform's neither the vendor nor its words.
	require.NotContains(t, string(r.Raw), "their-vendor")
	require.NotContains(t, string(r.Raw), "their words")
	require.Contains(t, string(r.Raw), "doubao")
	expect(t, w.boss.do("POST", "/services/try", body{}), 422, "request.validation_failed")
	expect(t, w.boss.do("POST", "/services/try", body{"audio": "nonsense"}), 422, "request.validation_failed")
	expect(t, w.boss.do("POST", "/services/try", "{"), 400, "request.malformed")
	p.err = serviceconf.ErrNoCharacter
	expect(t, w.boss.do("POST", "/services/try", body{"text": "hi"}), 404, "agent.not_found")
	expect(t, root.do("POST", "/services/try", body{"text": "hi"}), 404, "agent.not_found")
	conversations := s.Client(w.f.ctx).ChatSession.Query().CountX(w.f.ctx)
	require.Zero(t, conversations)
}

func TestUsageShowsWhoseAccount(t *testing.T) {
	parallel(t)
	w := newConsole(t, storetest.New(t))
	c := w.e.Store.Client(w.f.ctx)
	day := w.e.Clock.Now().UTC().Format(time.DateOnly)
	c.UsageRecord.Create().SetDay(day).SetDeviceID(uuid.Nil).SetAsrSeconds(2).SetLlmInputTokens(10).SaveX(w.f.ctx)
	c.UsageRecord.Create().SetDay(day).SetDeviceID(uuid.Nil).SetSource("platform").SetAsrSeconds(3).SaveX(w.f.ctx)
	r := w.get("/usage?from=" + day + "&to=" + day)
	totals := r.JSON["totals"].([]any)
	require.Equal(t, map[string]any{"kind": "asr_seconds", "quantity": float64(5), "platform_quantity": float64(3)}, totals[0])
	require.Equal(t, float64(0), totals[2].(map[string]any)["platform_quantity"])
	require.Len(t, r.JSON["days"], 1)
}

// More accounts must not mean more money: the calls of a tenant are counted
// together too.
func TestServiceCallsAreLimitedPerTenant(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w, boss, _ := serviceWorld(t, s)
		typed := body{"kind": "llm", "provider": "openai_compat", "secret": typedKey,
			"config": body{"base_url": "https://models.example.com/v1", "model": "m"}}
		w.e.Secret(typedKey)
		as := func(i int) admin {
			if i == 0 {
				return boss
			}
			name := "caller" + strconv.Itoa(i)
			account(t, w.e, w.f.id, name, iam.TenantAdmin)
			a, _ := signIn(t, w.e, name)
			return a
		}
		for i := range 6 {
			a := as(i)
			for range 10 {
				expect(t, a.do("POST", "/provider-credentials/test", typed), 200, "")
			}
		}
		next := as(6)
		expect(t, next.do("POST", "/provider-credentials/test", typed), 429, "request.rate_limited")
		expect(t, next.do("POST", "/services/try", body{"text": "hi"}), 429, "request.rate_limited")
	})
}

// A tenant's own mail server must be signed in to and reached encrypted;
// the platform's need not be.
func TestATenantsMailNeedsALogin(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w, boss, _ := serviceWorld(t, s)
		root := boss.without()
		w.e.Secret(typedKey)
		open := body{"security": "none"}
		full := body{"username": "bot", "security": "tls"}
		row := func(name string, config body, secret string) body {
			return body{"kind": "email", "provider": "mail_login", "name": name, "config": config, "secret": secret}
		}
		r := expect(t, boss.do("POST", "/provider-credentials", row("open", open, "")), 422, "request.validation_failed")
		require.Len(t, refusedFields(r), 3)
		for _, field := range []string{"config.security", "config.username", "secret"} {
			require.Contains(t, refusedFields(r), field)
		}
		r = expect(t, boss.do("POST", "/provider-credentials/test",
			body{"kind": "email", "provider": "mail_login", "config": open, "to": "me@example.com"}), 422, "request.validation_failed")
		require.Len(t, refusedFields(r), 3)
		for _, field := range []string{"config.security", "config.username", "secret"} {
			require.Contains(t, refusedFields(r), field)
		}

		id := expect(t, boss.do("POST", "/provider-credentials", row("own", full, typedKey)), 201, "").String("id")
		expect(t, boss.do("PATCH", "/provider-credentials/"+id, body{"secret": ""}), 422, "request.validation_failed")
		expect(t, boss.do("PATCH", "/provider-credentials/"+id, body{"config": open, "secret": typedKey}), 422, "request.validation_failed")

		expect(t, root.do("POST", "/platform/provider-credentials", row("open", open, "")), 201, "")
		expect(t, root.do("POST", "/platform/provider-credentials/test",
			body{"kind": "email", "provider": "mail_login", "config": open, "to": "me@example.com"}), 200, "")
	})
}

func TestExtraBodyTakesNoSecrets(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		_, boss, _ := serviceWorld(t, s)
		row := func(name string, extra body) body {
			return body{"kind": "llm", "provider": "openai_compat", "name": name,
				"config": body{"base_url": "https://models.example.com/v1", "model": "m", "extra_body": extra}}
		}
		for i, name := range []string{"token", "Token", "x-api-key", "X_Api_Key", "api-key", "APIKey", "auth_token",
			"Access-Token", "private_key", "cookie"} {
			for _, extra := range []body{{name: "v"}, {"a": []any{body{"b": body{name: "v"}}}}} {
				r := expect(t, boss.do("POST", "/provider-credentials", row("n"+strconv.Itoa(i), extra)), 422, "request.validation_failed")
				require.Contains(t, refusedFields(r), "config", name)
			}
		}
		expect(t, boss.do("POST", "/provider-credentials", row("fine",
			body{"max_tokens": 5, "thinking": body{"budget_tokens": 1}, "max_completion_tokens": 2, "tokenizer": "x"})), 201, "")
	})
}
