// Package bus is the message bus contract. Subjects follow NATS rules: tokens
// separated by ".", with "*" (one token) and a trailing ">" (one or more
// tokens) as wildcards in subscriptions and stream definitions.
//
// Plain messages (Publish, Subscribe, Request) are at-most-once and only reach
// current subscribers. Durable messages (PublishDurable, Consume) are stored in
// a stream and delivered at least once, so their handlers must be idempotent.
package bus

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

// Errors that callers may test with errors.Is.
var (
	// ErrNoReply is returned by Msg.Respond when the message is not a request.
	ErrNoReply = errors.New("bus: message does not expect a reply")
	// ErrNoResponders is returned by Request, without waiting for the timeout,
	// when nobody is subscribed to the subject.
	ErrNoResponders = errors.New("bus: no responders")
	// ErrNoStream is returned by PublishDurable when no stream captures the
	// subject, and by Consume when the stream does not exist.
	ErrNoStream = errors.New("bus: no such stream")
	// ErrInvalidHeader is returned by the publish methods for a header that
	// PubOptions.Validate rejects.
	ErrInvalidHeader = errors.New("bus: invalid header")
	// ErrClosed is returned by operations on a closed Bus.
	ErrClosed = errors.New("bus: closed")
)

// Msg is a received message. The receiver owns it and may keep it. Header holds
// exactly what the publisher set with WithHeader, and is nil without any;
// headers a driver uses internally are not shown.
type Msg struct {
	Subject string
	Header  map[string]string
	Data    []byte

	respond func(data []byte) error
}

// NewMsg builds a Msg; it exists for drivers. respond is nil when the message
// is not a request.
func NewMsg(subject string, header map[string]string, data []byte, respond func(data []byte) error) *Msg {
	return &Msg{Subject: subject, Header: header, Data: data, respond: respond}
}

// Respond answers a request. It returns ErrNoReply when the message was not
// one. The requester uses the first answer and ignores any others.
func (m *Msg) Respond(data []byte) error {
	if m.respond == nil {
		return ErrNoReply
	}
	return m.respond(data)
}

// Handler receives plain messages. Calls for one subscription are sequential
// and in arrival order, so a slow handler must hand work to its own goroutine.
type Handler func(m *Msg)

// DurableHandler receives stream messages. Returning nil acknowledges the
// message; an error means redeliver with backoff. ctx ends after the ack wait
// (the message is then redelivered) and when the subscription or bus closes.
type DurableHandler func(ctx context.Context, m *Msg) error

// Subscription is an active Subscribe or Consume.
type Subscription interface {
	// Unsubscribe stops further deliveries without waiting for a running
	// handler, so it may be called from one. A durable consumer keeps its
	// position for the next Consume. For a consumer it also withdraws what it
	// has asked the server for: a message published after it returns is not
	// delivered to this subscription, and one that was on its way is handled by
	// it or handed back at once, which counts as a delivery attempt (see
	// WithMaxDeliver). This takes a round trip to the server and is bounded in
	// time; a driver documents when a message can still be left to wait for the
	// ack wait. Calling it again is a no-op.
	Unsubscribe() error
}

// StreamConfig describes a durable stream. Zero limits mean unlimited; when a
// limit is reached the oldest messages are dropped.
type StreamConfig struct {
	Name     string
	Subjects []string
	MaxAge   time.Duration
	MaxBytes int64
	// DuplicateWindow is how long the stream remembers message IDs (see
	// WithMsgID). Drivers use the value resolved by DedupWindow.
	DuplicateWindow time.Duration
}

// DefaultDuplicateWindow applies when StreamConfig.DuplicateWindow is zero.
const DefaultDuplicateWindow = 2 * time.Minute

// DedupWindow resolves DuplicateWindow: the default when unset, and never more
// than MaxAge, which NATS does not accept.
func (c StreamConfig) DedupWindow() time.Duration {
	w := c.DuplicateWindow
	if w <= 0 {
		w = DefaultDuplicateWindow
	}
	if c.MaxAge > 0 {
		w = min(w, c.MaxAge)
	}
	return w
}

// PubOptions is the resolved form of PubOption, for drivers.
type PubOptions struct {
	Header map[string]string
	MsgID  string
}

// PubOption customizes Publish, Request and PublishDurable.
type PubOption func(*PubOptions)

// WithHeader adds a header, which the receiver finds in Msg.Header. Keys are
// case-sensitive; setting one again replaces it. See PubOptions.Validate for
// what is allowed.
func WithHeader(key, value string) PubOption {
	return func(o *PubOptions) {
		if o.Header == nil {
			o.Header = map[string]string{}
		}
		o.Header[key] = value
	}
}

// WithMsgID makes PublishDurable idempotent: if the stream already stored a
// message with this ID within its duplicate window, the call succeeds without
// storing another. Current plain subscribers may still see the repetition.
// Publish and Request ignore the ID.
func WithMsgID(id string) PubOption {
	return func(o *PubOptions) { o.MsgID = id }
}

// NewPubOptions resolves opts over the defaults.
func NewPubOptions(opts ...PubOption) PubOptions {
	var o PubOptions
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// Validate returns ErrInvalidHeader unless every key is made of letters,
// digits, "-", "_" and "." without the reserved prefix "Nats-", and every value
// and the message ID is free of line breaks and surrounding white space.
// Drivers call it before publishing.
func (o PubOptions) Validate() error {
	badValue := func(v string) bool { return strings.ContainsAny(v, "\r\n") || strings.TrimSpace(v) != v }
	for k, v := range o.Header {
		badKey := k == "" || strings.HasPrefix(strings.ToLower(k), "nats-") || strings.ContainsFunc(k, func(r rune) bool {
			return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' && r != '.'
		})
		if badKey || badValue(v) {
			return fmt.Errorf("%w: %q", ErrInvalidHeader, k)
		}
	}
	if badValue(o.MsgID) {
		return fmt.Errorf("%w: message ID", ErrInvalidHeader)
	}
	return nil
}

// SubOptions is the resolved form of SubOption, for drivers.
type SubOptions struct {
	Queue string
}

// SubOption customizes Subscribe.
type SubOption func(*SubOptions)

// WithQueue joins a queue group: each message goes to one member of the group.
func WithQueue(group string) SubOption {
	return func(o *SubOptions) { o.Queue = group }
}

// NewSubOptions resolves opts over the defaults.
func NewSubOptions(opts ...SubOption) SubOptions {
	var o SubOptions
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// ConsumeOptions is the resolved form of ConsumeOption, for drivers.
type ConsumeOptions struct {
	MaxDeliver    int
	AckWait       time.Duration
	Concurrency   int
	FilterSubject string // empty: everything in the stream
}

// ConsumeOption customizes Consume.
type ConsumeOption func(*ConsumeOptions)

// WithMaxDeliver caps delivery attempts, after which the message is given up
// for this consumer. The default, 0, retries without limit.
func WithMaxDeliver(n int) ConsumeOption {
	return func(o *ConsumeOptions) { o.MaxDeliver = max(n, 0) }
}

// WithAckWait bounds one handler call. The default is 30 seconds.
func WithAckWait(d time.Duration) ConsumeOption {
	return func(o *ConsumeOptions) {
		if d > 0 {
			o.AckWait = d
		}
	}
}

// WithConcurrency sets how many handler calls this Consume may run at once.
// The default, 1, keeps stream order except for redeliveries.
func WithConcurrency(n int) ConsumeOption {
	return func(o *ConsumeOptions) { o.Concurrency = max(n, 1) }
}

// WithFilterSubject delivers only messages whose subject matches, wildcards
// allowed. The filter belongs to the durable name, so all its consumers must
// pass the same one; a later Consume with another filter replaces it.
func WithFilterSubject(subject string) ConsumeOption {
	return func(o *ConsumeOptions) { o.FilterSubject = subject }
}

// NewConsumeOptions resolves opts over the defaults.
func NewConsumeOptions(opts ...ConsumeOption) ConsumeOptions {
	o := ConsumeOptions{AckWait: 30 * time.Second, Concurrency: 1}
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

// Bus is implemented by every bus driver and is safe for concurrent use.
type Bus interface {
	// Publish sends a plain message to current subscribers. Streams that cover
	// the subject capture it too, but without confirmation.
	Publish(ctx context.Context, subject string, data []byte, opts ...PubOption) error
	// Subscribe registers h. Once it returns, messages published afterwards
	// through the same server are delivered. In a cluster of several bus
	// servers the others learn of the subscription a few milliseconds later, so
	// a publisher that must not miss a fresh subscriber uses Request and
	// retries on ErrNoResponders.
	Subscribe(subject string, h Handler, opts ...SubOption) (Subscription, error)
	// Request publishes and waits for the first answer until ctx ends, in which
	// case the error matches ctx.Err(). The subject must not be captured by a
	// stream: keep request subjects and stream subjects in separate namespaces.
	Request(ctx context.Context, subject string, data []byte, opts ...PubOption) (*Msg, error)
	// EnsureStream creates the stream or updates it to cfg. It is idempotent and
	// may run on several nodes at once. Streams must not overlap in subjects.
	EnsureStream(ctx context.Context, cfg StreamConfig) error
	// PublishDurable returns once a stream has stored the message. Current plain
	// subscribers of the subject receive it as well.
	PublishDurable(ctx context.Context, subject string, data []byte, opts ...PubOption) error
	// Consume delivers the stream, or the part WithFilterSubject selects, to h, starting with the oldest retained message
	// when the durable name is new. Consumers sharing a durable name, on any
	// node, share the messages. ctx only bounds the setup; stop with
	// Unsubscribe. Stream and durable names must not contain ".", "*", ">",
	// or whitespace.
	Consume(ctx context.Context, stream, durable string, h DurableHandler, opts ...ConsumeOption) (Subscription, error)
	// Ping checks that the bus is usable.
	Ping(ctx context.Context) error
	// Close ends all subscriptions and waits for running handlers, so it must
	// not be called from one.
	Close() error
}

// Env is what drivers get besides their config.
type Env = driver.Env

// Factory opens a Bus.
type Factory func(ctx context.Context, cfg config.Bus, env Env) (Bus, error)

var registry = driver.NewRegistry[config.Bus, Bus]("bus")

// Register makes a driver available to Open. It panics on a duplicate name.
func Register(name string, f Factory) { registry.Register(name, driver.Factory[config.Bus, Bus](f)) }

// Open opens the driver named by cfg.Driver.
func Open(ctx context.Context, cfg config.Bus, env Env) (Bus, error) {
	return registry.Open(ctx, cfg.Driver, cfg, env)
}
