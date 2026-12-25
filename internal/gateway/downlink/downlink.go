// Package downlink reaches a connected device from any node. The node that
// holds the connection answers requests on a subject of the device's own, so
// nobody keeps a routing table, and a single node uses the same path.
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
	// OpCall runs a service and answers with its reply.
	OpCall Op = "call"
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
	CodeLost        Code = "lost"
	CodeTimeout     Code = "timeout"
	CodeBusy        Code = "busy"
	CodeUnsupported Code = "unsupported"
	CodeFailed      Code = "failed"
)

// Request is the bus message to the session. It is internal to this package and
// the session runtime.
type Request struct {
	Op Op `json:"op"`
	// Message is a core message in its bus form.
	Message json.RawMessage `json:"message,omitempty"`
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
)

// Client sends to devices. It needs nothing but the bus, so any role can have
// one. It is safe for concurrent use.
type Client struct{ bus bus.Bus }

// NewClient returns a Client on b.
func NewClient(b bus.Bus) *Client { return &Client{b} }

// Send queues m for a device of the tenant that ctx is bound to. Success means
// that the node holding the connection has queued it, not that the device has
// received it. Media frames cannot be sent. Without a deadline in ctx, it gives
// up after 5 seconds.
//
// The error matches ErrOffline, ErrTimeout, ErrBusy, ErrFailed,
// core.ErrUnsupported or, when the caller gave up, context.Canceled.
func (c *Client) Send(ctx context.Context, device uuid.UUID, m core.Message) error {
	_, err := c.do(ctx, device, OpSend, m, defaultSendTimeout)
	return err
}

// Call runs a service on a device and waits for the reply. A failure that the
// device reports is in ServiceReply.Error, not in the error, which has the same
// values as for Send. Without a deadline in ctx, it gives up after 10 seconds.
// The ID of call is ignored.
func (c *Client) Call(ctx context.Context, device uuid.UUID, call core.ServiceCall) (core.ServiceReply, error) {
	resp, err := c.do(ctx, device, OpCall, call, defaultCallTimeout)
	if err != nil {
		return core.ServiceReply{}, err
	}
	if resp.Reply == nil {
		return core.ServiceReply{}, fmt.Errorf("%w: answer without a reply", ErrFailed)
	}
	return *resp.Reply, nil
}

func (c *Client) do(parent context.Context, device uuid.UUID, op Op, m core.Message, limit time.Duration) (Response, error) {
	scope, err := tenancy.FromContext(parent)
	if err != nil {
		return Response{}, err
	}
	tenant, ok := scope.Tenant()
	if !ok {
		return Response{}, tenancy.ErrNoScope
	}
	body, err := core.Marshal(m)
	if err != nil {
		return Response{}, err
	}
	ctx := parent
	if _, ok := parent.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(parent, limit)
		defer cancel()
	}
	deadline, _ := ctx.Deadline()

	giveUp := func() error {
		if err := parent.Err(); errors.Is(err, context.Canceled) {
			return err
		}
		return ErrTimeout
	}
	start := time.Now()
	for delay := retryFirst; ; delay *= 2 {
		data, err := json.Marshal(Request{Op: op, Message: body, TimeoutMS: max(time.Until(deadline).Milliseconds(), 1)})
		if err != nil {
			return Response{}, fmt.Errorf("downlink: %w", err)
		}
		resp, err := c.request(ctx, Subject(tenant, device), data)
		if err == nil {
			return resp, nil
		}
		if ctx.Err() != nil {
			return Response{}, giveUp()
		}
		if !errors.Is(err, errRetry) {
			return Response{}, err
		}
		if time.Since(start)+delay > retryFor {
			return Response{}, ErrOffline
		}
		select {
		case <-ctx.Done():
			return Response{}, giveUp()
		case <-time.After(delay):
		}
	}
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
	case CodeLost:
		return Response{}, ErrOffline
	case CodeTimeout:
		return Response{}, ErrTimeout
	case CodeBusy:
		return Response{}, ErrBusy
	case CodeUnsupported:
		return Response{}, core.ErrUnsupported
	}
	return Response{}, ErrFailed
}
