// Package tenancy carries the tenant a piece of work belongs to through the
// context. The store reads it below business code, on every statement:
//
//   - WithTenant binds the context to one tenant. Reads and writes then only
//     reach that tenant's rows.
//   - Bypass lifts the restriction for one of the Reasons listed here. To audit
//     cross-tenant work, search for "tenancy.Bypass(".
//   - A context with neither makes every statement on tenant data fail with
//     ErrNoScope.
//
// Bind the tenant once, where the request, message or device session enters the
// process, and pass the context down.
package tenancy

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// Errors that callers may test with errors.Is.
var (
	// ErrNoScope reports a context with neither a tenant nor a bypass.
	ErrNoScope = errors.New("tenancy: context has neither a tenant nor a bypass")
	// ErrInvalidScope reports a wrong use of WithTenant or Bypass. It surfaces
	// at the first statement, so that both can be chained without an error.
	ErrInvalidScope = errors.New("tenancy: invalid scope")
	// ErrCrossTenant reports a write for another tenant than the bound one, or
	// one that a tenant may not do at all.
	ErrCrossTenant = errors.New("tenancy: operation not allowed for the bound tenant")
)

// Reason says why work crosses tenants. Only the values in this package are
// valid, so a new kind of bypass needs a change here.
type Reason struct{ name string }

func (r Reason) String() string { return r.name }

// The accepted reasons.
var (
	// DeviceBootstrap resolves a product by its globally unique key when a
	// device first calls in.
	DeviceBootstrap = Reason{"device-bootstrap"}
	// BrandLookup resolves a brand by app_key or custom_domain before login.
	BrandLookup = Reason{"brand-lookup"}
	// AdminAuth resolves an admin account or its refresh token before the
	// tenant is known.
	AdminAuth = Reason{"admin-auth"}
	// PlatformAdmin serves an authenticated platform administrator.
	PlatformAdmin = Reason{"platform-admin"}
	// Background is for data migrations, scheduled jobs and command line
	// provisioning. Jobs that work tenant by tenant should narrow the context
	// with WithTenant inside their loop.
	Background = Reason{"background"}
	// ServiceDefaults reads the platform's service set-ups, which have no
	// tenant, for a tenant that may use them. Every query under it names the
	// rows without a tenant.
	ServiceDefaults = Reason{"service-defaults"}
	// VoiceSlots reads and writes the speaker slots of speech vendors. Those of
	// the platform's account have no tenant and are claimed by any tenant that
	// may use it. Every query under it names the set-up or the voice.
	VoiceSlots = Reason{"voice-slots"}
)

type ctxKey struct{}

// Scope is what a context allows. Exactly one of its fields is set.
type Scope struct {
	tenant uuid.UUID
	bypass Reason
	err    error
}

// WithTenant binds ctx to a tenant. It narrows a bypass, but a context already
// bound to another tenant, or a zero id, gives a context on which every
// statement fails with ErrInvalidScope.
func WithTenant(ctx context.Context, id uuid.UUID) context.Context {
	cur, _ := ctx.Value(ctxKey{}).(Scope)
	switch {
	case cur.err != nil:
		return ctx
	case id == uuid.Nil:
		return with(ctx, Scope{err: fmt.Errorf("%w: zero tenant id", ErrInvalidScope)})
	case cur.tenant != uuid.Nil && cur.tenant != id:
		return with(ctx, Scope{err: fmt.Errorf("%w: context is bound to tenant %s, refusing to switch to %s", ErrInvalidScope, cur.tenant, id)})
	}
	return with(ctx, Scope{tenant: id})
}

// Bypass lets ctx reach the rows of all tenants. Use it for the narrowest
// possible call, and go back to WithTenant as soon as the tenant is known.
func Bypass(ctx context.Context, why Reason) context.Context {
	if cur, _ := ctx.Value(ctxKey{}).(Scope); cur.err != nil {
		return ctx
	}
	if why == (Reason{}) {
		return with(ctx, Scope{err: fmt.Errorf("%w: bypass without a reason", ErrInvalidScope)})
	}
	return with(ctx, Scope{bypass: why})
}

func with(ctx context.Context, s Scope) context.Context {
	return context.WithValue(ctx, ctxKey{}, s)
}

// Tenant returns the tenant ctx is bound to. It is false under a bypass and for
// an unbound or invalid context.
func Tenant(ctx context.Context) (uuid.UUID, bool) {
	s, _ := ctx.Value(ctxKey{}).(Scope)
	return s.tenant, s.tenant != uuid.Nil
}

// FromContext returns the scope of ctx, or ErrNoScope or ErrInvalidScope. The
// store calls it for every statement; business code rarely needs it.
func FromContext(ctx context.Context) (Scope, error) {
	s, ok := ctx.Value(ctxKey{}).(Scope)
	if !ok {
		return Scope{}, ErrNoScope
	}
	return s, s.err
}

// Tenant returns the bound tenant; it is false under a bypass.
func (s Scope) Tenant() (uuid.UUID, bool) { return s.tenant, s.tenant != uuid.Nil }

// Bypass returns the reason of a bypass; it is false when a tenant is bound.
func (s Scope) Bypass() (Reason, bool) { return s.bypass, s.bypass != Reason{} }
