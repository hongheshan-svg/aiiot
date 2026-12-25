package api_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

const (
	appBase   = "/api/app/v1"
	adminBase = "/api/admin/v1"

	// Test passwords, which must reach no log.
	userPassword    = "correct-horse-battery"
	consolePassword = "a-long-console-password"
)

type tenantFixture struct {
	id     uuid.UUID
	appKey string
	ctx    context.Context
}

// newTenant creates a tenant with a brand that allows both ways to sign in.
func newTenant(t *testing.T, e *apitest.Env, slug string) tenantFixture {
	t.Helper()
	id, _, err := iam.CreateTenant(t.Context(), e.Store, iam.TenantSpec{Name: "Tenant " + slug, Slug: slug, AppKey: slug + "-app"})
	require.NoError(t, err)
	return tenantFixture{id: id, appKey: slug + "-app", ctx: tenancy.WithTenant(t.Context(), id)}
}

func (f tenantFixture) brand(t *testing.T, e *apitest.Env) *ent.BrandUpdate {
	t.Helper()
	return e.Store.Client(f.ctx).Brand.Update()
}

// app is a caller of the app API.
type app struct {
	e     *apitest.Env
	key   string
	token string
	lang  string
	from  string
}

func (a app) do(method, path string, body any, header ...string) apitest.Response {
	a.e.Secret(a.token)
	h := map[string]string{"X-App-Key": a.key}
	if a.token != "" {
		h["Authorization"] = "Bearer " + a.token
	}
	if a.lang != "" {
		h["Accept-Language"] = a.lang
	}
	for i := 0; i+1 < len(header); i += 2 {
		h[header[i]] = header[i+1]
	}
	return a.e.Do(apitest.Request{Method: method, Path: appBase + path, Body: body, Header: h, From: a.from})
}

func (a app) as(r apitest.Response) app {
	a.token = r.String("access_token")
	return a
}

// admin is a caller of the admin API.
type admin struct {
	e      *apitest.Env
	token  string
	tenant string // X-Tenant-Id
	from   string
}

func (a admin) do(method, path string, body any, header ...string) apitest.Response {
	h := map[string]string{}
	if a.token != "" {
		h["Authorization"] = "Bearer " + a.token
	}
	if a.tenant != "" {
		h["X-Tenant-Id"] = a.tenant
	}
	for i := 0; i+1 < len(header); i += 2 {
		h[header[i]] = header[i+1]
	}
	return a.e.Do(apitest.Request{Method: method, Path: adminBase + path, Body: body, Header: h, From: a.from})
}

type body = map[string]any

func expect(t *testing.T, r apitest.Response, status int, code string) apitest.Response {
	t.Helper()
	require.Equal(t, status, r.Status, "%s", r.Raw)
	require.Equal(t, code, r.Code(), "%s", r.Raw)
	return r
}

func register(t *testing.T, a app, email string) apitest.Response {
	t.Helper()
	return expect(t, a.do("POST", "/auth/email/register", body{"email": email, "password": userPassword, "nickname": "Parent"}), 201, "")
}

// account creates a console account as the command line does. A uuid.Nil tenant
// makes a platform administrator.
func account(t *testing.T, e *apitest.Env, tenant uuid.UUID, name string, role iam.Role) *ent.AdminUser {
	t.Helper()
	e.Secret(consolePassword)
	ctx := tenancy.Bypass(t.Context(), tenancy.Background)
	if tenant != uuid.Nil {
		ctx = tenancy.WithTenant(t.Context(), tenant)
	}
	a, err := e.IAM.CreateAccount(ctx, iam.System, iam.NewAccount{Username: name, Password: consolePassword, Role: role})
	require.NoError(t, err)
	return a
}

func signIn(t *testing.T, e *apitest.Env, name string) (admin, apitest.Response) {
	t.Helper()
	a := admin{e: e}
	r := expect(t, a.do("POST", "/auth/login", body{"username": name, "password": consolePassword}), 200, "")
	a.token = r.String("access_token")
	return a, r
}
