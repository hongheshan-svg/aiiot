// Package downlink reaches a connected device from any node. The node that
// holds the connection answers requests on a subject of the device's own, so
// nobody keeps a routing table, and a single node uses the same path.
//
// A device behind a gateway has no connection. A Client with a store finds the
// gateway and sends to its session, with the device's address there as the Sub of
// the message; callers only ever name the device. The route is cached, and the
// session checks it against the registry, so that a device that has moved in the
// meantime cannot make another one take its message.
//
// A command for a device that may be away is stored (Client.Queue) and delivered
// by the session of the device or its gateway, now or when there is one. Every
// command is attempted at most once: a session first claims it, by moving it from
// pending to delivered with a conditional update, and sends it only then. If the
// connection or the node is lost between the claim and the reply, nobody knows
// whether the device has carried it out, and the command ends as failed with that
// reason. It is not sent again, because a write is not safe to repeat; whoever
// asked can look at the device and decide.
package downlink

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// Subject is where the session of a device takes requests. Everything under
// "dev." is request subjects: no stream may capture them, or the stream would
// answer instead of the device.
func Subject(tenant, device uuid.UUID) string {
	return "dev." + tenant.String() + "." + device.String() + ".down"
}

// Errors that callers may test with errors.Is.
var (
	// ErrOffline reports a device without a session on any node.
	ErrOffline = errors.New("downlink: device offline")
	// ErrTimeout reports that no answer came in time. The device may still have
	// received the message.
	ErrTimeout = errors.New("downlink: timed out")
	// ErrBusy reports a device with too many requests in progress.
	ErrBusy = errors.New("downlink: device busy")
	// ErrFailed reports a failure inside the platform.
	ErrFailed = errors.New("downlink: failed")
)

// Op is what a Request asks for.
type Op string

// The operations.
const (
	// OpSend queues a message for the device.
	OpSend Op = "send"
	// OpCall runs a service or sets properties, and answers with the reply.
	OpCall Op = "call"
	// OpDeliver hands a message to the capabilities as if the device had sent it,
	// and answers when they have seen it.
	OpDeliver Op = "deliver"
	// OpPending says that there are new commands in the database for the device or
	// one behind it.
	OpPending Op = "pending"
	// OpReplaced announces a new connection of the device, for older sessions
	// to give way. It expects no answer.
	OpReplaced Op = "replaced"
)

// Code is the outcome in a Response; empty means success.
type Code string

// The codes.
const (
	// CodeOffline: the session was ending and nothing reached the device, so a
	// retry is safe.
	CodeOffline Code = "offline"
	// CodeLost: the session ended after the device may have got the message.
	CodeLost Code = "lost"
	// CodeMoved: the device is not, or no longer, at that address of this
	// gateway. Nothing reached it.
	CodeMoved       Code = "moved"
	CodeTimeout     Code = "timeout"
	CodeBusy        Code = "busy"
	CodeUnsupported Code = "unsupported"
	// CodeLinkNotEncrypted: a write or call sent with OpSend was refused, see
	// core.ErrLinkNotEncrypted. Nothing reached the device. OpCall says so in
	// its reply instead.
	CodeLinkNotEncrypted Code = core.CodeLinkNotEncrypted
	CodeFailed           Code = "failed"
)

// Request is the bus message to the session. It is internal to this package and
// the session runtime.
type Request struct {
	Op Op `json:"op"`
	// Message is a core message in its bus form.
	Message json.RawMessage `json:"message,omitempty"`
	// Device is set when the message is for a device behind the connected one:
	// the id of the device expected at the Sub of the message.
	Device uuid.UUID `json:"device,omitzero"`
	// TimeoutMS is how long the caller waits. It is relative, because the clocks
	// of two nodes differ.
	TimeoutMS    int64  `json:"timeout_ms,omitempty"`
	ConnectionID string `json:"connection_id,omitempty"`
}

// Response answers a Request.
type Response struct {
	Code  Code               `json:"code,omitempty"`
	Reply *core.ServiceReply `json:"reply,omitempty"`
}

const (
	defaultSendTimeout = 5 * time.Second
	defaultCallTimeout = 10 * time.Second
	// A device that reconnects, or whose subscription is still spreading through
	// a bus cluster, is unreachable for a moment.
	retryFor   = 500 * time.Millisecond
	retryFirst = 25 * time.Millisecond
	// A device that reconnects finds its commands by itself, so only the spreading
	// of the subscription is waited for.
	retryPending = 100 * time.Millisecond
)

// Client sends to devices. It is safe for concurrent use.
type Client struct {
	bus    bus.Bus
	store  *store.Store // nil without WithStore
	routes routes
}

// Option customizes a Client.
type Option func(*Client)

// WithStore lets the client reach devices behind a gateway and queue commands.
// Without it a Client needs nothing but the bus, and finds only devices with a
// connection of their own: one behind a gateway looks offline.
func WithStore(s *store.Store) Option { return func(c *Client) { c.store = s } }

// NewClient returns a Client on b.
func NewClient(b bus.Bus, opts ...Option) *Client {
	c := &Client{bus: b}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Send queues m for a device of the tenant that ctx is bound to. Success means
// that the node holding the connection has queued it, not that the device has
// received it. Media frames cannot be sent, and to a device behind a gateway
// only what has a Sub. Without a deadline in ctx, it gives up after 5 seconds.
//
// The error matches ErrOffline, ErrTimeout, ErrBusy, ErrFailed,
// core.ErrUnsupported, core.ErrLinkNotEncrypted (for a core.PropertySet or
// core.ServiceCall) or, when the caller gave up, context.Canceled.
func (c *Client) Send(ctx context.Context, device uuid.UUID, m core.Message) error {
	_, err := c.do(ctx, device, OpSend, m, defaultSendTimeout)
	return err
}

// Call runs a service on a device and waits for the reply. A failure that the
// device reports is in ServiceReply.Error, not in the error, which has the same
// values as for Send; a refusal because of an unencrypted link is in the
// ServiceReply.Error too, as core.CodeLinkNotEncrypted. Without a deadline in ctx, it gives up after 10 seconds.
// The ID of call is ignored.
func (c *Client) Call(ctx context.Context, device uuid.UUID, call core.ServiceCall) (core.ServiceReply, error) {
	return c.ask(ctx, device, call)
}

// SetProperties changes properties of a device and waits for its reply, in the
// way of Call. Whether the thing model lets them be written is for the caller to
// check.
func (c *Client) SetProperties(ctx context.Context, device uuid.UUID, set core.PropertySet) (core.ServiceReply, error) {
	return c.ask(ctx, device, set)
}

func (c *Client) ask(ctx context.Context, device uuid.UUID, m core.Message) (core.ServiceReply, error) {
	resp, err := c.do(ctx, device, OpCall, m, defaultCallTimeout)
	if err != nil {
		return core.ServiceReply{}, err
	}
	if resp.Reply == nil {
		return core.ServiceReply{}, fmt.Errorf("%w: answer without a reply", ErrFailed)
	}
	return *resp.Reply, nil
}

// Deliver hands a message that arrived beside the connection to the capabilities
// of the connected device, as if the device had sent it: they see it in turn with
// the device's own messages. It is for a core.Attachment, whose bytes came over
// HTTPS, possibly to another node; anything else is core.ErrUnsupported. Success
// means that the capabilities have seen it. The errors and the time limit are
// those of Send; ErrOffline means that the device has no session.
func (c *Client) Deliver(ctx context.Context, device uuid.UUID, m core.Message) error {
	if !Deliverable(m) {
		return fmt.Errorf("%w: %T cannot be delivered for a device", core.ErrUnsupported, m)
	}
	_, err := c.do(ctx, device, OpDeliver, m, defaultSendTimeout)
	return err
}

// Deliverable reports whether Client.Deliver takes m.
func Deliverable(m core.Message) bool {
	_, ok := m.(core.Attachment)
	return ok
}

// errUnreached is ErrOffline when it is certain that nothing reached the device.
var errUnreached = fmt.Errorf("%w: it has no session", ErrOffline)

// do finds the session that serves the device and sends it one request.
func (c *Client) do(parent context.Context, device uuid.UUID, op Op, m core.Message, limit time.Duration) (Response, error) {
	scope, err := tenancy.FromContext(parent)
	if err != nil {
		return Response{}, err
	}
	tenant, ok := scope.Tenant()
	if !ok {
		return Response{}, tenancy.ErrNoScope
	}
	ctx := parent
	if _, ok := parent.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(parent, limit)
		defer cancel()
	}
	giveUp := func(err error) error {
		switch {
		case ctx.Err() == nil:
			return err
		case errors.Is(parent.Err(), context.Canceled):
			return parent.Err()
		}
		return ErrTimeout
	}

	to, cached, err := c.route(ctx, tenant, device)
	if err != nil {
		return Response{}, giveUp(err)
	}
	resp, err := c.via(ctx, tenant, device, to, op, m)
	if cached && errors.Is(err, errUnreached) {
		// It may have been put behind a gateway, or moved.
		now, lookupErr := c.lookup(ctx, tenant, device)
		if lookupErr != nil {
			return Response{}, giveUp(lookupErr)
		}
		if now != to {
			resp, err = c.via(ctx, tenant, device, now, op, m)
		}
	}
	if err != nil {
		return Response{}, giveUp(err)
	}
	return resp, nil
}

// via sends a request over a route, again and again for a moment while nobody
// answers.
func (c *Client) via(ctx context.Context, tenant, device uuid.UUID, to route, op Op, m core.Message) (Response, error) {
	req := Request{Op: op}
	if to.sub != "" && op != OpPending {
		var ok bool
		if m, ok = addressed(m, to.sub); !ok {
			return Response{}, fmt.Errorf("%w: %T for a device behind a gateway", core.ErrUnsupported, m)
		}
		req.Device = device
	}
	if m != nil {
		body, err := core.Marshal(m)
		if err != nil {
			return Response{}, err
		}
		req.Message = body
	}
	window := retryFor
	if op == OpPending {
		window = retryPending
	}
	deadline, _ := ctx.Deadline()
	start := time.Now()
	for delay := retryFirst; ; delay *= 2 {
		req.TimeoutMS = max(time.Until(deadline).Milliseconds(), 1)
		data, err := json.Marshal(req)
		if err != nil {
			return Response{}, fmt.Errorf("downlink: %w", err)
		}
		resp, err := c.request(ctx, Subject(tenant, to.session), data)
		if err == nil || ctx.Err() != nil || !errors.Is(err, errRetry) {
			return resp, err
		}
		if time.Since(start)+delay > window {
			return Response{}, errUnreached
		}
		select {
		case <-ctx.Done():
			return Response{}, ctx.Err()
		case <-time.After(delay):
		}
	}
}

// addressed returns m with sub, if it is a message for a device that has a place
// for one. A Sub of the caller's own is refused: nothing sits behind a device
// that is itself behind a gateway.
func addressed(m core.Message, sub string) (core.Message, bool) {
	if core.SubOf(m) != "" {
		return m, false
	}
	switch v := m.(type) {
	case core.ServiceCall:
		v.Sub = sub
		return v, true
	case core.PropertySet:
		v.Sub = sub
		return v, true
	}
	return m, false
}

var errRetry = errors.New("downlink: not delivered")

func (c *Client) request(ctx context.Context, subject string, data []byte) (Response, error) {
	msg, err := c.bus.Request(ctx, subject, data)
	if errors.Is(err, bus.ErrNoResponders) {
		return Response{}, errRetry
	}
	if err != nil {
		return Response{}, fmt.Errorf("%w: %w", ErrFailed, err)
	}
	var r Response
	if err := json.Unmarshal(msg.Data, &r); err != nil {
		return Response{}, fmt.Errorf("%w: %w", ErrFailed, err)
	}
	switch r.Code {
	case "":
		return r, nil
	case CodeOffline:
		return Response{}, errRetry
	case CodeMoved:
		return Response{}, errUnreached
	case CodeLost:
		return Response{}, ErrOffline
	case CodeTimeout:
		return Response{}, ErrTimeout
	case CodeBusy:
		return Response{}, ErrBusy
	case CodeUnsupported:
		return Response{}, core.ErrUnsupported
	case CodeLinkNotEncrypted:
		return Response{}, core.ErrLinkNotEncrypted
	}
	return Response{}, ErrFailed
}
