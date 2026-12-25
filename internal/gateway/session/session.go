package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

const (
	// storeTimeout bounds each presence update.
	storeTimeout = 5 * time.Second
	// inboxSize is how many requests from the bus may wait for a session.
	inboxSize = 32
	// maxCalls is how many service calls from the bus a device handles at once.
	maxCalls = 8
)

// session is one device connection. Three goroutines work on it: run, which
// owns the lifecycle and serves the bus; pump, which reads from the device; and
// the writer inside transport.Conn. Everything that ends a session does so by
// closing conn, which ends ctx, which makes run tear down.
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

	mu      sync.Mutex
	proto   protocol.Session // nil until open
	pending map[string]chan core.ServiceReply

	language string // set before capabilities are attached

	ready    chan struct{}        // closed once handlers is complete
	handlers []capability.Handler // in the order of the product

	dispatch sync.Mutex // held while handlers see a message
	detached bool       // no more messages for handlers
}

var _ capability.Session = (*session)(nil)

func newSession(t *ticket, l transport.Link) *session {
	id := store.NewID().String()
	s := &session{
		r: t.r, adapter: t.adapter, peer: t.peer, started: time.Now(),
		presence: presence{t.r.store, t.peer.Device.DeviceID, id},
		log: t.r.log.With("adapter", t.adapter.Name(), "transport", string(l.Kind()),
			"device", t.peer.Device, "connection", id),
		inbox: make(chan *bus.Msg, inboxSize), calls: make(chan struct{}, maxCalls),
		pending: map[string]chan core.ServiceReply{}, ready: make(chan struct{}),
	}
	s.ctx, s.cancel = context.WithCancelCause(tenancy.WithTenant(context.Background(), t.peer.Device.TenantID))
	o := transport.Options{
		MaxFrameBytes: t.r.limits.MaxFrameBytes, WriteTimeout: t.r.limits.WriteTimeout,
		ControlQueue: t.r.limits.ControlQueue, MediaQueue: t.r.limits.MediaQueue,
		OnClosing: func(reason core.CloseReason) { s.cancel(&transport.ClosedError{Reason: reason}) },
	}
	t.r.metrics.observe(&o, t.adapter.Name(), l.Kind())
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

func (s *session) Send(m core.Message) error {
	if err := context.Cause(s.ctx); err != nil {
		return err
	}
	return s.protocol().Send(m)
}

func (s *session) Close(reason core.CloseReason) {
	if p := s.protocol(); p != nil {
		p.Close(reason) // may add a farewell
	}
	s.conn.Close(reason)
}

func (s *session) Call(ctx context.Context, call core.ServiceCall) (core.ServiceReply, error) {
	select {
	case <-s.ready:
	case <-ctx.Done():
		return core.ServiceReply{}, ctx.Err()
	case <-s.ctx.Done():
	}
	if err := context.Cause(s.ctx); err != nil {
		return core.ServiceReply{}, err
	}
	// The call ends with the session as well, and says so in its cause.
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	defer context.AfterFunc(s.ctx, func() { cancel(context.Cause(s.ctx)) })()

	id := call.ID
	call.ID = uuid.NewString() // callers do not know of each other
	for _, h := range s.handlers {
		sh, ok := h.(capability.ServiceHandler)
		if !ok {
			continue
		}
		if reply, handled, err := sh.CallService(ctx, call); handled || err != nil {
			if err != nil && ctx.Err() != nil {
				err = context.Cause(ctx)
			}
			reply.ID = id
			return reply, err
		}
	}

	answer := make(chan core.ServiceReply, 1)
	s.mu.Lock()
	s.pending[call.ID] = answer
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.pending, call.ID)
		s.mu.Unlock()
	}()
	if err := s.Send(call); err != nil {
		return core.ServiceReply{}, err
	}
	select {
	case reply := <-answer:
		reply.ID = id
		return reply, nil
	case <-ctx.Done():
		return core.ServiceReply{}, context.Cause(ctx)
	}
}

// resolve hands a reply to the Call that waits for it.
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
	pumped := make(chan struct{})
	pumping := false
	defer func() {
		if v := recover(); v != nil {
			s.panicked(v)
		}
		s.conn.Close(core.ReasonInternal) // no-op unless something above failed
		s.teardown(sub)
		if pumping {
			<-pumped
		}
		<-s.conn.Done()
		s.r.remove(s)
		reason := string(s.conn.Reason())
		open.Dec()
		s.r.metrics.closed.WithLabelValues(s.adapter.Name(), kind, reason).Inc()
		s.log.Info("session ended", "reason", reason, "duration", time.Since(s.started).Round(time.Millisecond))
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
		s.Close(reason)
		return
	}
	late.Stop()
	s.log.Info("session started", "setup", time.Since(s.started).Round(time.Millisecond))

	pumping = true
	go func() {
		defer close(pumped)
		s.pump()
	}()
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
	if err := s.stored(s.presence.claim); err != nil {
		return core.ReasonInternal, fmt.Errorf("claim presence: %w", err)
	}
	// Older sessions find in the database that they are not the current one. One
	// that misses this finds out when it renews.
	if err := s.announce(); err != nil {
		s.log.Warn("could not announce the new connection", "error", err)
	}

	for _, name := range s.peer.Product.Capabilities {
		c, ok := s.r.caps[name]
		if !ok {
			s.log.Warn("capability is not available on this node", "capability", name)
			continue
		}
		h, err := c.Attach(s.ctx, s)
		if err != nil {
			return core.ReasonInternal, fmt.Errorf("attach capability %q: %w", name, err)
		}
		if h != nil {
			s.handlers = append(s.handlers, h)
		}
	}
	if err := context.Cause(s.ctx); err != nil {
		return core.ReasonInternal, err // the connection has its own reason
	}
	close(s.ready)
	return "", nil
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

// pump passes messages from the device to the handlers until the link is gone.
func (s *session) pump() {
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
				s.Close(core.ReasonProtocolError)
			}
			return
		}
		if r, ok := m.(core.ServiceReply); ok && s.resolve(r) {
			continue
		}
		s.deliver(m)
	}
}

func (s *session) deliver(m core.Message) {
	s.dispatch.Lock()
	defer s.dispatch.Unlock()
	if s.detached {
		return
	}
	for _, h := range s.handlers {
		h.Handle(s.ctx, m)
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
	for {
		select {
		case <-s.ctx.Done():
			return
		case m := <-s.inbox:
			s.request(m)
		case <-idle.C:
			left := s.r.limits.IdleTimeout - s.conn.Idle()
			if left <= 0 {
				s.Close(core.ReasonIdle)
				return
			}
			idle.Reset(left)
		case <-renew.C:
			s.renew()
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
	if err != nil {
		s.log.Warn("could not renew presence", "error", err)
		return
	}
	if !current {
		s.Close(core.ReasonReplaced)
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
	case downlink.OpSend, downlink.OpCall:
	default: // from a newer node
		s.respond(m, downlink.Response{Code: downlink.CodeUnsupported})
		return
	}
	msg, err := core.Unmarshal(req.Message)
	if err != nil {
		s.respond(m, downlink.Response{Code: s.code(err)})
		return
	}
	if req.Op == downlink.OpSend {
		err := s.Send(msg)
		if errors.Is(err, transport.ErrClosed) {
			s.refuse(m)
			return
		}
		s.respond(m, downlink.Response{Code: s.code(err)})
		return
	}
	call, ok := msg.(core.ServiceCall)
	if !ok {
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
		s.respond(m, s.answer(call, time.Duration(req.TimeoutMS)*time.Millisecond))
	}()
}

// answer runs a call from the bus.
func (s *session) answer(call core.ServiceCall, timeout time.Duration) (r downlink.Response) {
	defer func() {
		if v := recover(); v != nil {
			s.panicked(v)
			r = downlink.Response{Code: downlink.CodeFailed}
		}
	}()
	ctx, cancel := context.WithTimeout(s.ctx, timeout)
	defer cancel()
	reply, err := s.Call(ctx, call)
	if err != nil {
		return downlink.Response{Code: s.code(err)}
	}
	return downlink.Response{Reply: &reply}
}

// code translates an error for the bus and logs those that have no code.
func (s *session) code(err error) downlink.Code {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, core.ErrUnsupported):
		return downlink.CodeUnsupported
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
