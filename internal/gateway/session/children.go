package session

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
)

const (
	// rosterTTL is how long the list of devices behind a gateway is used.
	rosterTTL = time.Minute
	// rosterRetry is the shortest time between two reads of it, however many
	// unknown addresses a gateway reports, and between two attempts after a
	// failure.
	rosterRetry = 10 * time.Second
	// dropLogInterval is how often a session logs dropped messages.
	dropLogInterval = time.Minute
)

// Why a message for a device behind the gateway is dropped; metric labels.
const (
	dropUnknown  = "unknown"  // no device is registered at the address
	dropDisabled = "disabled" // the device or its product is
	dropInactive = "inactive" // and of a product that is not preregistered
	dropError    = "error"    // the database did not answer
)

// child is a device behind the gateway.
type child struct {
	ref      core.DeviceRef
	disabled bool
	inactive bool
	// registered: inactive, and to be activated when the gateway reports for it.
	registered bool
	retry      time.Time // no attempt to activate before
}

// children is what a session knows of the devices behind its own. The whole list
// is read at once and at most every rosterRetry, so the cost does not depend on
// what the gateway sends. A session whose device sends no Sub never reads it.
type children struct {
	registry   *device.Registry
	store      *store.Store
	gateway    uuid.UUID
	connection string
	now        func() time.Time

	mu     sync.Mutex // held while the list is read
	list   map[string]*child
	loaded time.Time // last success
	tried  time.Time
	failed bool // the last attempt

	presence sync.Mutex // held while a presence is written
	reported map[string]reachability
	touched  bool // a child may be marked online for this connection
}

// reachability is what the gateway last said about the device at an address.
type reachability struct {
	device  uuid.UUID
	online  bool
	written bool
}

func newChildren(s *store.Store, registry *device.Registry, gateway uuid.UUID, connection string) *children {
	return &children{store: s, registry: registry, gateway: gateway, connection: connection, now: time.Now,
		reported: map[string]reachability{}}
}

// find returns the device at address. Without one, it says why. With activate, a
// registered device becomes active.
func (c *children) find(ctx context.Context, address string, activate bool) (_ child, why string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	found, ok := c.list[address]
	if (!ok || now.Sub(c.loaded) >= rosterTTL) && now.Sub(c.tried) >= rosterRetry {
		err = c.load(ctx, now) // on failure an old list is better than none
		found, ok = c.list[address]
	}
	switch {
	case !ok && c.failed:
		return child{}, dropError, err
	case !ok:
		return child{}, dropUnknown, nil
	case found.disabled:
		return child{}, dropDisabled, nil
	case found.inactive && !found.registered:
		return child{}, dropInactive, nil
	case !found.registered || !activate:
		return *found, "", nil
	case now.Before(found.retry):
		return child{}, dropError, nil
	}
	_, err = c.registry.Activate(ctx, found.ref.DeviceID, "")
	switch {
	case err == nil:
		found.inactive, found.registered = false, false
		return *found, "", nil
	case errors.Is(err, device.ErrDisabled):
		found.disabled = true
		return child{}, dropDisabled, nil
	case errors.Is(err, device.ErrNotPreregistered):
		found.registered = false
		return child{}, dropInactive, nil
	case errors.Is(err, device.ErrUnknownDevice):
		delete(c.list, address)
		return child{}, dropUnknown, nil
	}
	found.retry = now.Add(rosterRetry)
	return child{}, dropError, err
}

func (c *children) load(ctx context.Context, now time.Time) error {
	c.tried = now
	devices, err := c.registry.Roster(ctx, c.gateway)
	c.failed = err != nil
	if err != nil {
		return err
	}
	c.loaded, c.list = now, make(map[string]*child, len(devices))
	for _, d := range devices {
		c.list[d.Address] = newChild(d)
	}
	return nil
}

func newChild(d *ent.Device) *child {
	p := d.Edges.Product
	inactive := d.Status == entdevice.StatusInactive
	return &child{
		ref: core.DeviceRef{TenantID: d.TenantID, ProductID: d.ProductID, DeviceID: d.ID, ProductKey: p.Key,
			DeviceKey: d.DeviceKey, ClientID: d.ClientID, Language: d.Language},
		disabled:   d.Status == entdevice.StatusDisabled || p.Status != product.StatusActive,
		inactive:   inactive,
		registered: inactive && p.Provisioning == category.ProvisioningPreregistered,
	}
}

// reach records whether the device at address answers. Only a change is written;
// renew keeps last_seen_at fresh.
func (c *children) reach(ctx context.Context, address string, id uuid.UUID, online bool) error {
	c.presence.Lock()
	defer c.presence.Unlock()
	last, known := c.reported[address]
	if known && last.written && last.device == id && last.online == online {
		return nil
	}
	r := reachability{device: id, online: online}
	u := c.store.Client(ctx).Device.Update().
		Where(entdevice.ID(id), entdevice.ParentID(c.gateway), entdevice.Address(address))
	if online {
		c.touched = true
		u.Where(c.current()).SetOnline(true).SetConnectionID(c.connection).SetLastSeenAt(time.Now())
	} else {
		// A newer connection of the gateway may know better.
		u.Where(entdevice.Or(entdevice.ConnectionID(c.connection), entdevice.ConnectionIDIsNil())).
			SetOnline(false).ClearConnectionID()
	}
	n, err := u.Save(ctx)
	r.written = err == nil && (n > 0 || !online)
	c.reported[address] = r
	return err
}

// current holds for the devices behind a gateway whose current connection is
// this one: a replaced session no longer speaks for them.
func (c *children) current() predicate.Device {
	return entdevice.HasParentWith(entdevice.ConnectionID(c.connection))
}

// renew refreshes last_seen_at of the devices that answer, so that they do not
// look forgotten while the gateway only reports changes. It writes again what has
// got lost, for example to a sweep.
func (c *children) renew(ctx context.Context) error {
	c.presence.Lock()
	defer c.presence.Unlock()
	online, written := 0, true
	for _, r := range c.reported {
		written = written && r.written
		if r.online {
			online++
		}
	}
	if online == 0 && written {
		return nil
	}
	n, err := c.store.Client(ctx).Device.Update().
		Where(entdevice.ParentID(c.gateway), entdevice.ConnectionID(c.connection)).
		SetLastSeenAt(time.Now()).Save(ctx)
	if err != nil || (n == online && written) {
		return err
	}
	// Somebody has changed the devices or their presence. What was said about an
	// address holds only while the same device is there.
	list, err := c.registry.Roster(ctx, c.gateway)
	if err != nil {
		return err
	}
	there := make(map[string]uuid.UUID, len(list))
	for _, d := range list {
		there[d.Address] = d.ID
	}
	var ids []uuid.UUID
	for address, r := range c.reported {
		if there[address] != r.device {
			delete(c.reported, address)
		} else if r.online {
			ids = append(ids, r.device)
		}
	}
	err = c.store.Client(ctx).Device.Update().
		Where(entdevice.ParentID(c.gateway), entdevice.ConnectionID(c.connection), entdevice.IDNotIn(ids...)).
		SetOnline(false).ClearConnectionID().Exec(ctx)
	if err != nil {
		return err
	}
	n, err = c.store.Client(ctx).Device.Update().
		Where(entdevice.ParentID(c.gateway), entdevice.IDIn(ids...), c.current()).
		SetOnline(true).SetConnectionID(c.connection).SetLastSeenAt(time.Now()).Save(ctx)
	if err != nil {
		return err
	}
	for address, r := range c.reported {
		r.written = !r.online || n == len(ids)
		c.reported[address] = r
	}
	return nil
}

// release marks the devices offline that this connection has marked online.
func (c *children) release(ctx context.Context) error {
	c.presence.Lock()
	defer c.presence.Unlock()
	if !c.touched {
		return nil
	}
	return c.store.Client(ctx).Device.Update().
		Where(entdevice.ParentID(c.gateway), entdevice.ConnectionID(c.connection)).
		SetOnline(false).ClearConnectionID().Exec(ctx)
}

// Sub implements capability.Session.
func (s *session) Sub(address string) (core.DeviceRef, bool) {
	if address == "" {
		return core.DeviceRef{}, false
	}
	ctx, cancel := context.WithTimeout(s.ctx, storeTimeout)
	defer cancel()
	c, why, err := s.children.find(ctx, address, false)
	if err != nil {
		s.log.Warn("could not look up a device behind the gateway", "error", err)
	}
	return c.ref, why == ""
}

// admit decides whether the handlers may see a message about a device behind the
// connected one, and records what it says about that device.
func (s *session) admit(m core.Message, sub string) bool {
	ctx, cancel := context.WithTimeout(s.ctx, storeTimeout)
	defer cancel()
	p, presence := m.(core.Presence)
	c, why, err := s.children.find(ctx, sub, !presence || p.Online)
	if why != "" {
		s.dropped(sub, why, err)
		return false
	}
	if presence {
		if err := s.children.reach(ctx, sub, c.ref.DeviceID, p.Online); err != nil && s.ctx.Err() == nil {
			s.log.Warn("could not record the presence of a device behind the gateway", "device", c.ref, "error", err)
		}
	}
	return true
}

// dropped counts a message and logs it now and then. Only the goroutine that
// calls the handlers uses it.
func (s *session) dropped(sub, why string, err error) {
	s.r.metrics.subDropped.WithLabelValues(s.adapter.Name(), why).Inc()
	if s.ctx.Err() != nil || time.Since(s.dropLogged) < dropLogInterval {
		return
	}
	s.dropLogged = time.Now()
	attrs := []any{slog.String("address", sub[:min(len(sub), 64)]), slog.String("reason", why)}
	if err != nil {
		attrs = append(attrs, slog.Any("error", err))
	}
	s.log.Warn("dropped a message about a device behind the gateway; more may follow unlogged", attrs...)
}
