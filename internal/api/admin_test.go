package api_test

import (
	"encoding/base64"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/auditlog"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

const newPassword = "another-long-password"

func items(r apitest.Response) []string {
	var out []string
	list, _ := r.JSON["items"].([]any)
	for _, v := range list {
		m := v.(map[string]any)
		name, _ := m["username"].(string)
		if name == "" {
			name, _ = m["slug"].(string)
		}
		out = append(out, name)
	}
	return out
}

func TestTenantsAndContext(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		e := apitest.New(t, s, apitest.Options{})
		account(t, e, uuid.Nil, "root", iam.PlatformAdmin)
		root, in := signIn(t, e, "ROOT")
		require.Nil(t, in.Object("account")["tenant_id"])

		r := expect(t, root.do("GET", "/context", nil), 200, "")
		require.Nil(t, r.JSON["tenant"])
		require.Contains(t, r.JSON["permissions"], "tenant.manage")
		require.Equal(t, []any{"activation_code", "preregistered"}, r.JSON["provisioning_modes"])
		require.NotEmpty(t, r.JSON["categories"])

		made := body{"name": "Acme", "slug": "acme", "locale": "en-US", "timezone": "Europe/Berlin"}
		created := expect(t, root.do("POST", "/tenants", made, "Idempotency-Key", "tenant-000001"), 201, "")
		again := expect(t, root.do("POST", "/tenants", made, "Idempotency-Key", "tenant-000001"), 201, "")
		require.Equal(t, created.String("id"), again.String("id"))
		expect(t, root.do("POST", "/tenants", made), 409, "tenant.already_exists")
		expect(t, root.do("POST", "/tenants", body{"name": "B", "slug": "other", "app_key": "acme"}), 409, "tenant.already_exists")
		for field, in := range map[string]body{
			"slug:invalid_format":           {"name": "x", "slug": "Not A Slug"},
			"timezone:invalid_format":       {"name": "x", "slug": "tz", "timezone": "Local"},
			"default_locale:invalid_format": {"name": "x", "slug": "loc", "locale": "en_us"},
		} {
			r := expect(t, root.do("POST", "/tenants", in), 422, "request.validation_failed")
			require.Equal(t, []string{field}, r.Fields())
		}
		expect(t, root.do("POST", "/tenants", body{"name": "Beta", "slug": "beta"}), 201, "")

		r = expect(t, root.do("GET", "/tenants?limit=1", nil), 200, "")
		require.Equal(t, []string{"acme"}, items(r))
		r = expect(t, root.do("GET", "/tenants?limit=1&cursor="+r.String("next_cursor"), nil), 200, "")
		require.Equal(t, []string{"beta"}, items(r))
		require.Empty(t, r.String("next_cursor"))
		r = expect(t, root.do("GET", "/tenants?limit=101", nil), 422, "request.validation_failed")
		require.Equal(t, []string{"limit:out_of_range"}, r.Fields())

		acme := created.String("id")
		inAcme := root
		inAcme.tenant = acme
		r = expect(t, inAcme.do("GET", "/context", nil), 200, "")
		require.Equal(t, "Europe/Berlin", r.Object("tenant")["timezone"])
		require.Equal(t, "acme", r.Object("tenant")["brands"].([]any)[0].(map[string]any)["app_key"])
		expect(t, inAcme.do("GET", "/me", nil), 200, "")

		bad := root
		bad.tenant = "nonsense"
		expect(t, bad.do("GET", "/context", nil), 400, "request.malformed")
		bad.tenant = uuid.NewString()
		expect(t, bad.do("GET", "/context", nil), 404, "tenant.not_found")

		// Suspending refuses the tenant's console and app at once; the platform
		// administrator still gets in.
		account(t, e, uuid.MustParse(acme), "boss", iam.TenantAdmin)
		boss, bossIn := signIn(t, e, "boss")
		parent := app{e: e, key: "acme"}
		parent = parent.as(register(t, parent, "parent@example.com"))

		r = expect(t, root.do("PATCH", "/tenants/"+acme, body{"status": "suspended"}), 200, "")
		require.Equal(t, "suspended", r.String("status"))
		expect(t, boss.do("GET", "/me", nil), 403, "tenant.suspended")
		expect(t, admin{e: e}.do("POST", "/auth/login", body{"username": "boss", "password": consolePassword}), 403, "tenant.suspended")
		expect(t, admin{e: e}.do("POST", "/auth/refresh", body{"refresh_token": bossIn.String("refresh_token")}), 403, "tenant.suspended")
		expect(t, parent.do("GET", "/me", nil), 403, "app.suspended")
		expect(t, inAcme.do("GET", "/context", nil), 200, "")
		expect(t, root.do("PATCH", "/tenants/"+acme, body{"status": "active"}), 200, "")
		expect(t, boss.do("GET", "/me", nil), 200, "")

		expect(t, root.do("PATCH", "/tenants/"+uuid.NewString(), body{"status": "active"}), 404, "tenant.not_found")
		expect(t, root.do("PATCH", "/tenants/"+acme, body{"status": "gone"}), 422, "request.validation_failed")
		// Tenants are the platform's business.
		expect(t, boss.do("GET", "/tenants", nil), 403, "admin.permission_denied")
		expect(t, boss.do("POST", "/tenants", made), 403, "admin.permission_denied")
		expect(t, boss.do("PATCH", "/tenants/"+acme, body{"status": "active"}), 403, "admin.permission_denied")

		all := tenancy.Bypass(t.Context(), tenancy.Background)
		for _, action := range []string{"tenant.create", "tenant.suspend", "tenant.resume", "admin.sign_in"} {
			require.True(t, e.Store.Client(all).AuditLog.Query().Where(auditlog.Action(action),
				auditlog.OutcomeEQ(auditlog.OutcomeSuccess)).ExistX(all), action)
		}
		require.True(t, e.Store.Client(all).AuditLog.Query().Where(auditlog.Action("admin.sign_in"),
			auditlog.OutcomeEQ(auditlog.OutcomeFailure)).ExistX(all))
	})
}

func TestAccounts(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		e := apitest.New(t, s, apitest.Options{})
		rootAccount := account(t, e, uuid.Nil, "root", iam.PlatformAdmin)
		acme, beta := newTenant(t, e, "acme"), newTenant(t, e, "beta")
		root, _ := signIn(t, e, "root")
		e.Secret(newPassword)

		// The platform administrator makes the tenants' administrators.
		expect(t, root.do("POST", "/accounts", body{"username": "boss", "password": consolePassword, "role": "tenant_admin"}),
			403, "account.role_not_allowed") // no tenant named
		inAcme, inBeta := root, root
		inAcme.tenant, inBeta.tenant = acme.id.String(), beta.id.String()
		expect(t, inAcme.do("POST", "/accounts", body{"username": "x-platform", "password": consolePassword, "role": "platform_admin"}),
			403, "account.role_not_allowed")
		r := expect(t, inAcme.do("POST", "/accounts", body{"username": "boss", "password": consolePassword,
			"role": "tenant_admin", "email": "Boss@Example.com"}), 201, "")
		bossID := r.String("id")
		require.Equal(t, "boss@example.com", r.String("email"))
		require.Equal(t, acme.id.String(), r.String("tenant_id"))
		expect(t, inBeta.do("POST", "/accounts", body{"username": "boss", "password": consolePassword, "role": "viewer"}),
			409, "account.username_taken")
		expect(t, inBeta.do("POST", "/accounts", body{"username": "boss2", "password": consolePassword, "role": "viewer",
			"email": "boss@example.com"}), 409, "account.email_taken")
		r = expect(t, inBeta.do("POST", "/accounts", body{"username": "beta-boss", "password": consolePassword, "role": "tenant_admin"}), 201, "")
		betaBossID := r.String("id")

		boss, _ := signIn(t, e, "boss")
		r = expect(t, boss.do("POST", "/accounts", body{"username": "ops", "password": consolePassword, "role": "operator"}), 201, "")
		opsID := r.String("id")
		r = expect(t, boss.do("POST", "/accounts", body{"username": "eye", "password": consolePassword, "role": "viewer"}), 201, "")
		eyeID := r.String("id")
		for _, role := range []string{"platform_admin", "tenant_admin"} {
			expect(t, boss.do("POST", "/accounts", body{"username": "nope", "password": consolePassword, "role": role}),
				403, "account.role_not_allowed")
		}
		for field, in := range map[string]body{
			"password:too_short":      {"username": "nope", "password": "short", "role": "viewer"},
			"username:invalid_format": {"username": "No Such", "password": consolePassword, "role": "viewer"},
			"role:not_allowed":        {"username": "nope", "password": consolePassword, "role": "root"},
		} {
			r := expect(t, boss.do("POST", "/accounts", in), 422, "request.validation_failed")
			require.Equal(t, []string{field}, r.Fields())
		}

		// Own tenant only, and no way to say otherwise.
		r = expect(t, boss.do("GET", "/accounts", nil), 200, "")
		require.Equal(t, []string{"boss", "ops", "eye"}, items(r))
		intruder := boss
		intruder.tenant = beta.id.String()
		expect(t, intruder.do("GET", "/accounts", nil), 403, "admin.tenant_header_not_allowed")
		intruder.tenant = acme.id.String()
		expect(t, intruder.do("GET", "/me", nil), 403, "admin.tenant_header_not_allowed")
		for _, id := range []string{betaBossID, rootAccount.ID.String(), uuid.NewString(), "nonsense"} {
			expect(t, boss.do("PATCH", "/accounts/"+id, body{"status": "disabled"}), 404, "account.not_found")
			expect(t, boss.do("PUT", "/accounts/"+id+"/password", body{"password": newPassword}), 404, "account.not_found")
		}
		// Nobody raises themselves.
		expect(t, boss.do("PATCH", "/accounts/"+bossID, body{"role": "platform_admin"}), 409, "account.self_change_not_allowed")
		expect(t, boss.do("PATCH", "/accounts/"+opsID, body{"role": "platform_admin"}), 403, "account.role_not_allowed")
		expect(t, boss.do("PATCH", "/accounts/"+opsID, body{"role": "tenant_admin"}), 403, "account.role_not_allowed")
		expect(t, inAcme.do("PATCH", "/accounts/"+opsID, body{"role": "platform_admin"}), 403, "account.role_not_allowed")
		expect(t, boss.do("PUT", "/accounts/"+bossID+"/password", body{"password": newPassword}), 409, "account.self_change_not_allowed")

		ops, opsIn := signIn(t, e, "ops")
		eye, _ := signIn(t, e, "eye")
		for _, c := range []admin{ops, eye} {
			expect(t, c.do("GET", "/accounts", nil), 403, "admin.permission_denied")
			expect(t, c.do("POST", "/accounts", body{"username": "nope", "password": consolePassword, "role": "viewer"}), 403, "admin.permission_denied")
			expect(t, c.do("PATCH", "/accounts/"+opsID, body{"role": "tenant_admin"}), 403, "admin.permission_denied")
			expect(t, c.do("PUT", "/accounts/"+opsID+"/password", body{"password": newPassword}), 403, "admin.permission_denied")
		}

		// A role changes what the next request may do.
		expect(t, inAcme.do("PATCH", "/accounts/"+eyeID, body{"role": "tenant_admin"}), 200, "")
		expect(t, eye.do("GET", "/accounts", nil), 200, "")
		expect(t, boss.do("PATCH", "/accounts/"+eyeID, body{"role": "viewer"}), 403, "account.role_not_allowed")
		expect(t, inAcme.do("PATCH", "/accounts/"+eyeID, body{"role": "viewer"}), 200, "")
		expect(t, eye.do("GET", "/accounts", nil), 403, "admin.permission_denied")

		// Disabling takes effect at once, with the access token still valid.
		expect(t, boss.do("PATCH", "/accounts/"+opsID, body{"status": "disabled"}), 200, "")
		expect(t, ops.do("GET", "/me", nil), 403, "auth.account_disabled")
		expect(t, admin{e: e}.do("POST", "/auth/login", body{"username": "ops", "password": consolePassword}), 403, "auth.account_disabled")
		expect(t, admin{e: e}.do("POST", "/auth/refresh", body{"refresh_token": opsIn.String("refresh_token")}), 401, "auth.refresh_token_invalid")
		expect(t, boss.do("PATCH", "/accounts/"+opsID, body{"status": "active"}), 200, "")
		// Its old sign-in does not come back with it.
		expect(t, ops.do("GET", "/me", nil), 401, "auth.token_invalid")

		// A reset ends the sign-ins of the account.
		ops, _ = signIn(t, e, "ops")
		expect(t, boss.do("PUT", "/accounts/"+opsID+"/password", body{"password": newPassword}), 204, "")
		expect(t, ops.do("GET", "/me", nil), 401, "auth.token_invalid")
		expect(t, admin{e: e}.do("POST", "/auth/login", body{"username": "ops", "password": newPassword}), 200, "")

		// A cursor belongs to one tenant and one list.
		r = expect(t, boss.do("GET", "/accounts?limit=2", nil), 200, "")
		cursor := r.String("next_cursor")
		require.NotEmpty(t, cursor)
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		require.NoError(t, err)
		opsUUID := uuid.MustParse(opsID)
		require.NotContains(t, string(raw), string(opsUUID[10:]), "the id shows")
		expect(t, boss.do("GET", "/accounts?limit=2&cursor="+cursor, nil), 200, "")
		betaBoss, _ := signIn(t, e, "beta-boss")
		forged := []byte(cursor)
		forged[len(forged)/2] ^= 1
		for _, c := range []struct {
			who  admin
			path string
		}{
			{betaBoss, "/accounts?cursor=" + cursor},
			{inBeta, "/accounts?cursor=" + cursor},
			{root, "/accounts?cursor=" + cursor},
			{root, "/tenants?cursor=" + cursor},
			{boss, "/accounts?cursor=" + string(forged)},
			{boss, "/accounts?cursor=" + base64.RawURLEncoding.EncodeToString(opsUUID[:])},
			{boss, "/accounts?cursor=%21"},
		} {
			r := expect(t, c.who.do("GET", c.path, nil), 422, "request.validation_failed")
			require.Equal(t, []string{"cursor:invalid_format"}, r.Fields(), c.path)
		}

		// Platform administrators manage each other, without naming a tenant.
		r = expect(t, root.do("POST", "/accounts", body{"username": "root2", "password": consolePassword, "role": "platform_admin"}), 201, "")
		root2ID := r.String("id")
		require.Equal(t, []string{"root", "root2"}, items(expect(t, root.do("GET", "/accounts", nil), 200, "")))
		expect(t, root.do("PATCH", "/accounts/"+root2ID, body{"role": "viewer"}), 403, "account.role_not_allowed")
		expect(t, root.do("PATCH", "/accounts/"+rootAccount.ID.String(), body{"status": "disabled"}), 409, "account.self_change_not_allowed")
		expect(t, root.do("PATCH", "/accounts/"+root2ID, body{"status": "disabled"}), 200, "")

		// The log of a tenant holds its own changes only.
		rows := e.Store.Client(acme.ctx).AuditLog.Query().Where(auditlog.ActionHasPrefix("account.")).AllX(acme.ctx)
		require.NotEmpty(t, rows)
		for _, row := range rows {
			require.Equal(t, acme.id, *row.TenantID)
			require.NotEmpty(t, row.ActorID)
			require.NotEmpty(t, row.IP)
		}
	})
}

func TestOwnAccount(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		e := apitest.New(t, s, apitest.Options{})
		acme := newTenant(t, e, "acme")
		account(t, e, acme.id, "boss", iam.TenantAdmin)
		here, hereIn := signIn(t, e, "boss")
		there, thereIn := signIn(t, e, "boss")
		e.Secret(newPassword)

		r := expect(t, here.do("PATCH", "/me", body{"locale": "en-US"}), 200, "")
		require.Equal(t, "en-US", r.String("locale"))
		// The account's language, when the request names none.
		r = expect(t, here.do("GET", "/tenants", nil), 403, "admin.permission_denied")
		require.Equal(t, "You do not have permission to do this", r.String("detail"))
		r = expect(t, here.do("GET", "/tenants", nil, "Accept-Language", "zh-CN"), 403, "admin.permission_denied")
		require.Equal(t, "没有执行此操作的权限", r.String("detail"))
		expect(t, here.do("PATCH", "/me", body{"locale": "en_US"}), 422, "request.validation_failed")
		expect(t, here.do("PATCH", "/me", body{}), 422, "request.validation_failed")
		expect(t, here.do("PATCH", "/me", body{"role": "platform_admin"}), 422, "request.validation_failed")

		change := func(old, password string) apitest.Response {
			return here.do("PUT", "/me/password", body{"old_password": old, "new_password": password})
		}
		expect(t, change("not-my-password", newPassword), 422, "auth.invalid_credentials")
		expect(t, change(consolePassword, "short"), 422, "request.validation_failed")
		expect(t, change(consolePassword, newPassword), 204, "")
		expect(t, here.do("GET", "/me", nil), 200, "")
		expect(t, there.do("GET", "/me", nil), 401, "auth.token_invalid")
		anon := admin{e: e}
		expect(t, anon.do("POST", "/auth/refresh", body{"refresh_token": thereIn.String("refresh_token")}), 401, "auth.refresh_token_invalid")

		// Refresh rotates; signing out ends the access token too.
		next := expect(t, anon.do("POST", "/auth/refresh", body{"refresh_token": hereIn.String("refresh_token")}), 200, "")
		expect(t, anon.do("POST", "/auth/logout", body{"refresh_token": next.String("refresh_token")}), 204, "")
		expect(t, here.do("GET", "/me", nil), 401, "auth.token_invalid")
		expect(t, anon.do("POST", "/auth/refresh", body{"refresh_token": next.String("refresh_token")}), 401, "auth.refresh_token_invalid")
		expect(t, anon.do("POST", "/auth/logout", body{"refresh_token": next.String("refresh_token")}), 204, "")

		// Guessing the old password is bounded like signing in.
		here = anon
		here.token = expect(t, anon.do("POST", "/auth/login", body{"username": "boss", "password": newPassword}), 200, "").String("access_token")
		for range 10 {
			expect(t, change("not-my-password", consolePassword), 422, "auth.invalid_credentials")
		}
		expect(t, change(newPassword, consolePassword), 429, "auth.too_many_attempts")
		expect(t, anon.do("POST", "/auth/login", body{"username": "boss", "password": newPassword}), 429, "auth.too_many_attempts")
	})
}
