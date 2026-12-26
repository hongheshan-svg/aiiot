// Package appapi serves the API of the end-user app, as api/openapi/app-v1.yaml
// defines it: that file is the source of truth.
//
// Each resource lives in its own file and adds itself with register from an
// init function. It must choose Public or User for every operation; both bind
// the context of the call to the tenant of the app key before the handler runs.
package appapi

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/character"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
	"github.com/hongheshan-svg/aiiot/internal/voiceprint"
)

// Deps is what the handlers work with.
type Deps struct {
	Infra *infra.Infra
	IAM   *iam.Service
	// TSDB holds what devices measured.
	TSDB tsdb.Store
	// Now is the clock of device activation and of uploads; nil for time.Now.
	Now func() time.Time
	// Moderator checks the texts that a child will meet. Without one, the
	// operations that take such texts fail.
	Moderator character.Moderator
	// Provided are the optional features of the contract that this server can
	// provide, on top of those that need nothing: voiceprint and voice_clone.
	Provided []string
	// Voiceprints manages those of the family; nil means there are none.
	Voiceprints voiceprint.Service
	// OpenSecret opens the sealed secret of a set-up, and CloneVendors the
	// synthesisers that clone voices; without them no voice is cloned.
	OpenSecret   serviceconf.Opener
	CloneVendors core.CloneOpener
	// CallTimeout bounds a service call of a device; zero for the default.
	CallTimeout time.Duration

	// Upgrades says what the devices of a protocol can do about firmware.
	// Without it none can be upgraded.
	Upgrades firmware.Lookup
	// Firmware and Downlink are set by the server that builds the API.
	Firmware *firmware.Service
	Downlink *downlink.Client

	svc services
	// SpeechProvider names the recogniser that serves a device; nil or empty
	// results: there is none to name.
	SpeechProvider func(ctx context.Context, deviceID uuid.UUID) (id, name string, err error)
}

// Call is one request with a known app.
type Call struct {
	*rest.Request
	// Brand is the app's. Its tenant is the one the context is bound to.
	Brand *ent.Brand
}

// UserCall is one request of a signed-in user.
type UserCall struct {
	Call
	// User is loaded for this request and is active.
	User *ent.EndUser
	// Session is the sign-in of the access token.
	Session uuid.UUID
}

// Routes is where resources add their operations.
type Routes struct {
	server *rest.Server
	iam    *iam.Service
}

var resources []func(*Routes, *Deps)

func register(f func(*Routes, *Deps)) { resources = append(resources, f) }

// New builds the app API on a server.
func New(server *rest.Server, deps *Deps) *rest.Server {
	rt := &Routes{server: server, iam: deps.IAM}
	deps.svc = newServices(deps)
	for _, add := range resources {
		add(rt, deps)
	}
	return server
}

// app resolves X-App-Key and binds the context to the brand's tenant.
func (rt *Routes) app(r *rest.Request) (Call, error) {
	b, err := rt.iam.Brand(r.Context(), r.Header("X-App-Key"))
	if b != nil {
		r.Prefer(b.DefaultLocale)
	}
	if err != nil {
		return Call{}, err
	}
	r.Bind(tenancy.WithTenant(r.Context(), b.TenantID))
	return Call{Request: r, Brand: b}, nil
}

// Public adds an operation that needs the app key but no signed-in user. An
// operation that acts on an account must use User.
func (rt *Routes) Public(method, pattern string, h func(*Call) (rest.Response, error), opts ...rest.Option) {
	rt.server.Handle(method, pattern, func(r *rest.Request) (rest.Response, error) {
		c, err := rt.app(r)
		if err != nil {
			return rest.Response{}, err
		}
		return h(&c)
	}, opts...)
}

// User adds an operation of a signed-in user.
func (rt *Routes) User(method, pattern string, h func(*UserCall) (rest.Response, error), opts ...rest.Option) {
	rt.server.Handle(method, pattern, func(r *rest.Request) (rest.Response, error) {
		c, err := rt.app(r)
		if err != nil {
			return rest.Response{}, err
		}
		u, session, err := rt.user(c.Context(), c.Brand, r.Bearer())
		if err != nil {
			return rest.Response{}, err
		}
		return h(&UserCall{Call: c, User: u, Session: session})
	}, opts...)
}

func (rt *Routes) user(ctx context.Context, b *ent.Brand, token string) (*ent.EndUser, uuid.UUID, error) {
	claims, err := rt.iam.VerifyAppToken(token)
	if err != nil {
		return nil, uuid.Nil, err
	}
	if claims.Tenant != b.TenantID {
		return nil, uuid.Nil, iam.ErrTenantMismatch
	}
	u, err := rt.iam.User(ctx, claims)
	return u, claims.Session, err
}

func (d *Deps) speechProvider(ctx context.Context, deviceID uuid.UUID) (id, name string, err error) {
	if d.SpeechProvider == nil {
		return "", "", nil
	}
	return d.SpeechProvider(ctx, deviceID)
}
