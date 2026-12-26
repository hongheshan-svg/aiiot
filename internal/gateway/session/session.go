package session

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

const (
	// storeTimeout bounds each presence update.
	storeTimeout = 5 * time.Second
	// inboxSize is how many requests from the bus may wait for a session.
	inboxSize = 32
	// maxCalls is how many calls from the bus and waiting commands, together, a
	// device handles at once.
	maxCalls = 8
)

// session is one device connection. Four goroutines work on it: run, which owns
// the lifecycle and serves the bus; read, which receives from the device; pump,
// the only one that calls Handle, with what read has received and what arrives
// beside the connection; and the writer inside transport.Conn. Calls from the bus
// and the delivery of waiting commands run in goroutines of their own. Everything
// that ends a session does so by closing conn, which ends ctx, which makes run
// tear down.
//
// read waits until pump is done with a message before it receives the next one,
// so a device that sends faster than the handlers take meets back pressure, and
// the end of the connection is seen only after everything before it was handled.
type session struct {
	r        *Runtime
	adapter  protocol.Adapter
	peer     protocol.Peer
	conn     *transport.Conn
	log      *slog.Logger
	ctx      context.Context // bound to the tenant
	cancel   context.CancelCauseFunc
	presence presence
	started  time.Time

	inbox chan *bus.Msg
	calls chan struct{} // semaphore

	up      chan core.Message // from read to pump, closed when the device is gone
	handled chan struct{}     // from pump to read: ready for the next one
	beside  chan arrival      // for pump, from elsewhere than the device
	pumped  chan struct{}     // closed when pump has ended

	children   *children
	dropLogged time.Time // used by pump

	queued chan struct{} // capacity 1: commands may be waiting
	nudge  chan struct{} // capacity 1: from Runtime.DeliverWaiting
	// checkUpgrade, capacity 1: the batched renewal found an upgrade to look at.
	checkUpgrade chan struct{}
	flushing     atomic.Bool
	flushes      sync.WaitGroup

	mu      sync.Mutex
	proto   protocol.Session // nil until open
	pending map[string]chan core.ServiceReply

	language string // set before capabilities are attached

	refusalLogged atomic.Bool // control over the unencrypted link has been refused
	conversing    atomic.Bool // media has been opened on this connection

	ready chan struct{} // closed once own is complete
	// own are the handlers of the capabilities of the connected device's
	// product, in its order. handlers are those and the ones attached later for
	// devices behind the gateway, in the order of attaching.
	own      []capability.Handler
	handlers []capability.Handler
	// attached has every capability that has been dealt with, by name; nil for
	// one without a handler. It and handlers grow only in the goroutine that
	// calls the handlers, with dispatch and mu held.
	attached map[string]capability.Handler
	// failed is the reading of the list of devices behind the gateway at which
	// attaching a capability last failed. Used with dispatch held.
	failed map[string]int
	// unfit names the capabilities that a device behind the gateway lists and
	// that do not serve such devices, once logged. Used with dispatch held.
	unfit map[string]bool
	late  chan lateAttach // for pump, from calls

	// What describes the frames of this connection once it is watched.
	describing sync.Mutex
	describer  tap.Describer
	described  bool

	dispatch sync.Mutex // held while handlers see a message
	detached bool       // no more messages for handlers
}

var _ capability.Session = (*session)(nil)

// lateAttach asks pump to attach what the product of a device behind the
// gateway lists, on behalf of a call to that device.
type lateAttach struct {
	product *core.Product
	list    int
	done    chan struct{} // closed when pump has seen to it
}

// arrival is a message that did not come over the connection. done, if set, is
// told whether the handlers have seen it.
type arrival struct {
	core.Message
	done func(bool)
}

func newSession(t *ticket, l transport.Link) *session {
	id := store.NewID().String()
	s := &session{
		r: t.r, adapter: t.adapter, peer: t.peer, started: time.Now(),
		presence: presence{store: t.r.store, device: t.peer.Device.DeviceID, connection: id, encrypted: l.Encrypted(), epoch: t.peer.Device.Epoch.Number},
		log: t.r.log.With("adapter", t.adapter.Name(), "transport", string(l.Kind()),
			"device", t.peer.Device, "connection", id),
		inbox: make(chan *bus.Msg, inboxSize), calls: make(chan struct{}, maxCalls),
		pending: map[string]chan core.ServiceReply{}, ready: make(chan struct{}),
		up: make(chan core.Message), handled: make(chan struct{}), beside: make(chan arrival, inboxSize),
		attached: map[string]capability.Handler{}, failed: map[string]int{}, unfit: map[string]bool{}, late: make(chan lateAttach),
		pumped: make(chan struct{}), queued: make(chan struct{}, 1), nudge: make(chan struct{}, 1),
		checkUpgrade: make(chan struct{}, 1),
		children:     newChildren(t.r.store, t.r.devices, t.peer.Device.DeviceID, id, l.Encrypted()),
	}
	s.children.log = s.log
	s.ctx, s.cancel = context.WithCancelCause(tenancy.WithTenant(context.Background(), t.peer.Device.TenantID))
	o := transport.Options{
		MaxFrameBytes: t.r.limits.MaxFrameBytes, WriteTimeout: t.r.limits.WriteTimeout,
		ControlQueue: t.r.limits.ControlQueue, MediaQueue: t.r.limits.MediaQueue,
		OnClosing: func(reason core.CloseReason) { s.cancel(&transport.ClosedError{Reason: reason}) },
	}
	t.r.metrics.observe(&o, t.adapter.Name(), l.Kind())
	if t.r.tap != nil {
		o.Tap = s.tapFrame
	}
	s.conn = transport.NewConn(id, l, t.handshake, o)
	return s
}

// The capability.Session side.

func (s *session) ID() string             { return s.conn.ID() }
func (s *session) Device() core.DeviceRef { return s.peer.Device }
func (s *session) Product() *core.Product { return s.peer.Product }
func (s *session) Language() string       { return s.language }
func (s *session) Log() *slog.Logger      { return s.log }
func (s *session) DiscardMedia() int      { return s.conn.DiscardMedia() }

func (s *session) protocol() protocol.Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.proto
}

func (s *session) Media() (core.MediaParams, bool) { return s.protocol().Media() }

// Send implements capability.Session and serves downlink.OpSend.
func (s *session) Send(m core.Message) error {
	if err := context.Cause(s.ctx); err != nil {
		return err
	}
	if err := s.permit(s.ctx, m); err != nil {
		return err
	}
	if _, ok := m.(core.MediaOpen); ok {
		s.conversing.Store(true)
	}
	if err := s.protocol().Send(m); err != nil {
		return err
	}
	s.tapMessage(m)
	return nil
}

func (s *session) Close(reason core.CloseReason) {
	if s.endConversation(reason) {
		return
	}
	// The hub hangs up: the conversation is over, and the device can be told
	// to fetch what waited for that.
	if (reason == core.ReasonFinished || reason == core.ReasonIdle) && s.conversing.Load() {
		s.upgrade(false, true)
	}
	if p := s.protocol(); p != nil {
		p.Close(reason) // may add a farewell
	}
	s.conn.Close(reason)
}

func (s *session) Report(m core.Message) error {
	switch m := m.(type) {
	case core.PropertyReport:
	case core.Presence:
		if m.Sub == "" {
			return core.ErrUnsupported
		}
	default:
		return core.ErrUnsupported
	}
	if err := context.Cause(s.ctx); err != nil {
		return err
	}
	select {
	case s.beside <- arrival{Message: m}:
		return nil
	default:
		return capability.ErrBusy
	}
}

func (s *session) Call(ctx context.Context, call core.ServiceCall) (core.ServiceReply, error) {
	return s.ask(ctx, call)
}

func (s *session) SetProperties(ctx context.Context, set core.PropertySet) (core.ServiceReply, error) {
	return s.ask(ctx, set)
}

// ask sends a core.ServiceCall or core.PropertySet and waits for the reply.
func (s *session) ask(ctx context.Context, m core.Message) (core.ServiceReply, error) {
	select {
	case <-s.ready:
	case <-ctx.Done():
		// The cause, not ctx.Err(): when the session is ending, ctx has ended with
		// it, and either case may be taken.
		return core.ServiceReply{}, context.Cause(ctx)
	case <-s.ctx.Done():
	}
	if err := context.Cause(s.ctx); err != nil {
		return core.ServiceReply{}, err
	}
	// The call ends with the session as well, and says so in its cause.
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	defer context.AfterFunc(s.ctx, func() { cancel(context.Cause(s.ctx)) })()

	request := uuid.NewString() // callers do not know of each other
	var id string
	switch v := m.(type) {
	case core.ServiceCall:
		id, v.ID = v.ID, request
		m = v
	case core.PropertySet:
		id, v.ID = v.ID, request
		m = v
	default:
		return core.ServiceReply{}, core.ErrUnsupported
	}
	complete := func(r core.ServiceReply) core.ServiceReply {
		r.ID = id
		if r.Sub == "" {
			r.Sub = core.SubOf(m)
		}
		return r
	}
	// Before the handlers, which may carry out a call on the device themselves.
	if err := s.permit(ctx, m); errors.Is(err, core.ErrLinkNotEncrypted) {
		s.tapError("refused", core.CodeLinkNotEncrypted, nil)
		return complete(core.ServiceReply{Error: &core.ServiceError{
			Code:    core.CodeLinkNotEncrypted,
			Message: "the connection of the device is not encrypted, and its product does not allow control over such a link",
		}}), nil
	} else if err != nil {
		return core.ServiceReply{}, err
	}
	handlers := s.own
	if sub := core.SubOf(m); sub != "" {
		handlers = s.forCall(ctx, sub)
	}
	switch v := m.(type) {
	case core.ServiceCall:
		for _, h := range handlers {
			sh, ok := h.(capability.ServiceHandler)
			if !ok {
				continue
			}
			if reply, handled, err := sh.CallService(ctx, v); handled || err != nil {
				return complete(reply), because(ctx, err)
			}
		}
	case core.PropertySet:
		reply, err := s.set(ctx, v, handlers)
		return complete(reply), because(ctx, err)
	}
	reply, err := s.exchange(ctx, request, m)
	return complete(reply), err
}

// because replaces the error of a request that ctx has ended by the cause of
// that, and keeps that nothing was sent.
func because(ctx context.Context, err error) error {
	switch {
	case err == nil || ctx.Err() == nil:
		return err
	case errors.Is(err, core.ErrNotReady):
		return fmt.Errorf("%w: %w", core.ErrNotReady, context.Cause(ctx))
	}
	return context.Cause(ctx)
}

// exchange sends a request to the device and waits for the reply that has its
// id.
func (s *session) exchange(ctx context.Context, request string, m core.Message) (core.ServiceReply, error) {
	answer := make(chan core.ServiceReply, 1)
	s.mu.Lock()
	s.pending[request] = answer
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.pending, request)
		s.mu.Unlock()
	}()
	if err := cmp.Or(context.Cause(s.ctx), context.Cause(ctx)); err != nil {
		return core.ServiceReply{}, err
	}
	if err := s.protocol().Send(m); err != nil {
		return core.ServiceReply{}, err
	}
	s.tapMessage(m)
	select {
	case reply := <-answer:
		return reply, nil
	case <-ctx.Done():
		return core.ServiceReply{}, context.Cause(ctx)
	}
}

// resolve hands a reply to the ask that waits for it.
func (s *session) resolve(r core.ServiceReply) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	answer, ok := s.pending[r.ID]
	if ok {
		delete(s.pending, r.ID)
		answer <- r // has room for the one reply
	}
	return ok
}

// run is the life of the session. It returns when the link is released.
func (s *session) run() {
	kind := string(s.conn.Kind())
	open := s.r.metrics.connections.WithLabelValues(s.adapter.Name(), kind)
	open.Inc()
	var sub bus.Subscription
	pumping := false
	defer func() {
		if v := recover(); v != nil {
			s.panicked(v)
		}
		s.conn.Close(core.ReasonInternal) // no-op unless something above failed
		s.teardown(sub)
		if pumping {
			<-s.pumped
			s.refuseArrivals()
		}
		s.flushes.Wait() // each records the outcome of its command
		<-s.conn.Done()
		s.r.remove(s)
		reason := string(s.conn.Reason())
		open.Dec()
		s.r.metrics.closed.WithLabelValues(s.adapter.Name(), kind, reason).Inc()
		s.tapDisconnect(reason)
		s.log.Log(context.Background(), s.logLevel("ended"), "session ended", "reason", reason, "duration", time.Since(s.started).Round(time.Millisecond))
	}()

	if !s.r.add(s) {
		s.conn.Close(core.ReasonShutdown)
		return
	}
	late := time.AfterFunc(s.r.limits.HandshakeTimeout, func() { s.Close(core.ReasonHandshakeTimeout) })
	defer late.Stop()
	reason, err := s.open(&sub)
	if err != nil {
		if s.ctx.Err() == nil { // otherwise the connection ended first, which is logged anyway
			s.log.Warn("session not established", "error", err)
		}
		s.tapError("session not established", string(reason), err)
		s.Close(reason)
		return
	}
	late.Stop()
	s.log.Log(context.Background(), s.logLevel("started"), "session started", "setup", time.Since(s.started).Round(time.Millisecond))
	s.tapConnect()

	pumping = true
	go s.read()
	go s.pump()
	s.flush()
	s.renewInBatches()
	if sup, ok := s.upgrades(); ok && sup.Push {
		s.upgrade(true, false)
	}
	s.serve()
}

// open brings the session up. On failure it returns the reason to close with.
func (s *session) open(sub *bus.Subscription) (core.CloseReason, error) {
	p, err := s.adapter.Open(s.ctx, s.conn, s.peer)
	if err != nil {
		if errors.Is(err, transport.ErrUnauthenticated) || errors.Is(err, transport.ErrForbidden) {
			return core.ReasonUnauthorized, err
		}
		return core.ReasonProtocolError, err
	}
	s.mu.Lock()
	s.proto = p
	s.mu.Unlock()
	s.language = core.ParseLanguage(p.Language())

	// Subscribe before claiming, so that a device that looks online can be
	// reached. Requests wait in the inbox until the session is ready.
	*sub, err = s.r.bus.Subscribe(downlink.Subject(s.peer.Device.TenantID, s.peer.Device.DeviceID), s.receive)
	if err != nil {
		return core.ReasonInternal, fmt.Errorf("subscribe: %w", err)
	}
	if err := s.stored(s.presence.claim); errors.Is(err, errRevoked) {
		return core.ReasonUnauthorized, err
	} else if err != nil {
		return core.ReasonInternal, fmt.Errorf("claim presence: %w", err)
	}
	// Older sessions find in the database that they are not the current one. One
	// that misses this finds out when it renews.
	if err := s.announce(); err != nil {
		s.log.Warn("could not announce the new connection", "error", err)
	}

	for _, name := range s.peer.Product.Capabilities {
		h, err := s.attach(name)
		if err != nil {
			return core.ReasonInternal, fmt.Errorf("attach capability %q: %w", name, err)
		}
		if h != nil {
			s.own = append(s.own, h)
		}
	}
	if err := context.Cause(s.ctx); err != nil {
		return core.ReasonInternal, err // the connection has its own reason
	}
	close(s.ready)
	return "", nil
}

// attach attaches the capability of that name, if this node has it, and keeps
// its handler.
func (s *session) attach(name string) (capability.Handler, error) {
	var h capability.Handler
	if c, ok := s.r.caps[name]; !ok {
		s.log.Warn("capability is not available on this node", "capability", name)
	} else {
		var err error
		if h, err = c.Attach(s.ctx, s); err != nil {
			return nil, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attached[name] = h
	if h != nil {
		s.handlers = append(s.handlers, h)
	}
	return h, nil
}

// attachFor attaches what a device behind the gateway needs and the session does
// not have yet, of the capabilities that serve such devices. A capability that fails is left out until the list of devices,
// read list times so far, is read again. dispatch is held.
func (s *session) attachFor(p *core.Product, list int) {
	for _, name := range p.Capabilities {
		if c, here := s.r.caps[name]; here && !capability.ServesSubDevices(c) {
			if !s.unfit[name] {
				s.unfit[name] = true
				s.log.Warn("capability does not serve devices behind a gateway and is left out for them",
					"capability", name, "product", p.ID.String())
			}
			continue
		}
		if _, done := s.attached[name]; done || s.failed[name] == list || s.ctx.Err() != nil {
			continue
		}
		if _, err := s.attach(name); err != nil && s.ctx.Err() == nil {
			s.failed[name] = list
			s.r.metrics.attachFailed.WithLabelValues(name).Inc()
			s.log.Warn("could not attach a capability for a device behind the gateway", "capability", name,
				"product", p.ID.String(), "error", err)
		}
	}
}

// handlersOf returns the handlers for a device of product p behind the gateway:
// those of the capabilities that p lists and that serve such a device, in its
// order, and whether one of this node's has yet to be attached.
func (s *session) handlersOf(p *core.Product) (out []capability.Handler, missing bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, name := range p.Capabilities {
		c, here := s.r.caps[name]
		if here && !capability.ServesSubDevices(c) {
			continue // it may be attached for the connected device
		}
		h, done := s.attached[name]
		if here && !done {
			missing = true
		}
		if h != nil {
			out = append(out, h)
		}
	}
	return out, missing
}

// forCall returns the handlers for a call to the device at address behind the
// gateway. If one has to be attached first, pump does it. None for an address
// without a usable device.
func (s *session) forCall(ctx context.Context, address string) []capability.Handler {
	c, ok := s.lookUp(address)
	if !ok {
		return nil
	}
	handlers, missing := s.handlersOf(c.product)
	if !missing {
		return handlers
	}
	done := make(chan struct{})
	select {
	case s.late <- lateAttach{c.product, c.list, done}:
	case <-ctx.Done():
		return handlers
	}
	select {
	case <-done:
	case <-ctx.Done():
	}
	handlers, _ = s.handlersOf(c.product)
	return handlers
}

func (s *session) announce() error {
	data, err := json.Marshal(downlink.Request{Op: downlink.OpReplaced, ConnectionID: s.ID()})
	if err != nil {
		return err
	}
	return s.r.bus.Publish(s.ctx, downlink.Subject(s.peer.Device.TenantID, s.peer.Device.DeviceID), data)
}

// stored runs a presence update that outlives the session but not storeTimeout.
func (s *session) stored(f func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ctx), storeTimeout)
	defer cancel()
	return f(ctx)
}

// read passes messages from the device to pump, one at a time, until the link is
// gone.
func (s *session) read() {
	defer close(s.up)
	defer func() {
		if v := recover(); v != nil {
			s.panicked(v)
		}
	}()
	for {
		m, err := s.proto.Recv()
		if err != nil {
			if !errors.Is(err, transport.ErrClosed) {
				s.log.Warn("protocol error", "error", err)
				s.tapError("protocol error", string(core.ReasonProtocolError), err)
				s.Close(core.ReasonProtocolError)
			}
			return
		}
		select {
		case s.up <- m:
		case <-s.pumped:
			return
		}
		select {
		case <-s.handled:
		case <-s.pumped:
			return
		}
	}
}

// pump passes messages to the handlers until the device is gone.
func (s *session) pump() {
	defer close(s.pumped)
	defer func() {
		if v := recover(); v != nil {
			s.panicked(v)
		}
	}()
	for {
		select {
		case m, ok := <-s.up:
			if !ok {
				return
			}
			s.tapMessage(m)
			if !s.mayStart(m) {
				s.handled <- struct{}{}
				continue
			}
			if r, ok := m.(core.ServiceReply); !ok || !s.resolve(r) {
				s.deliver(m)
			}
			s.handled <- struct{}{} // read waits for it
		case a := <-s.beside:
			// Work for a session that is ending would be cut short.
			seen := s.ctx.Err() == nil && s.deliver(a.Message)
			if a.done != nil {
				a.done(seen)
			}
		case a := <-s.late:
			s.dispatch.Lock()
			if !s.detached {
				s.attachFor(a.product, a.list)
			}
			s.dispatch.Unlock()
			close(a.done)
		}
	}
}

// logLevel keeps a device that reconnects all the time from filling the log.
func (s *session) logLevel(event string) slog.Level {
	if s.r.sessionsLogged.Allow(event + s.peer.Device.DeviceID.String()) {
		return slog.LevelInfo
	}
	return slog.LevelDebug
}

// mayStart checks, before a conversation of the device begins, that it may
// still have one.
func (s *session) mayStart(m core.Message) bool {
	switch m.(type) {
	case core.MediaOpen, core.WakeWord:
	default:
		return true
	}
	if core.SubOf(m) != "" {
		return true
	}
	err := s.stored(s.presence.check)
	if errors.Is(err, errRevoked) {
		s.Close(core.ReasonUnauthorized)
		return false
	}
	if err != nil {
		s.log.Warn("could not check whether the device may converse", "error", err)
	}
	return true
}

// deliver shows a message to the handlers. It is false when they are gone.
func (s *session) deliver(m core.Message) bool {
	s.observe(m)
	s.dispatch.Lock()
	defer s.dispatch.Unlock()
	if s.detached {
		return false
	}
	handlers := s.own
	if sub := core.SubOf(m); sub != "" {
		c, ok := s.admit(m, sub)
		if !ok {
			return true
		}
		s.attachFor(c.product, c.list)
		handlers, _ = s.handlersOf(c.product)
	}
	for _, h := range handlers {
		h.Handle(s.ctx, m)
	}
	return true
}

// refuseArrivals answers for the messages that pump has left. Nothing adds a
// message with an answer any more.
func (s *session) refuseArrivals() {
	for {
		select {
		case a := <-s.beside:
			if a.done != nil {
				a.done(false)
			}
		default:
			return
		}
	}
}

// serve handles requests and timers until the session ends.
func (s *session) serve() {
	idle := time.NewTimer(s.r.limits.IdleTimeout)
	defer idle.Stop()
	// Spread, because after a restart all devices connect at the same time.
	interval := func() time.Duration {
		return time.Duration(float64(s.r.limits.PresenceInterval) * (0.75 + rand.Float64()/4))
	}
	renew := time.NewTimer(interval())
	defer renew.Stop()
	if s.conn.KeepsAlive() {
		renew.Stop() // see renewInBatches
	}
	for {
		select {
		case <-s.ctx.Done():
			return
		case m := <-s.inbox:
			s.request(m)
		case <-s.nudge:
			s.flush()
		case <-s.checkUpgrade:
			s.upgrade(false, false)
		case <-idle.C:
			// A link that keeps itself alive may be silent for ever between
			// conversations.
			if s.conn.KeepsAlive() && !s.inConversation() {
				idle.Reset(s.r.limits.IdleTimeout)
				continue
			}
			left := s.r.limits.IdleTimeout - s.conn.Idle()
			if left <= 0 {
				s.Close(core.ReasonIdle)
				if !s.conn.KeepsAlive() {
					return
				}
				left = s.r.limits.IdleTimeout // only the conversation has ended
			}
			idle.Reset(left)
		case <-renew.C:
			s.renew()
			s.upgrade(false, false)
			renew.Reset(interval())
		}
	}
}

// renew refreshes the presence and gives way to a newer connection.
func (s *session) renew() {
	current := true
	err := s.stored(func(ctx context.Context) (err error) {
		current, err = s.presence.renew(ctx)
		return err
	})
	if errors.Is(err, errRevoked) {
		s.Close(core.ReasonUnauthorized)
		return
	}
	if err != nil {
		s.log.Warn("could not renew presence", "error", err)
		return
	}
	if !current {
		s.Close(core.ReasonReplaced)
		return
	}
	if err := s.stored(s.children.renew); err != nil {
		s.log.Warn("could not renew the presence of the devices behind the gateway", "error", err)
	}
}

// receive takes a request from the bus. It must not block.
func (s *session) receive(m *bus.Msg) {
	if s.ctx.Err() != nil {
		s.refuse(m)
		return
	}
	select {
	case s.inbox <- m:
	default:
		s.respond(m, downlink.Response{Code: downlink.CodeBusy})
	}
}

func (s *session) respond(m *bus.Msg, r downlink.Response) {
	data, err := json.Marshal(r)
	if err == nil {
		err = m.Respond(data)
	}
	if err != nil && !errors.Is(err, bus.ErrNoReply) {
		s.log.Warn("could not answer a request", "error", err)
	}
}

// refuse answers a request that the ending session has not touched. A replaced
// session stays silent, because its successor answers the same request.
func (s *session) refuse(m *bus.Msg) {
	if s.conn.Reason() != core.ReasonReplaced {
		s.respond(m, downlink.Response{Code: downlink.CodeOffline})
	}
}

func (s *session) request(m *bus.Msg) {
	var req downlink.Request
	if err := json.Unmarshal(m.Data, &req); err != nil {
		s.log.Warn("malformed request on the bus", "error", err)
		s.respond(m, downlink.Response{Code: downlink.CodeFailed})
		return
	}
	switch req.Op {
	case downlink.OpReplaced:
		if req.ConnectionID != s.ID() {
			s.renew()
		}
		return
	case downlink.OpPending:
		s.flush()
		s.respond(m, downlink.Response{})
		return
	case downlink.OpSend, downlink.OpCall, downlink.OpDeliver:
	default: // from a newer node
		s.respond(m, downlink.Response{Code: downlink.CodeUnsupported})
		return
	}
	msg, err := core.Unmarshal(req.Message)
	if err != nil {
		s.respond(m, downlink.Response{Code: s.code(err)})
		return
	}
	if _, check := msg.(core.FirmwareCheck); check && req.Op == downlink.OpSend && req.Device == uuid.Nil {
		s.respond(m, downlink.Response{}) // whether and when is the session's affair
		s.upgrade(false, false)
		return
	}
	switch req.Op {
	case downlink.OpSend:
		if code := s.verify(req.Device, msg); code != "" {
			s.respond(m, downlink.Response{Code: code})
			return
		}
		err := s.Send(msg)
		if errors.Is(err, transport.ErrClosed) {
			s.refuse(m)
			return
		}
		s.respond(m, downlink.Response{Code: s.code(err)})
		return
	case downlink.OpDeliver:
		s.arrive(m, msg)
		return
	}
	switch msg.(type) {
	case core.ServiceCall, core.PropertySet:
	default:
		s.respond(m, downlink.Response{Code: downlink.CodeUnsupported})
		return
	}
	select {
	case s.calls <- struct{}{}:
	default:
		s.respond(m, downlink.Response{Code: downlink.CodeBusy})
		return
	}
	go func() {
		defer func() { <-s.calls }()
		if code := s.verify(req.Device, msg); code != "" {
			s.respond(m, downlink.Response{Code: code})
			return
		}
		s.respond(m, s.answer(msg, time.Duration(req.TimeoutMS)*time.Millisecond))
	}()
}

// arrive passes a message that arrived beside the connection to pump, which
// answers the request once the handlers have seen it.
func (s *session) arrive(m *bus.Msg, msg core.Message) {
	if !downlink.Deliverable(msg) {
		s.respond(m, downlink.Response{Code: downlink.CodeUnsupported})
		return
	}
	done := func(seen bool) {
		if !seen {
			s.refuse(m)
			return
		}
		s.respond(m, downlink.Response{})
	}
	select {
	case s.beside <- arrival{msg, done}:
	default:
		s.respond(m, downlink.Response{Code: downlink.CodeBusy})
	}
}

// verify checks that the device a request is for is still where the message
// says. The caller's route may be old, and the registry is asked rather than the
// cache, because the message may be a write.
func (s *session) verify(target uuid.UUID, m core.Message) downlink.Code {
	if target == uuid.Nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(s.ctx, storeTimeout)
	defer cancel()
	d, err := s.r.devices.Child(ctx, s.peer.Device.DeviceID, core.SubOf(m))
	switch {
	case errors.Is(err, device.ErrUnknownDevice), err == nil && d.ID != target:
		return downlink.CodeMoved
	case err != nil && s.ctx.Err() != nil:
		return downlink.CodeOffline
	case err != nil:
		return s.code(err)
	case d.Status == entdevice.StatusDisabled:
		return downlink.CodeOffline
	}
	active, err := s.r.store.Client(ctx).Product.Query().
		Where(product.ID(d.ProductID), product.StatusEQ(product.StatusActive)).Exist(ctx)
	switch {
	case err != nil && s.ctx.Err() != nil, err == nil && !active:
		return downlink.CodeOffline
	case err != nil:
		return s.code(err)
	}
	return ""
}

// answer asks the device and puts the outcome into a response.
func (s *session) answer(m core.Message, timeout time.Duration) downlink.Response {
	r, _ := s.attempt(m, timeout)
	return r
}

// attempt is answer, and reports whether nothing was sent because the device is
// not ready, so that the request may be made again.
func (s *session) attempt(m core.Message, timeout time.Duration) (r downlink.Response, again bool) {
	defer func() {
		if v := recover(); v != nil {
			s.panicked(v)
			r, again = downlink.Response{Code: downlink.CodeFailed}, false
		}
	}()
	ctx, cancel := context.WithTimeout(s.ctx, timeout)
	defer cancel()
	reply, err := s.ask(ctx, m)
	if err != nil {
		return downlink.Response{Code: s.code(err)}, errors.Is(err, core.ErrNotReady)
	}
	return downlink.Response{Reply: &reply}, false
}

// code translates an error for the bus and logs those that have no code.
func (s *session) code(err error) downlink.Code {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, core.ErrUnsupported):
		return downlink.CodeUnsupported
	case errors.Is(err, core.ErrLinkNotEncrypted):
		return downlink.CodeLinkNotEncrypted
	case errors.Is(err, transport.ErrClosed):
		return downlink.CodeLost
	case errors.Is(err, context.DeadlineExceeded):
		return downlink.CodeTimeout
	}
	s.log.Warn("request failed", "error", err)
	return downlink.CodeFailed
}

// teardown undoes open, as far as it got. ctx has ended.
func (s *session) teardown(sub bus.Subscription) {
	if sub != nil {
		if err := sub.Unsubscribe(); err != nil && !errors.Is(err, bus.ErrClosed) {
			s.log.Warn("could not unsubscribe", "error", err)
		}
	}
	for waiting := true; waiting; {
		select {
		case m := <-s.inbox:
			s.refuse(m)
		default:
			waiting = false
		}
	}
	s.dispatch.Lock() // waits for a running Handle
	s.detached = true
	s.dispatch.Unlock()
	for _, h := range slices.Backward(s.handlers) {
		s.guard(h.Close)
	}
	if p := s.protocol(); p != nil {
		s.guard(func() { p.Close(s.conn.Reason()) })
		if err := s.stored(s.children.release); err != nil {
			s.log.Warn("could not clear the presence of the devices behind the gateway", "error", err)
		}
		if err := s.stored(s.presence.release); err != nil {
			s.log.Warn("could not clear presence", "error", err)
		}
	}
}

// guard keeps a panic in one part from skipping the rest of the teardown.
func (s *session) guard(f func()) {
	defer func() {
		if v := recover(); v != nil {
			s.panicked(v)
		}
	}()
	f()
}

// panicked ends the session instead of the node.
func (s *session) panicked(v any) {
	s.log.Error("panic in session", "panic", v, "stack", string(debug.Stack()))
	s.conn.Close(core.ReasonInternal)
}
