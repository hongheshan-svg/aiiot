package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/adminapi"
	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// The kind of operation resources will add: bound to one tenant, which a
// platform administrator has to name, and guarded by a permission.
func TestTenantOperation(t *testing.T) {
	parallel(t)
	e := apitest.New(t, storetest.New(t), apitest.Options{})
	acme := newTenant(t, e, "acme")
	account(t, e, uuid.Nil, "root", iam.PlatformAdmin)
	account(t, e, acme.id, "eye", iam.Viewer)
	root, _ := signIn(t, e, "root")
	eye, _ := signIn(t, e, "eye")

	sealer, err := crypto.NewSealer(make([]byte, 32))
	require.NoError(t, err)
	server, err := rest.NewServer(rest.Options{Secret: make([]byte, 32), KV: e.KV, Sealer: sealer})
	require.NoError(t, err)
	// The tokens of the environment are not valid for a service with another
	// secret, so the routes use the environment's own.
	routes := adminapi.NewRoutes(server, e.Accounts)
	var bound uuid.UUID
	handler := func(c *adminapi.Call) (rest.Response, error) {
		bound, _ = tenancy.Tenant(c.Context())
		require.Equal(t, bound, c.Tenant)
		return rest.NoContent()
	}
	routes.Tenant(http.MethodGet, "/things", iam.DeviceRead, handler)
	routes.Tenant(http.MethodPost, "/things", iam.DeviceManage, handler)

	call := func(method string, who admin, tenant string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/things", nil)
		r.Header.Set("Authorization", "Bearer "+who.token)
		if tenant != "" {
			r.Header.Set(adminapi.TenantHeader, tenant)
		}
		w := httptest.NewRecorder()
		server.ServeHTTP(w, r)
		return w
	}
	require.Equal(t, 204, call("GET", eye, "").Code)
	require.Equal(t, acme.id, bound)
	require.Contains(t, call("POST", eye, "").Body.String(), "admin.permission_denied")
	w := call("GET", root, "")
	require.Equal(t, 400, w.Code)
	require.Contains(t, w.Body.String(), "admin.tenant_required")
	bound = uuid.Nil
	require.Equal(t, 204, call("POST", root, acme.id.String()).Code)
	require.Equal(t, acme.id, bound)
}
