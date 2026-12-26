package api_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api"
	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/tenant"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// The operations of the app contract that the server does not serve yet. A task
// that adds one removes it here; the list only shrinks.
var appNotImplemented = []string{
	"DELETE /members/{member_id}/voiceprint",
	"PUT /members/{member_id}/voiceprint",
}

// Every operation of a contract is served or listed as missing, and nothing is
// served that no contract describes.
func TestOperationsMatchTheContracts(t *testing.T) {
	parallel(t)
	e := apitest.New(t, storetest.New(t), apitest.Options{})
	for name, c := range map[string]struct {
		load    func() (*apitest.Contract, error)
		server  api.Server
		missing []string
	}{
		"app":   {apitest.App, e.App, appNotImplemented},
		"admin": {apitest.Admin, e.Admin, nil},
	} {
		contract, err := c.load()
		require.NoError(t, err)
		mounted, err := c.server.Routes()
		require.NoError(t, err)
		require.NotEmpty(t, mounted)
		want := slices.Concat(mounted, c.missing)
		slices.Sort(want)
		require.Equal(t, contract.Operations(), want, "%s: mounted plus not implemented must be the contract", name)
	}
	f := newTenant(t, e, "acme")
	// What is missing is refused with a problem, which no contract describes.
	for _, q := range []struct {
		method, path string
		status       int
		code         string
	}{
		{"PUT", "/members/x/voiceprint", 404, "request.unknown_route"},
	} {
		r := e.Do(apitest.Request{Method: q.method, Path: appBase + q.path, Unchecked: true,
			Header: map[string]string{"X-App-Key": f.appKey}})
		expect(t, r, q.status, q.code)
	}
}

// Statuses of implemented operations that no test can provoke.
var unreachable = map[string][]int{
	// Nothing in a request to these can be malformed, nothing limits them, and
	// they are never overloaded.
	"GET /brand":             {400, 429, 503},
	"GET /me":                {400, 429, 503},
	"PATCH /me":              {429, 503},
	"POST /auth/sms/send":    {503},
	"POST /auth/sms/login":   {503},
	"POST /auth/email/login": {503},
	"POST /auth/refresh":     {503},
	"POST /auth/logout":      {503},
}

var adminUnreachable = map[string][]int{
	"POST /auth/login":   {503},
	"POST /auth/refresh": {503},
	"POST /auth/logout":  {503},
	// Signed-in operations are not limited, but for guessing a password.
	"GET /me":                             {429, 503},
	"PATCH /me":                           {429, 503},
	"PUT /me/password":                    {503},
	"GET /context":                        {429, 503},
	"GET /tenants":                        {400, 429, 503}, // the header is not read
	"POST /tenants":                       {429},
	"PATCH /tenants/{tenant_id}":          {429, 503},
	"GET /accounts":                       {429, 503},
	"POST /accounts":                      {429},
	"PATCH /accounts/{account_id}":        {429, 503},
	"PUT /accounts/{account_id}/password": {429, 503},
	// The resources. What has no parameter and no body refuses nothing with 422,
	// and only what creates something is kept from running twice.
	"GET /catalog":                 {422, 429, 503},
	"GET /firmware-limits":         {429, 503},
	"GET /firmware-versions":       {429, 503},
	"GET /products":                {429, 503},
	"POST /products":               {429},
	"GET /products/{product_id}":   {422, 429, 503},
	"PATCH /products/{product_id}": {429, 503},
	// Nothing of it can be refused.
	"POST /products/{product_id}/apply-category-defaults": {422, 429, 503},
	"GET /devices":                                                   {429, 503},
	"POST /devices":                                                  {429},
	"GET /devices/{device_id}":                                       {422, 429, 503},
	"GET /devices/{device_id}/messages":                              {422, 503},
	"PATCH /devices/{device_id}":                                     {429, 503},
	"PUT /devices/{device_id}/parent":                                {429, 503},
	"GET /devices/{device_id}/data":                                  {422, 429, 503},
	"GET /devices/{device_id}/history":                               {429, 503},
	"GET /devices/{device_id}/history/buckets":                       {429, 503},
	"POST /devices/{device_id}/properties":                           {429},
	"POST /devices/{device_id}/services/{service_id}":                {429},
	"GET /devices/{device_id}/commands":                              {429, 503},
	"DELETE /devices/{device_id}/commands/{command_id}":              {422, 429, 503},
	"GET /alarms":                                                    {429, 503},
	"POST /alarms/{alarm_id}/acknowledge":                            {422, 429, 503},
	"GET /alarm-rules":                                               {429, 503},
	"POST /alarm-rules":                                              {429},
	"PATCH /alarm-rules/{rule_id}":                                   {429, 503},
	"DELETE /alarm-rules/{rule_id}":                                  {422, 429, 503},
	"GET /groups":                                                    {429, 503},
	"POST /groups":                                                   {429},
	"GET /groups/{group_id}":                                         {422, 429, 503},
	"PATCH /groups/{group_id}":                                       {429, 503},
	"DELETE /groups/{group_id}":                                      {422, 429, 503},
	"POST /groups/{group_id}/devices":                                {429, 503},
	"GET /overview":                                                  {429, 503},
	"GET /categories":                                                {429, 503},
	"POST /categories":                                               {429},
	"PATCH /categories/{category_id}":                                {429, 503},
	"DELETE /categories/{category_id}":                               {422, 429, 503},
	"GET /group-tree":                                                {429, 503},
	"POST /devices/import":                                           {429},
	"POST /devices/{device_id}/reset":                                {429},
	"POST /devices/{device_id}/delete":                               {429},
	"GET /audit-logs":                                                {429, 503},
	"GET /app-users":                                                 {429, 503},
	"POST /app-users/lookup":                                         {429, 503},
	"GET /app-users/{user_id}":                                       {429, 503},
	"PATCH /app-users/{user_id}":                                     {429, 503},
	"GET /app-users/{user_id}/devices":                               {429, 503},
	"POST /app-users/{user_id}/erase":                                {429, 503},
	"GET /conversations":                                             {429, 503},
	"GET /conversations/{session_id}":                                {429, 503},
	"GET /conversations/{session_id}/messages":                       {429, 503},
	"GET /brands":                                                    {429, 503},
	"GET /services/catalog":                                          {429, 503},
	"GET /services":                                                  {429, 503},
	"GET /platform/services":                                         {429, 503},
	"GET /platform/system":                                           {429, 503},
	"GET /platform/provider-credentials":                             {429, 503},
	"POST /platform/provider-credentials":                            {429},
	"PATCH /platform/provider-credentials/{credential_id}":           {429, 503},
	"DELETE /platform/provider-credentials/{credential_id}":          {429, 503},
	"GET /provider-credentials/{credential_id}/voice-slots":          {422, 429, 503},
	"PUT /provider-credentials/{credential_id}/voice-slots":          {429, 503},
	"GET /platform/provider-credentials/{credential_id}/voice-slots": {422, 429, 503},
	"PUT /platform/provider-credentials/{credential_id}/voice-slots": {429, 503},
	"POST /provider-credentials/test":                                {503},
	"POST /platform/provider-credentials/test":                       {503},
	"POST /services/try":                                             {503},
	"GET /brands/{brand_id}":                                         {429, 503},
	"PATCH /brands/{brand_id}":                                       {429, 503},
	"GET /provider-credentials":                                      {429, 503},
	"POST /provider-credentials":                                     {429},
	"PATCH /provider-credentials/{credential_id}":                    {429, 503},
	"DELETE /provider-credentials/{credential_id}":                   {429, 503},
	"GET /agent-templates":                                           {429, 503},
	"POST /agent-templates":                                          {429},
	"GET /agent-templates/{agent_id}":                                {429, 503},
	"PATCH /agent-templates/{agent_id}":                              {429, 503},
	"DELETE /agent-templates/{agent_id}":                             {429, 503},
	"GET /voices":                                                    {429, 503},
	"GET /usage":                                                     {429, 503},
	"GET /products/{product_id}/display":                             {422, 429, 503},
	"PUT /products/{product_id}/display":                             {429, 503},
	// No answer with a claim code is kept, so nothing is kept from running twice.
	"POST /devices/{device_id}/claim-code":   {429, 503},
	"DELETE /devices/{device_id}/claim-code": {422, 429, 503},
	"POST /claim-codes":                      {429, 503},
	// Wake words. Nothing of a GET without a query can be refused.
	"GET /products/{product_id}/wake-words":      {422, 429, 503},
	"POST /products/{product_id}/wake-words":     {429, 503},
	"PATCH /wake-words/{wake_word_id}":           {429, 503},
	"POST /wake-words/{wake_word_id}/models":     {429, 503},
	"PUT /wake-models/{model_id}/file":           {429, 503},
	"PATCH /wake-models/{model_id}":              {429, 503},
	"GET /products/{product_id}/wake-settings":   {422, 429, 503},
	"PUT /products/{product_id}/wake-settings":   {429, 503},
	"GET /products/{product_id}/wake-statistics": {429, 503},
	"GET /products/{product_id}/wake-recordings": {422, 429, 503},
	"GET /products/{product_id}/wake-samples":    {429, 503},
	"GET /wake-samples/{sample_id}":              {422, 429, 503},
	"POST /devices/{device_id}/wake-model":       {429},
	// Firmware. No upload is kept from running twice by a key.
	"GET /firmware":                                 {429, 503},
	"POST /firmware":                                {429, 503},
	"GET /firmware/{firmware_id}":                   {422, 429, 503},
	"PATCH /firmware/{firmware_id}":                 {429, 503},
	"DELETE /firmware/{firmware_id}":                {422, 429, 503},
	"POST /firmware/{firmware_id}/release":          {422, 429, 503},
	"POST /firmware/{firmware_id}/withdraw":         {422, 429, 503},
	"GET /firmware-campaigns":                       {429, 503},
	"POST /firmware-campaigns":                      {429},
	"GET /firmware-campaigns/{campaign_id}":         {422, 429, 503},
	"PATCH /firmware-campaigns/{campaign_id}":       {429, 503},
	"POST /firmware-campaigns/{campaign_id}/start":  {422, 429, 503},
	"POST /firmware-campaigns/{campaign_id}/pause":  {422, 429, 503},
	"POST /firmware-campaigns/{campaign_id}/resume": {422, 429, 503},
	"POST /firmware-campaigns/{campaign_id}/end":    {422, 429, 503},
	"GET /firmware-campaigns/{campaign_id}/devices": {429, 503},
	"GET /devices/{device_id}/firmware":             {422, 429, 503},
	"POST /devices/{device_id}/firmware/upgrade":    {429},
	"POST /devices/{device_id}/firmware/cancel":     {422, 429, 503},
}

// inAcme2 is a platform administrator, signed in anew, acting in the first
// tenant.
func inAcme2(t *testing.T, e *apitest.Env) admin {
	t.Helper()
	a, _ := signIn(t, e, "root")
	all := tenancy.Bypass(t.Context(), tenancy.Background)
	a.tenant = e.Store.Client(all).Tenant.Query().Where(tenant.Slug("acme")).OnlyIDX(all).String()
	return a
}

// Every response is compared with the contract as it goes by; this test also
// makes sure that each documented status of each implemented operation does go
// by. The other tests of the package provoke many of them too.
func TestResponsesMatchTheContracts(t *testing.T) {
	appContract, err := apitest.App()
	require.NoError(t, err)
	adminContract, err := apitest.Admin()
	require.NoError(t, err)
	appContract.Reset()
	adminContract.Reset()

	s := storetest.New(t)
	e := apitest.New(t, s, apitest.Options{})
	f, beta := newTenant(t, e, "acme"), newTenant(t, e, "other")
	account(t, e, uuid.Nil, "root", iam.PlatformAdmin)
	account(t, e, f.id, "boss", iam.TenantAdmin)
	account(t, e, f.id, "eye", iam.Viewer)

	a := app{e: e, key: f.appKey}
	in := register(t, a, "parent@example.com")
	user := a.as(in)
	root, rootIn := signIn(t, e, "root")
	boss, bossIn := signIn(t, e, "boss")

	// App: successes, and what only a request can provoke.
	expect(t, a.do("GET", "/brand", nil), 200, "")
	expect(t, app{e: e, key: "nobody"}.do("GET", "/brand", nil), 403, "app.unknown_key")
	expect(t, a.do("POST", "/auth/sms/send", body{"phone": "+8613800138000"}), 200, "")
	c := e.SMS.Sent()[0].Code
	expect(t, a.do("POST", "/auth/sms/send", body{"phone": "+8613800138000"}), 429, "request.rate_limited")
	expect(t, a.do("POST", "/auth/sms/login", body{"phone": "+8613800138000", "code": other(c)}), 422, "auth.invalid_code")
	expect(t, a.do("POST", "/auth/sms/login", body{"phone": "+8613800138000", "code": c}), 200, "")
	expect(t, a.do("POST", "/auth/sms/login", body{"phone": "+8613800138000", "code": c}), 410, "auth.code_expired")
	e.SMS.Fail(true)
	expect(t, a.do("POST", "/auth/sms/send", body{"phone": "+8613800138001"}), 502, "auth.sms_send_failed")
	e.SMS.Fail(false)

	dup := body{"email": "parent@example.com", "password": userPassword, "nickname": "x"}
	expect(t, a.do("POST", "/auth/email/register", dup), 409, "auth.email_taken")
	expect(t, a.do("POST", "/auth/email/login", body{"email": "parent@example.com", "password": userPassword}), 200, "")
	expect(t, a.do("POST", "/auth/refresh", body{"refresh_token": in.String("refresh_token")}), 200, "")
	expect(t, a.do("POST", "/auth/refresh", body{"refresh_token": "never-issued-token"}), 401, "auth.refresh_token_invalid")
	expect(t, a.do("POST", "/auth/logout", body{"refresh_token": "never-issued-token"}), 204, "")
	expect(t, user.do("GET", "/me", nil), 200, "")
	expect(t, a.do("GET", "/me", nil), 401, "auth.token_invalid")
	expect(t, user.do("PATCH", "/me", body{"nickname": "Mum"}), 200, "")
	expect(t, a.do("PATCH", "/me", body{"nickname": "Mum"}), 401, "auth.token_invalid")
	stranger := user
	stranger.key = beta.appKey
	expect(t, stranger.do("GET", "/me", nil), 403, "app.tenant_mismatch")
	expect(t, stranger.do("PATCH", "/me", body{}), 403, "app.tenant_mismatch")

	appPosts := []string{"/auth/sms/send", "/auth/sms/login", "/auth/email/register", "/auth/email/login", "/auth/refresh", "/auth/logout"}
	for _, path := range appPosts {
		expect(t, a.do("POST", path, "{"), 400, "request.malformed")
		expect(t, a.do("POST", path, "{}"), 422, "request.validation_failed")
		expect(t, app{e: e, key: "nobody"}.do("POST", path, "{}"), 403, "app.unknown_key")
	}
	expect(t, user.do("PATCH", "/me", "{"), 400, "request.malformed")
	expect(t, user.do("PATCH", "/me", "{}"), 422, "request.validation_failed")

	// The limits per address.
	flood := func(path string, in body, n int) {
		caller := app{e: e, key: f.appKey, from: "198.51.100.50:1"}
		var last apitest.Response
		for range n + 1 {
			last = caller.do("POST", path, in)
		}
		expect(t, last, 429, "request.rate_limited")
	}
	flood("/auth/sms/login", body{"phone": "+8613800138002", "code": "000000"}, 30)
	flood("/auth/email/login", body{"email": "nobody@example.com", "password": "not-the-password"}, 30)
	flood("/auth/email/register", dup, 10)
	flood("/auth/refresh", body{"refresh_token": "never-issued-token"}, 60)
	flood("/auth/logout", body{"refresh_token": "never-issued-token"}, 60)

	// Admin.
	anon := admin{e: e}
	expect(t, anon.do("POST", "/auth/refresh", body{"refresh_token": rootIn.String("refresh_token")}), 200, "")
	expect(t, anon.do("POST", "/auth/refresh", body{"refresh_token": "never-issued-token"}), 401, "auth.refresh_token_invalid")
	expect(t, anon.do("POST", "/auth/logout", body{"refresh_token": "never-issued-token"}), 204, "")
	expect(t, anon.do("POST", "/auth/login", body{"username": "root", "password": "not-the-password"}), 422, "auth.invalid_credentials")

	for _, path := range []string{"/auth/login", "/auth/refresh", "/auth/logout"} {
		expect(t, anon.do("POST", path, "{"), 400, "request.malformed")
		expect(t, anon.do("POST", path, "{}"), 422, "request.validation_failed")
	}

	eye, eyeIn := signIn(t, e, "eye")
	inAcme := root
	inAcme.tenant = f.id.String()
	lost := root
	lost.tenant = uuid.NewString()
	broken := root
	broken.tenant = "nonsense"

	r := expect(t, inAcme.do("POST", "/accounts", body{"username": "ops", "password": consolePassword, "role": "operator"}), 201, "")
	ops := "/accounts/" + r.String("id")
	tenantPath := "/tenants/" + beta.id.String()
	expect(t, root.do("POST", "/tenants", body{"name": "New", "slug": "new"}), 201, "")
	expect(t, root.do("POST", "/tenants", body{"name": "New", "slug": "new"}), 409, "tenant.already_exists")
	expect(t, inAcme.do("POST", "/accounts", body{"username": "ops", "password": consolePassword, "role": "viewer"}), 409, "account.username_taken")
	expect(t, root.do("GET", "/tenants", nil), 200, "")
	expect(t, root.do("PATCH", tenantPath, body{"status": "suspended"}), 200, "")
	expect(t, root.do("PATCH", "/tenants/"+uuid.NewString(), body{"status": "active"}), 404, "tenant.not_found")
	expect(t, boss.do("GET", "/accounts", nil), 200, "")
	expect(t, boss.do("PATCH", ops, body{"status": "disabled"}), 200, "")
	expect(t, boss.do("PUT", ops+"/password", body{"password": consolePassword}), 204, "")
	expect(t, boss.do("PATCH", "/accounts/"+uuid.NewString(), body{"status": "disabled"}), 404, "account.not_found")
	expect(t, boss.do("PUT", "/accounts/"+uuid.NewString()+"/password", body{"password": consolePassword}), 404, "account.not_found")
	self := "/accounts/" + bossIn.Object("account")["id"].(string)
	expect(t, boss.do("PATCH", self, body{"role": "viewer"}), 409, "account.self_change_not_allowed")
	expect(t, boss.do("PUT", self+"/password", body{"password": consolePassword}), 409, "account.self_change_not_allowed")
	expect(t, boss.do("GET", "/me", nil), 200, "")
	expect(t, boss.do("PATCH", "/me", body{"locale": "en"}), 200, "")
	expect(t, boss.do("GET", "/context", nil), 200, "")
	expect(t, boss.do("PUT", "/me/password", body{"old_password": consolePassword, "new_password": consolePassword}), 204, "")

	// So that conversations and recordings answer root as other operations do.
	expect(t, root.do("PATCH", "/accounts/"+rootIn.Object("account")["id"].(string),
		body{"grants": []string{"conversation.read", "wake_recording.export"}}), 200, "")

	platformRow := "/platform/provider-credentials/" + uuid.NewString()
	signed := []struct{ method, path, body string }{
		{"GET", "/me", ""}, {"PATCH", "/me", `{"locale":"en"}`}, {"PUT", "/me/password", `{}`}, {"GET", "/context", ""},
		{"GET", "/tenants", ""}, {"POST", "/tenants", `{}`}, {"PATCH", tenantPath, `{}`},
		{"GET", "/accounts", ""}, {"POST", "/accounts", `{}`}, {"PATCH", ops, `{}`}, {"PUT", ops + "/password", `{}`},
		{"GET", "/platform/services", ""}, {"GET", "/platform/system", ""},
		{"GET", "/platform/provider-credentials", ""}, {"POST", "/platform/provider-credentials", `{}`},
		{"POST", "/platform/provider-credentials/test", `{}`},
		{"PATCH", platformRow, `{}`}, {"DELETE", platformRow, ""},
		{"GET", platformRow + "/voice-slots", ""}, {"PUT", platformRow + "/voice-slots", `{}`},
	}
	signed = append(signed, consoleOperations()...)
	for _, q := range signed {
		var b any
		if q.body != "" {
			b = q.body
		}
		platformOnly := strings.HasPrefix(q.path, "/tenants") || strings.HasPrefix(q.path, "/platform")
		expect(t, anon.do(q.method, q.path, b), 401, "auth.token_invalid")
		withHeader := eye
		withHeader.tenant = f.id.String()
		expect(t, withHeader.do(q.method, q.path, b), 403, "admin.tenant_header_not_allowed")
		if !platformOnly {
			expect(t, broken.do(q.method, q.path, b), 400, "request.malformed")
			expect(t, lost.do(q.method, q.path, b), 404, "tenant.not_found")
		}
		if q.body != "" {
			who := root
			if !platformOnly && !strings.HasPrefix(q.path, "/me") {
				who = inAcme
			}
			expect(t, who.do(q.method, q.path, "{"), 400, "request.malformed")
			if q.path != "/me" {
				expect(t, who.do(q.method, q.path, "{}"), 422, "request.validation_failed")
			}
		}
	}
	expect(t, root.do("PATCH", "/me", "{}"), 422, "request.validation_failed")
	provokeConsole(t, e, inAcme)
	expect(t, root.do("GET", "/tenants?limit=0", nil), 422, "request.validation_failed")
	expect(t, root.do("GET", "/platform/provider-credentials?limit=0", nil), 422, "request.validation_failed")
	expect(t, boss.do("GET", "/accounts?limit=0", nil), 422, "request.validation_failed")
	expect(t, broken.do("GET", "/context", nil), 400, "request.malformed")
	// A malformed list request, for the operations without a body.
	rootBroken := root
	rootBroken.tenant = "nonsense"
	expect(t, rootBroken.do("GET", "/me", nil), 400, "request.malformed")

	// An identical request still running.
	stuck := e.KV
	for _, q := range []struct {
		path string
		who  admin
		in   body
	}{
		{"/tenants", root, body{"name": "Slow", "slug": "slow"}},
		{"/accounts", inAcme, body{"username": "slow", "password": consolePassword, "role": "viewer"}},
	} {
		release := stuck.Hold()
		done := make(chan apitest.Response)
		go func() { done <- q.who.do("POST", q.path, q.in, "Idempotency-Key", "running-0001") }()
		release.Wait()
		expect(t, q.who.do("POST", q.path, q.in, "Idempotency-Key", "running-0001"), 503, "server.unavailable")
		release.Release()
		expect(t, <-done, 201, "")
		changed := body{"name": "Fast", "slug": "fast", "username": "fast", "password": consolePassword, "role": "viewer"}
		if q.path == "/tenants" {
			changed = body{"name": "Fast", "slug": "fast"}
		} else {
			delete(changed, "name")
			delete(changed, "slug")
		}
		expect(t, q.who.do("POST", q.path, changed, "Idempotency-Key", "running-0001"), 409, "request.idempotency_conflict")
	}
	release := stuck.Hold()
	done := make(chan apitest.Response)
	slow := body{"email": "slow@example.com", "password": userPassword, "nickname": "Slow"}
	go func() { done <- a.do("POST", "/auth/email/register", slow, "Idempotency-Key", "running-0002") }()
	release.Wait()
	expect(t, a.do("POST", "/auth/email/register", slow, "Idempotency-Key", "running-0002"), 503, "server.unavailable")
	release.Release()
	expect(t, <-done, 201, "")

	// Permissions.
	for _, q := range signed {
		if strings.HasPrefix(q.path, "/tenants") || strings.HasPrefix(q.path, "/accounts") || strings.HasPrefix(q.path, "/platform") {
			var b any
			if q.body != "" {
				b = q.body
			}
			expect(t, eye.do(q.method, q.path, b), 403, "admin.permission_denied")
		}
	}
	// Expired and disabled.
	e.Clock.Advance(16 * time.Minute)
	for _, q := range signed {
		expect(t, eye.do(q.method, q.path, nil), 401, "auth.token_expired")
	}
	expect(t, user.do("GET", "/me", nil), 401, "auth.token_expired")
	current := a.as(expect(t, a.do("POST", "/auth/email/login", body{"email": "parent@example.com", "password": userPassword}), 200, ""))
	refreshable := expect(t, a.do("POST", "/auth/email/login", body{"email": "parent@example.com", "password": userPassword}), 200, "")
	require.NoError(t, e.Store.Client(f.ctx).EndUser.Update().SetStatus(enduser.StatusDisabled).Exec(f.ctx))
	expect(t, a.do("POST", "/auth/email/login", body{"email": "parent@example.com", "password": userPassword}), 403, "auth.account_disabled")
	expect(t, current.do("GET", "/me", nil), 403, "auth.account_disabled")
	expect(t, current.do("PATCH", "/me", body{"nickname": "x"}), 403, "auth.account_disabled")
	expect(t, a.do("POST", "/auth/refresh", body{"refresh_token": refreshable.String("refresh_token")}), 403, "auth.account_disabled")
	// The disabled console account's side of every operation.
	account(t, e, f.id, "gone", iam.TenantAdmin)
	gone, goneIn := signIn(t, e, "gone")
	expect(t, inAcme2(t, e).do("PATCH", "/accounts/"+goneIn.Object("account")["id"].(string), body{"status": "disabled"}), 200, "")
	for _, q := range signed {
		var b any
		if q.body != "" {
			b = q.body
		}
		expect(t, gone.do(q.method, q.path, b), 403, "auth.account_disabled")
	}
	expect(t, anon.do("POST", "/auth/login", body{"username": "gone", "password": consolePassword}), 403, "auth.account_disabled")
	// Guessing on the sign-in and password operations.
	var last apitest.Response
	for range 11 {
		last = admin{e: e, from: "198.51.100.60:1"}.do("POST", "/auth/login", body{"username": "nobody", "password": "not-the-password"})
	}
	expect(t, last, 429, "auth.too_many_attempts")
	guesser := inAcme2(t, e)
	for range 11 {
		last = guesser.do("PUT", "/me/password", body{"old_password": "not-the-password", "new_password": consolePassword})
	}
	expect(t, last, 429, "auth.too_many_attempts")
	for _, path := range []string{"/auth/refresh", "/auth/logout"} {
		for range 61 {
			last = admin{e: e, from: "198.51.100.61:1"}.do("POST", path, body{"refresh_token": "never-issued-token"})
		}
		expect(t, last, 429, "request.rate_limited")
	}
	current2 := expect(t, anon.do("POST", "/auth/refresh", body{"refresh_token": eyeIn.String("refresh_token")}), 200, "")
	account(t, e, uuid.Nil, "root3", iam.PlatformAdmin)
	platform, _ := signIn(t, e, "root3")
	expect(t, platform.do("PATCH", "/tenants/"+f.id.String(), body{"status": "suspended"}), 200, "")
	expect(t, anon.do("POST", "/auth/refresh", body{"refresh_token": current2.String("refresh_token")}), 403, "tenant.suspended")

	resources := provokeResources(t, s)

	// With the database gone, every operation answers with a problem.
	require.NoError(t, s.Close())
	resources.broken()
	root.token, boss.token = "", ""
	for _, path := range appPosts {
		in := map[string]body{
			"/auth/sms/send":       {"phone": "+8613800138009"},
			"/auth/sms/login":      {"phone": "+8613800138009", "code": "000000"},
			"/auth/email/register": {"email": "z@example.com", "password": userPassword, "nickname": "z"},
			"/auth/email/login":    {"email": "z@example.com", "password": userPassword},
			"/auth/refresh":        {"refresh_token": "never-issued-token"},
			"/auth/logout":         {"refresh_token": "never-issued-token"},
		}[path]
		expect(t, a.do("POST", path, in), 500, "server.internal")
	}
	expect(t, a.do("GET", "/brand", nil), 500, "server.internal")
	expect(t, a.do("GET", "/me", nil), 500, "server.internal")
	expect(t, a.do("PATCH", "/me", body{"nickname": "x"}), 500, "server.internal")
	expect(t, anon.do("POST", "/auth/login", body{"username": "untried", "password": consolePassword}), 500, "server.internal")
	expect(t, anon.do("POST", "/auth/refresh", body{"refresh_token": "never-issued-token"}), 500, "server.internal")
	expect(t, anon.do("POST", "/auth/logout", body{"refresh_token": "never-issued-token"}), 500, "server.internal")
	// A token that is well signed gets as far as the database.
	stale := admin{e: e, token: rootIn.String("access_token")}
	e.Clock.Advance(-16 * time.Minute)
	for _, q := range signed {
		who := stale
		if slices.Contains(consoleOperations(), q) {
			who.tenant = f.id.String()
		}
		expect(t, who.do(q.method, q.path, nil), 500, "server.internal")
	}
	require.NotContains(t, expect(t, a.do("GET", "/brand", nil), 500, "server.internal").String("detail"), "database")

	for _, c := range []struct {
		contract    *apitest.Contract
		server      api.Server
		unreachable map[string][]int
	}{
		{appContract, e.App, unreachable},
		{adminContract, e.Admin, adminUnreachable},
	} {
		mounted, err := c.server.Routes()
		require.NoError(t, err)
		var missing []string
		for _, op := range mounted {
			for _, status := range c.contract.Statuses(op) {
				if !c.contract.Covered(op, status) && !slices.Contains(c.unreachable[op], status) {
					missing = append(missing, fmt.Sprintf("%s %d", op, status))
				}
			}
		}
		require.Empty(t, missing, "statuses that no request provoked")
	}
}
