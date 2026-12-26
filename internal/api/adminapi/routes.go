// Package adminapi serves the API of the web console, as
// api/openapi/admin-v1.yaml defines it.
//
// Each resource lives in its own file and adds itself with register from an
// init function. Every operation is added with one of the methods of Routes,
// which say who may call it and what its context is bound to; all but Public
// and Self require a permission.
package adminapi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
)

// TenantHeader is how a platform administrator, who has no tenant, names the
// one to act in. Anybody else who sends it is refused.
const TenantHeader = "X-Tenant-Id"

// Deps is what the handlers work with.
type Deps struct {
	Infra *infra.Infra
	IAM   *iam.Service
	// TSDB holds what devices have measured.
	TSDB tsdb.Store
	// Downlink queues commands for devices.
	Downlink *downlink.Client
	// DevicePlugins checks what is entered about devices, as for the operator
	// commands. Without it nothing can be registered or put behind a gateway.
	DevicePlugins device.Plugins
	// Moderator checks the texts of characters, which a child will meet.
	// Without one, the operations that take such texts fail.
	Moderator func(ctx context.Context, text, language string) (blocked bool, err error)
	// SealSecret seals the secret of a vendor credential for its row. The
	// capability that reads it provides it; without one no secret can be set.
	SealSecret func(tenantID, credentialID uuid.UUID, secret string) ([]byte, error)
	// CheckCredential checks a vendor credential as the operator command does,
	// without calling the vendor. A refusal is an *iam.Invalid of "provider",
	// "config" or "secret". Without it no credential can be created or changed
	// in a way that matters.
	CheckCredential func(context.Context, CredentialCheck) error
	// OpenSecret opens the sealed secret of a set-up, to test it as stored.
	OpenSecret serviceconf.Opener
	// CloneVendors opens the synthesisers that clone voices, to say which
	// set-ups take speaker slots.
	CloneVendors core.CloneOpener
	// Probe tests a set-up with one small real call; Try tries a conversation
	// for the tenant of the context. Without them neither is possible.
	Probe Probe
	Try   Try
	// PublicAddressesOnly: the server refuses to connect to addresses that are
	// not public when it calls a vendor, so a tenant may say where to call.
	// False leaves that to platform administrators.
	PublicAddressesOnly bool
	// Now is the clock of the API, nil for time.Now.
	Now func() time.Time
	// Upgrades says what the devices of a protocol can do about firmware.
	// Without it nothing can be uploaded or upgraded.
	Upgrades firmware.Lookup
	// MaxWatch is how long a message stream of a device may last, 0 for the
	// default. Tests shorten it.
	MaxWatch time.Duration
	// Firmware is set by the server that builds the API.
	Firmware *firmware.Service
}

// Probe tests a set-up of a service. Its answer carries no secret.
type Probe func(ctx context.Context, kind service.Kind, provider string, cfg service.Config, in serviceconf.ProbeInput) serviceconf.ProbeResult

// Try tries one sentence.
type Try func(ctx context.Context, in serviceconf.TryInput) (serviceconf.TryResult, error)

// CredentialCheck is a vendor credential as it is about to be stored.
type CredentialCheck struct {
	TenantID, ID   uuid.UUID
	Kind, Provider string
	Config         map[string]any
	// Secret is the one in the request. nil means that the stored one, Sealed,
	// stays; whoever checks opens it.
	Secret *string
	Sealed []byte
}

// Call is one request of a signed-in console account.
type Call struct {
	*rest.Request
	// Account is loaded for this request and is active.
	Account *ent.AdminUser
	// Session is the sign-in the access token belongs to.
	Session uuid.UUID
	// Tenant is the one the context is bound to: the account's own, or the one
	// a platform administrator named. uuid.Nil means the context bypasses for
	// the platform.
	Tenant uuid.UUID
}

// Actor is the account as the audit log records it.
func (c *Call) Actor() iam.Actor {
	return iam.Actor{ID: c.Account.ID, Role: c.Account.Role, IP: c.Client().IP()}
}

// Handler serves one operation.
type Handler func(*Call) (rest.Response, error)

// scope says what the context of an operation is bound to.
type scope int

const (
	// optionalTenant: the tenant of the account, or of the header, or none.
	optionalTenant scope = iota
	// platformOnly: the platform; the header is not looked at.
	platformOnly
	// tenantRequired: a tenant; platform administrators must name one.
	tenantRequired
)

// Routes is where resources add their operations.
type Routes struct {
	server *rest.Server
	iam    *iam.Service
}

var resources []func(*Routes, *Deps)

func register(f func(*Routes, *Deps)) { resources = append(resources, f) }

// NewRoutes returns a router without operations.
func NewRoutes(server *rest.Server, accounts *iam.Service) *Routes {
	return &Routes{server: server, iam: accounts}
}

// New builds the admin API on a server.
func New(server *rest.Server, deps *Deps) *rest.Server {
	rt := NewRoutes(server, deps.IAM)
	for _, add := range resources {
		add(rt, deps)
	}
	return server
}

// Public adds an operation anybody may call, such as sign-in. The context has
// no tenant.
func (rt *Routes) Public(method, pattern string, h func(*rest.Request) (rest.Response, error), opts ...rest.Option) {
	rt.server.Handle(method, pattern, h, opts...)
}

// Self adds an operation on the caller's own account: any signed-in account may
// call it.
func (rt *Routes) Self(method, pattern string, h Handler, opts ...rest.Option) {
	rt.add(method, pattern, "", optionalTenant, h, opts)
}

// Tenant adds an operation on the data of one tenant. This is the kind for
// resources such as devices and products.
func (rt *Routes) Tenant(method, pattern string, need iam.Permission, h Handler, opts ...rest.Option) {
	rt.add(method, pattern, known(need), tenantRequired, h, opts)
}

// TenantOrPlatform adds an operation that a platform administrator may also
// call without naming a tenant, to reach what belongs to the platform.
func (rt *Routes) TenantOrPlatform(method, pattern string, need iam.Permission, h Handler, opts ...rest.Option) {
	rt.add(method, pattern, known(need), optionalTenant, h, opts)
}

// Platform adds an operation across tenants. Only platform administrators hold
// the permissions for one.
func (rt *Routes) Platform(method, pattern string, need iam.Permission, h Handler, opts ...rest.Option) {
	if iam.Allows(iam.TenantAdmin, known(need)) {
		panic(fmt.Sprintf("adminapi: %s %s: %q is not a platform permission", method, pattern, need))
	}
	rt.add(method, pattern, need, platformOnly, h, opts)
}

// known refuses a permission that no role has, including the empty one, when
// the operation is added rather than when it is called.
func known(p iam.Permission) iam.Permission {
	if !iam.Known(p) {
		panic(fmt.Sprintf("adminapi: unknown permission %q", p))
	}
	return p
}

func (rt *Routes) add(method, pattern string, need iam.Permission, sc scope, h Handler, opts []rest.Option) {
	rt.server.Handle(method, pattern, func(r *rest.Request) (rest.Response, error) {
		a, claims, err := rt.iam.Admin(r.Context(), r.Bearer())
		if err != nil {
			return rest.Response{}, err
		}
		r.Prefer(a.Locale)
		named := r.Header(TenantHeader)
		if named != "" && a.Role != iam.PlatformAdmin {
			return rest.Response{}, rest.E(http.StatusForbidden, "admin.tenant_header_not_allowed")
		}
		if need != "" && !iam.AccountAllows(a, need) {
			return rest.Response{}, rest.E(http.StatusForbidden, "admin.permission_denied")
		}
		c := &Call{Request: r, Account: a, Session: claims.Session}
		switch {
		case sc == platformOnly:
		case a.TenantID != nil:
			c.Tenant = *a.TenantID
		case named != "":
			if c.Tenant, err = uuid.Parse(named); err != nil || c.Tenant == uuid.Nil {
				return rest.Response{}, rest.Malformed()
			}
		case sc == tenantRequired:
			return rest.Response{}, rest.E(http.StatusBadRequest, "admin.tenant_required")
		}
		if err := rt.bind(c); err != nil {
			return rest.Response{}, err
		}
		return h(c)
	}, opts...)
}

// bind puts the call into its tenant, or under the platform bypass.
func (rt *Routes) bind(c *Call) error {
	if c.Tenant == uuid.Nil {
		c.Bind(tenancy.Bypass(c.Context(), tenancy.PlatformAdmin))
		return nil
	}
	var ctx context.Context = tenancy.WithTenant(c.Context(), c.Tenant)
	t, _, err := rt.iam.Tenant(ctx, c.Tenant)
	if err != nil {
		return err
	}
	c.Prefer(c.Account.Locale, t.DefaultLocale)
	c.Bind(ctx)
	return nil
}
