// Package session runs device connections: it admits them, joins a transport
// connection, a protocol session and the capabilities of the product, keeps the
// device's presence, serves requests from other nodes, and tears everything
// down again.
//
// The connected device may be a gateway with others behind it. Those have no
// session; its session speaks for them. It resolves the Sub of what the gateway
// sends, records which of them answer, takes the requests for them, and marks
// them offline when it ends.
//
// What a device gets is decided by its own product: a message or call with a Sub
// goes to the capabilities that the product of the device at that address lists,
// attaching them to the gateway's session when first needed.
//
// Commands that waited for the device or one behind it are delivered once the
// session is ready, in a goroutine of their own, so that nothing the device sends
// waits for them. See package downlink for what is promised about them.
package session

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/tenant"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

// Limits are the operating limits of a node. All must be positive.
type Limits struct {
	// MaxConnections counts connections from the start of their handshake.
	MaxConnections int
	// HandshakeTimeout bounds Admit, and then once more everything up to the
	// point where the session is ready.
	HandshakeTimeout time.Duration
	// IdleTimeout ends a session without frames in either direction.
	IdleTimeout time.Duration
	// PresenceInterval is how often last_seen_at is refreshed.
	PresenceInterval time.Duration
	MaxFrameBytes    int
	ControlQueue     int
	MediaQueue       int
	WriteTimeout     time.Duration
}

// Deps is what a Runtime works with.
type Deps struct {
	Store   *store.Store
	Bus     bus.Bus
	Metrics prometheus.Registerer
	Log     *slog.Logger
	Limits  Limits
	// Capabilities that products can name. A product may list others; those are
	// skipped with a warning.
	Capabilities []capability.Capability
	// Firmware upgrades connected devices of adapters that are a
	// protocol.Upgrader. Nil turns that off.
	Firmware *firmware.Service
	// Tap captures the messages of watched devices. Nil turns that off.
	Tap *tap.Hub
}

// Runtime runs the sessions of one node.
type Runtime struct {
	store    *store.Store
	devices  *device.Registry
	bus      bus.Bus
	log      *slog.Logger
	limits   Limits
	caps     map[string]capability.Capability
	upgrades *firmware.Service
	tap      *tap.Hub
	metrics  *metrics
	recheck  bus.Subscription
	// What devices can make happen at will is logged once a minute each.
	refusals, sessionsLogged transport.Throttle

	mu       sync.Mutex
	draining bool
	places   int // admitted connections
	sessions map[*session]struct{}
	empty    chan struct{} // closed when draining and the last place is free
	batching bool          // renewBatches is running
}

// New returns a Runtime.
func New(d Deps) (*Runtime, error) {
	m, err := newMetrics(d.Metrics)
	if err != nil {
		return nil, fmt.Errorf("session: metrics: %w", err)
	}
	r := &Runtime{
		store: d.Store,
		// What the runtime asks of the registry needs no key-value store.
		devices:  device.New(d.Store, nil, device.Options{}),
		upgrades: d.Firmware,
		tap:      d.Tap,
		bus:      d.Bus, log: d.Log, limits: d.Limits,
		refusals:       transport.Throttle{Every: time.Minute},
		sessionsLogged: transport.Throttle{Every: time.Minute},
		caps:           map[string]capability.Capability{}, metrics: m,
		sessions: map[*session]struct{}{}, empty: make(chan struct{}),
	}
	for _, c := range d.Capabilities {
		r.caps[c.Name()] = c
	}
	if r.recheck, err = d.Bus.Subscribe(downlink.RecheckSubject, r.rechecks); err != nil {
		return nil, fmt.Errorf("session: subscribe: %w", err)
	}
	return r, nil
}

// Acceptor returns the entry point for the connections of one adapter.
func (r *Runtime) Acceptor(a protocol.Adapter) transport.Acceptor { return acceptor{r, a} }

// Drain refuses new connections, closes all sessions and waits for their
// teardown until ctx ends.
func (r *Runtime) Drain(ctx context.Context) error {
	r.mu.Lock()
	if !r.draining {
		r.draining = true
		if r.places == 0 {
			close(r.empty)
		}
	}
	open := make([]*session, 0, len(r.sessions))
	for s := range r.sessions {
		open = append(open, s)
	}
	r.mu.Unlock()
	if err := r.recheck.Unsubscribe(); err != nil {
		r.log.Debug("could not unsubscribe", "error", err)
	}
	for _, s := range open {
		s.Close(core.ReasonShutdown)
	}
	select {
	case <-r.empty:
		return nil
	case <-ctx.Done():
		r.mu.Lock()
		defer r.mu.Unlock()
		return fmt.Errorf("session: %d connections still open: %w", r.places, ctx.Err())
	}
}

func (r *Runtime) reserve() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.draining {
		return fmt.Errorf("%w: shutting down", transport.ErrUnavailable)
	}
	if r.places >= r.limits.MaxConnections {
		return fmt.Errorf("%w: connection limit reached", transport.ErrUnavailable)
	}
	r.places++
	return nil
}

func (r *Runtime) release() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.places--
	if r.draining && r.places == 0 {
		close(r.empty)
	}
}

// add registers a session for Drain. It is false when draining has begun.
func (r *Runtime) add(s *session) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.draining {
		r.sessions[s] = struct{}{}
	}
	return !r.draining
}

func (r *Runtime) remove(s *session) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.sessions, s)
}

type acceptor struct {
	r       *Runtime
	adapter protocol.Adapter
}

// Admit implements transport.Acceptor.
func (a acceptor) Admit(ctx context.Context, h transport.Handshake) (_ transport.Ticket, err error) {
	var refused string // the device, once it is known
	defer func() {
		if err != nil {
			why := rejection(err)
			a.r.metrics.rejected.WithLabelValues(a.adapter.Name(), string(h.Kind), why).Inc()
			level := slog.LevelInfo
			if why == "error" {
				level = slog.LevelError
			} else if !a.r.refusals.Allow(why + " " + cmp.Or(refused, source(h.RemoteAddr))) {
				level = slog.LevelDebug
			}
			a.r.log.Log(ctx, level, "connection refused", "adapter", a.adapter.Name(), "handshake", h, "error", err)
		}
	}()
	if err := a.r.reserve(); err != nil {
		return nil, err
	}
	t := &ticket{r: a.r, adapter: a.adapter, handshake: h}
	admitted := false
	defer func() {
		if !admitted { // also after a panic
			t.Cancel()
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, a.r.limits.HandshakeTimeout)
	defer cancel()
	ref, err := a.adapter.Authenticate(ctx, h)
	if err != nil {
		return nil, err
	}
	refused = ref.DeviceKey
	if t.peer, err = a.r.load(ctx, a.adapter.Name(), ref); err != nil {
		a.r.refused(ref, h.Kind, err)
		return nil, err
	}
	admitted = true
	return t, nil
}

// load reads the device and its product and checks that it may connect.
func (r *Runtime) load(ctx context.Context, adapter string, ref core.DeviceRef) (protocol.Peer, error) {
	if ref.TenantID == uuid.Nil || ref.DeviceID == uuid.Nil {
		return protocol.Peer{}, errors.New("session: adapter returned no tenant or device id")
	}
	ctx = tenancy.WithTenant(ctx, ref.TenantID)
	c := r.store.Client(ctx)
	d, err := c.Device.Query().Where(entdevice.ID(ref.DeviceID)).WithProduct().Only(ctx)
	if ent.IsNotFound(err) {
		return protocol.Peer{}, fmt.Errorf("%w: no such device", transport.ErrUnauthenticated)
	}
	if err != nil {
		return protocol.Peer{}, fmt.Errorf("session: load device: %w", err)
	}
	active, err := c.Tenant.Query().Where(tenant.StatusEQ(tenant.StatusActive)).Exist(ctx)
	if err != nil {
		return protocol.Peer{}, fmt.Errorf("session: load tenant: %w", err)
	}
	p := d.Edges.Product
	switch {
	case ref.ProductID != uuid.Nil && ref.ProductID != p.ID:
		return protocol.Peer{}, fmt.Errorf("%w: device belongs to another product", transport.ErrUnauthenticated)
	// Before the status checks: a revoked credential learns nothing more.
	case !ref.Epoch.Presented:
		return protocol.Peer{}, fmt.Errorf("%w: no credential epoch", transport.ErrUnauthenticated)
	case ref.Epoch.Number != d.CredentialEpoch:
		return protocol.Peer{}, fmt.Errorf("%w: credential was revoked", transport.ErrUnauthenticated)
	case d.ParentID != nil:
		return protocol.Peer{}, fmt.Errorf("%w: device sits behind a gateway", transport.ErrForbidden)
	case !active:
		return protocol.Peer{}, fmt.Errorf("%w: tenant is not active", transport.ErrForbidden)
	case p.Status != product.StatusActive:
		return protocol.Peer{}, fmt.Errorf("%w: product is %s", transport.ErrForbidden, p.Status)
	case p.Protocol != adapter:
		return protocol.Peer{}, fmt.Errorf("%w: product uses protocol %s", transport.ErrForbidden, p.Protocol)
	case d.Status != entdevice.StatusActive:
		return protocol.Peer{}, fmt.Errorf("%w: device is %s", transport.ErrForbidden, d.Status)
	}
	model, err := core.ParseThingModel(p.ThingModel)
	if err != nil {
		return protocol.Peer{}, fmt.Errorf("session: product %s: %w", p.ID, err)
	}
	ref.ProductID, ref.ProductKey, ref.DeviceKey = p.ID, p.Key, d.DeviceKey
	return protocol.Peer{Device: ref, Product: coreProduct(p, model), ProtocolConfig: d.ProtocolConfig}, nil
}

// coreProduct is a product as sessions and capabilities see it.
func coreProduct(p *ent.Product, model core.ThingModel) *core.Product {
	return &core.Product{
		ID: p.ID, TenantID: p.TenantID, Key: p.Key, Name: p.Name, Category: string(p.Category),
		Protocol: p.Protocol, Capabilities: p.Capabilities, Model: model, ProtocolConfig: p.ProtocolConfig,
		AllowPlaintextControl: p.AllowPlaintextControl,
	}
}

type ticket struct {
	r         *Runtime
	adapter   protocol.Adapter
	handshake transport.Handshake
	peer      protocol.Peer
	used      atomic.Bool
}

// Cancel implements transport.Ticket.
func (t *ticket) Cancel() {
	if t.used.CompareAndSwap(false, true) {
		t.r.release()
	}
}

// Serve implements transport.Ticket.
func (t *ticket) Serve(l transport.Link) {
	if !t.used.CompareAndSwap(false, true) {
		l.Close(core.ReasonInternal)
		return
	}
	defer t.r.release()
	newSession(t, l).run()
}

// source is the address of a remote without its port, of an IPv6 one its /64,
// which one holder has at will; without an address, all of it.
func source(remote string) string {
	if a, err := netip.ParseAddrPort(remote); err == nil {
		addr := a.Addr().Unmap()
		if addr.Is6() {
			p, _ := addr.Prefix(64)
			return p.String()
		}
		return addr.String()
	}
	return remote
}
