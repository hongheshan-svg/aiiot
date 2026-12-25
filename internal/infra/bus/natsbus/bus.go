package natsbus

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
)

const (
	// Headers of the driver. Publishers cannot use the Nats- prefix, and it is
	// hidden from receivers.
	reservedPrefix = "nats-"
	// durableHeader marks a PublishDurable, whose reply subject awaits the
	// stream's acknowledgement and must not be answered by subscribers.
	durableHeader = "Nats-Aiiot-Durable"
	// statusHeader carries the publisher's "Status" header. Under its own name
	// an empty message would be taken for a protocol status by the client.
	statusHeader = "Nats-Aiiot-Status"

	flushTimeout = 5 * time.Second
	pingTimeout  = 2 * time.Second
)

// Bus is a bus.Bus on one NATS connection.
type Bus struct {
	nc       *nats.Conn
	js       jetstream.JetStream
	server   *server.Server // nil when the server is external
	log      *slog.Logger
	replicas int

	// ctx ends when Close begins; consumers derive from it.
	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	closing bool // no new subscriptions, consumers or handler calls
	subs    map[*plainSub]struct{}
	running sync.WaitGroup // handler calls and consumer workers

	closed    atomic.Bool // handlers are done and the connection is going away
	closeOnce sync.Once
}

var _ bus.Bus = (*Bus)(nil)

func (b *Bus) isClosing() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.closing
}

// mapErr translates client errors into those of the contract.
func (b *Bus) mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case b.closed.Load() || errors.Is(err, nats.ErrConnectionClosed):
		return fmt.Errorf("%w: %w", bus.ErrClosed, err)
	default:
		return fmt.Errorf("natsbus: %w", err)
	}
}

// checkSubject rejects what would corrupt the protocol or never match.
func checkSubject(s string, wildcards bool) error {
	for rest, more := s, true; more; {
		var t string
		t, rest, more = strings.Cut(rest, ".")
		wild := t == "*" || t == ">" && !more
		if t == "" || strings.ContainsAny(t, " \t\r\n") || wild && !wildcards {
			return fmt.Errorf("natsbus: invalid subject %q", s)
		}
	}
	return nil
}

func checkName(s string) error {
	if s == "" || strings.ContainsAny(s, ".*> \t\r\n/\\") {
		return fmt.Errorf("natsbus: invalid stream or durable name %q", s)
	}
	return nil
}

// message validates a publish and builds what goes on the wire. The message ID
// is not part of it: only PublishDurable sends one.
func (b *Bus) message(ctx context.Context, subject string, data []byte, o bus.PubOptions) (*nats.Msg, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := o.Validate(); err != nil {
		return nil, err
	}
	if b.closed.Load() {
		return nil, bus.ErrClosed
	}
	if err := checkSubject(subject, false); err != nil {
		return nil, err
	}
	m := &nats.Msg{Subject: subject, Data: data}
	if len(o.Header) > 0 {
		m.Header = make(nats.Header, len(o.Header)+1)
		for k, v := range o.Header {
			if k == "Status" {
				k = statusHeader
			}
			m.Header[k] = []string{v}
		}
	}
	return m, nil
}

// header returns what the publisher set, or nil.
func header(h nats.Header) map[string]string {
	var out map[string]string
	for k, v := range h {
		if k == statusHeader {
			k = "Status"
		} else if len(k) >= len(reservedPrefix) && strings.EqualFold(k[:len(reservedPrefix)], reservedPrefix) {
			continue
		}
		if len(v) == 0 {
			continue
		}
		if out == nil {
			out = make(map[string]string, len(h))
		}
		out[k] = v[0]
	}
	return out
}

// Publish implements bus.Bus.
func (b *Bus) Publish(ctx context.Context, subject string, data []byte, opts ...bus.PubOption) error {
	m, err := b.message(ctx, subject, data, bus.NewPubOptions(opts...))
	if err != nil {
		return err
	}
	return b.mapErr(b.nc.PublishMsg(m))
}

type plainSub struct {
	b       *Bus
	sub     *nats.Subscription
	stopped atomic.Bool
}

// Unsubscribe implements bus.Subscription.
func (s *plainSub) Unsubscribe() error {
	if s.stopped.Swap(true) {
		return nil
	}
	s.b.mu.Lock()
	delete(s.b.subs, s)
	s.b.mu.Unlock()
	err := s.sub.Unsubscribe()
	if errors.Is(err, nats.ErrConnectionClosed) || errors.Is(err, nats.ErrBadSubscription) {
		return nil // already gone
	}
	return s.b.mapErr(err)
}

// enter registers a handler call, unless the bus is closing.
func (b *Bus) enter() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closing {
		return false
	}
	b.running.Add(1)
	return true
}

// Subscribe implements bus.Bus.
func (b *Bus) Subscribe(subject string, h bus.Handler, opts ...bus.SubOption) (bus.Subscription, error) {
	if b.isClosing() {
		return nil, bus.ErrClosed
	}
	if err := checkSubject(subject, true); err != nil {
		return nil, err
	}
	// The client would buffer the subscription and report success.
	if !b.nc.IsConnected() {
		return nil, b.mapErr(nats.ErrDisconnected)
	}
	s := &plainSub{b: b}
	// The client calls this from one goroutine per subscription, in order.
	cb := func(m *nats.Msg) {
		if s.stopped.Load() || !b.enter() {
			return
		}
		defer b.running.Done()
		var respond func([]byte) error
		if m.Reply != "" && m.Header.Get(durableHeader) == "" {
			respond = func(data []byte) error { return b.mapErr(m.Respond(data)) }
		}
		h(bus.NewMsg(m.Subject, header(m.Header), m.Data, respond))
	}
	var err error
	// An empty queue name is a plain subscription.
	if s.sub, err = b.nc.QueueSubscribe(subject, bus.NewSubOptions(opts...).Queue, cb); err != nil {
		return nil, b.mapErr(err)
	}
	// The round trip makes sure the server has the subscription.
	if err := b.nc.FlushTimeout(flushTimeout); err != nil {
		_ = s.Unsubscribe()
		return nil, b.mapErr(err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closing {
		_ = s.sub.Unsubscribe()
		return nil, bus.ErrClosed
	}
	b.subs[s] = struct{}{}
	return s, nil
}

// Request implements bus.Bus.
func (b *Bus) Request(ctx context.Context, subject string, data []byte, opts ...bus.PubOption) (*bus.Msg, error) {
	m, err := b.message(ctx, subject, data, bus.NewPubOptions(opts...))
	if err != nil {
		return nil, err
	}
	reply, err := b.nc.RequestMsgWithContext(ctx, m)
	switch {
	case errors.Is(err, nats.ErrNoResponders):
		return nil, bus.ErrNoResponders
	case err != nil:
		return nil, b.mapErr(err)
	}
	if stream := b.streamAck(ctx, subject, reply); stream != "" {
		return nil, fmt.Errorf("natsbus: request on %q was answered by stream %q, which captures the subject", subject, stream)
	}
	return bus.NewMsg(reply.Subject, header(reply.Header), reply.Data, nil), nil
}

// streamAck returns the name of the stream if reply is its acknowledgement of
// the request rather than an answer.
func (b *Bus) streamAck(ctx context.Context, subject string, reply *nats.Msg) string {
	if len(reply.Header) > 0 || !bytes.HasPrefix(reply.Data, []byte(`{"stream":`)) {
		return ""
	}
	var ack struct {
		Stream string `json:"stream"`
		Seq    uint64 `json:"seq"`
	}
	if json.Unmarshal(reply.Data, &ack) != nil || ack.Seq == 0 {
		return ""
	}
	if name, err := b.js.StreamNameBySubject(ctx, subject); err != nil || name != ack.Stream {
		return ""
	}
	return ack.Stream
}

// Ping implements bus.Bus with one round trip to the server.
func (b *Bus) Ping(ctx context.Context) error {
	if b.isClosing() {
		return bus.ErrClosed
	}
	if !b.nc.IsConnected() {
		return b.mapErr(nats.ErrDisconnected)
	}
	ctx, cancel := context.WithTimeout(ctx, pingTimeout) // the flush requires a deadline
	defer cancel()
	return b.mapErr(b.nc.FlushWithContext(ctx))
}

// Close implements bus.Bus. Running handlers can still publish and respond
// while it waits for them.
func (b *Bus) Close() error {
	b.closeOnce.Do(func() {
		b.mu.Lock()
		b.closing = true
		subs := b.subs
		b.subs = nil
		b.mu.Unlock()

		b.cancel()
		for s := range subs {
			s.stopped.Store(true)
			_ = s.sub.Unsubscribe() // fails only if the connection is gone
		}
		b.running.Wait()

		if b.nc.IsConnected() {
			_ = b.nc.FlushTimeout(pingTimeout) // hand over what handlers published
		}
		b.closed.Store(true)
		b.nc.Close()
		if b.server != nil {
			stopServer(b.server)
		}
	})
	return nil
}
