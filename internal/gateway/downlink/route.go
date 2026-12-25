package downlink

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
)

const (
	// routeTTL is how long a route is used without looking again. It bounds
	// memory rather than errors: a stale route is noticed when it is used.
	routeTTL  = 5 * time.Minute
	maxRoutes = 10_000
)

// route is where a device is reached: the device whose session serves it, and
// its address there, empty for a device with a connection of its own.
type route struct {
	session uuid.UUID
	sub     string
}

type routeKey struct{ tenant, device uuid.UUID }

type cachedRoute struct {
	route
	until time.Time
}

// routes is a cache. The zero value is empty.
type routes struct {
	mu sync.Mutex
	m  map[routeKey]cachedRoute
}

func (r *routes) get(k routeKey) (route, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.m[k]
	return c.route, ok && time.Now().Before(c.until)
}

func (r *routes) put(k routeKey, to route) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.m == nil || len(r.m) >= maxRoutes {
		r.m = map[routeKey]cachedRoute{} // cheap to fill again
	}
	r.m[k] = cachedRoute{to, time.Now().Add(routeTTL)}
}

// route returns the way to a device and whether it comes from the cache.
func (c *Client) route(ctx context.Context, tenant, device uuid.UUID) (to route, cached bool, err error) {
	if c.store == nil {
		return route{session: device}, false, nil
	}
	if to, ok := c.routes.get(routeKey{tenant, device}); ok {
		return to, true, nil
	}
	to, err = c.lookup(ctx, tenant, device)
	return to, false, err
}

func (c *Client) lookup(ctx context.Context, tenant, device uuid.UUID) (route, error) {
	d, err := c.store.Client(ctx).Device.Query().Where(entdevice.ID(device)).
		Select(entdevice.FieldID, entdevice.FieldParentID, entdevice.FieldAddress).Only(ctx)
	if ent.IsNotFound(err) {
		return route{}, fmt.Errorf("%w: there is no such device", ErrOffline)
	}
	if err != nil {
		return route{}, fmt.Errorf("%w: find the device: %w", ErrFailed, err)
	}
	to := route{session: device}
	if d.ParentID != nil {
		to = route{session: *d.ParentID, sub: d.Address}
	}
	c.routes.put(routeKey{tenant, device}, to)
	return to, nil
}
