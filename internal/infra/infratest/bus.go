package infratest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
)

// Bus is a fake bus.Bus with NATS semantics. Everything lives in memory, and
// failed durable messages are retried after milliseconds instead of seconds.
type Bus struct {
	mu      sync.Mutex
	closed  bool
	subs    []*subscription
	rr      map[string]int // round-robin position per queue group
	streams map[string]*stream
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

var _ bus.Bus = (*Bus)(nil)

// NewBus returns a fake bus without streams.
func NewBus() *Bus {
	ctx, cancel := context.WithCancel(context.Background())
	return &Bus{rr: map[string]int{}, streams: map[string]*stream{}, ctx: ctx, cancel: cancel}
}

// subscription is a plain subscriber; its goroutine drains queue in order.
type subscription struct {
	b       *Bus
	pattern string
	group   string
	queue   []*bus.Msg    // guarded by b.mu
	wake    chan struct{} // capacity 1
	ctx     context.Context
	cancel  context.CancelFunc
}

// Unsubscribe implements bus.Subscription.
func (s *subscription) Unsubscribe() error {
	s.cancel()
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	s.b.subs = slices.DeleteFunc(s.b.subs, func(o *subscription) bool { return o == s })
	return nil
}

func (s *subscription) run(h bus.Handler) {
	defer s.b.wg.Done()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.wake:
		}
		for s.ctx.Err() == nil {
			s.b.mu.Lock()
			if len(s.queue) == 0 {
				s.b.mu.Unlock()
				break
			}
			m := s.queue[0]
			s.queue = s.queue[1:]
			s.b.mu.Unlock()
			h(m)
		}
	}
}

// Subscribe implements bus.Bus.
func (b *Bus) Subscribe(subject string, h bus.Handler, opts ...bus.SubOption) (bus.Subscription, error) {
	if err := checkSubject(subject, true); err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, bus.ErrClosed
	}
	s := &subscription{b: b, pattern: subject, group: bus.NewSubOptions(opts...).Queue, wake: make(chan struct{}, 1)}
	s.ctx, s.cancel = context.WithCancel(b.ctx)
	b.subs = append(b.subs, s)
	b.wg.Add(1)
	go s.run(h)
	return s, nil
}

// deliver queues the message for plain subscribers and returns how many got
// it. Callers hold mu.
func (b *Bus) deliver(subject string, header map[string]string, data []byte, respond func([]byte) error) int {
	var targets []*subscription
	groups := map[string][]*subscription{}
	for _, s := range b.subs {
		switch {
		case !matches(s.pattern, subject):
		case s.group == "":
			targets = append(targets, s)
		default:
			groups[s.group] = append(groups[s.group], s)
		}
	}
	for g, members := range groups {
		targets = append(targets, members[b.rr[g]%len(members)])
		b.rr[g]++
	}
	for _, s := range targets {
		s.queue = append(s.queue, bus.NewMsg(subject, maps.Clone(header), bytes.Clone(data), respond))
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
	return len(targets)
}

// begin validates a publish and takes mu, which the caller releases if err is
// nil.
func (b *Bus) begin(ctx context.Context, subject string, o bus.PubOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := o.Validate(); err != nil {
		return err
	}
	if err := checkSubject(subject, false); err != nil {
		return err
	}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return bus.ErrClosed
	}
	return nil
}

// Publish implements bus.Bus.
func (b *Bus) Publish(ctx context.Context, subject string, data []byte, opts ...bus.PubOption) error {
	o := bus.NewPubOptions(opts...)
	if err := b.begin(ctx, subject, o); err != nil {
		return err
	}
	defer b.mu.Unlock()
	b.capture(subject, o.Header, data, "")
	b.deliver(subject, o.Header, data, nil)
	return nil
}

// Request implements bus.Bus.
func (b *Bus) Request(ctx context.Context, subject string, data []byte, opts ...bus.PubOption) (*bus.Msg, error) {
	o := bus.NewPubOptions(opts...)
	if err := b.begin(ctx, subject, o); err != nil {
		return nil, err
	}
	reply := make(chan []byte, 1)
	n := b.deliver(subject, o.Header, data, func(d []byte) error {
		select {
		case reply <- bytes.Clone(d):
		default: // a later answer, ignored
		}
		return nil
	})
	b.mu.Unlock()
	if n == 0 {
		return nil, bus.ErrNoResponders
	}
	select {
	case d := <-reply:
		return bus.NewMsg("_INBOX.fake", nil, d, nil), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-b.ctx.Done():
		return nil, bus.ErrClosed
	}
}

type stored struct {
	subject string
	header  map[string]string
	data    []byte
	at      time.Time
	dropped bool // evicted by a stream limit
}

type stream struct {
	cfg      bus.StreamConfig
	msgs     []*stored
	bytes    int64
	durables map[string]*durable
	ids      map[string]time.Time // when each message ID was stored
}

// duplicate reports whether id was stored within the duplicate window and
// remembers it otherwise. Callers hold mu.
func (s *stream) duplicate(id string) bool {
	if id == "" {
		return false
	}
	maps.DeleteFunc(s.ids, func(_ string, at time.Time) bool { return time.Since(at) >= s.cfg.DedupWindow() })
	if _, ok := s.ids[id]; ok {
		return true
	}
	s.ids[id] = time.Now()
	return false
}

// trim enforces the stream limits. Callers hold mu.
func (s *stream) trim() {
	for len(s.msgs) > 0 {
		m := s.msgs[0]
		tooOld := s.cfg.MaxAge > 0 && time.Since(m.at) > s.cfg.MaxAge
		tooBig := s.cfg.MaxBytes > 0 && s.bytes > s.cfg.MaxBytes
		if !tooOld && !tooBig {
			return
		}
		m.dropped = true
		s.bytes -= int64(len(m.data))
		s.msgs = s.msgs[1:]
	}
}

type delivery struct {
	msg       *stored
	attempts  int
	notBefore time.Time
}

// durable is the position of one durable name, shared by all its consumers.
type durable struct {
	filter  string // empty: everything
	pending []*delivery
	changed chan struct{} // closed and replaced when pending grows
}

func (d *durable) wants(m *stored) bool { return d.filter == "" || matches(d.filter, m.subject) }

func (d *durable) add(items ...*delivery) {
	d.pending = append(d.pending, items...)
	close(d.changed)
	d.changed = make(chan struct{})
}

// take removes the first due delivery. Without one it returns how long until
// the next is due, or a negative duration when nothing is pending.
func (d *durable) take() (*delivery, time.Duration) {
	d.pending = slices.DeleteFunc(d.pending, func(p *delivery) bool { return p.msg.dropped || !d.wants(p.msg) })
	wait := time.Duration(-1)
	for i, p := range d.pending {
		until := time.Until(p.notBefore)
		if until <= 0 {
			d.pending = slices.Delete(d.pending, i, i+1)
			return p, 0
		}
		if wait < 0 || until < wait {
			wait = until
		}
	}
	return nil, wait
}

// EnsureStream implements bus.Bus.
func (b *Bus) EnsureStream(ctx context.Context, cfg bus.StreamConfig) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := checkName(cfg.Name); err != nil {
		return err
	}
	if len(cfg.Subjects) == 0 {
		return errors.New("infratest: a stream needs subjects")
	}
	for _, s := range cfg.Subjects {
		if err := checkSubject(s, true); err != nil {
			return err
		}
	}
	cfg.Subjects = slices.Clone(cfg.Subjects)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return bus.ErrClosed
	}
	for name, other := range b.streams {
		if name == cfg.Name {
			continue
		}
		for _, x := range other.cfg.Subjects {
			for _, y := range cfg.Subjects {
				if overlap(x, y) {
					return fmt.Errorf("infratest: subject %q overlaps %q of stream %q", y, x, name)
				}
			}
		}
	}
	if s, ok := b.streams[cfg.Name]; ok {
		s.cfg = cfg
		s.trim()
		return nil
	}
	b.streams[cfg.Name] = &stream{cfg: cfg, durables: map[string]*durable{}, ids: map[string]time.Time{}}
	return nil
}

// capture stores the message in the stream covering subject, unless id is a
// duplicate there, and reports whether there is such a stream. Callers hold mu.
func (b *Bus) capture(subject string, header map[string]string, data []byte, id string) bool {
	for _, s := range b.streams {
		if !slices.ContainsFunc(s.cfg.Subjects, func(p string) bool { return matches(p, subject) }) {
			continue
		}
		if s.duplicate(id) {
			return true
		}
		m := &stored{subject: subject, header: maps.Clone(header), data: bytes.Clone(data), at: time.Now()}
		s.msgs = append(s.msgs, m)
		s.bytes += int64(len(data))
		s.trim()
		for _, d := range s.durables {
			if d.wants(m) {
				d.add(&delivery{msg: m})
			}
		}
		return true
	}
	return false
}

// PublishDurable implements bus.Bus.
func (b *Bus) PublishDurable(ctx context.Context, subject string, data []byte, opts ...bus.PubOption) error {
	o := bus.NewPubOptions(opts...)
	if err := b.begin(ctx, subject, o); err != nil {
		return err
	}
	defer b.mu.Unlock()
	if !b.capture(subject, o.Header, data, o.MsgID) {
		return fmt.Errorf("%w for subject %q", bus.ErrNoStream, subject)
	}
	b.deliver(subject, o.Header, data, nil)
	return nil
}

type consumer struct{ cancel context.CancelFunc }

// Unsubscribe implements bus.Subscription.
func (c consumer) Unsubscribe() error { c.cancel(); return nil }

// Consume implements bus.Bus.
func (b *Bus) Consume(ctx context.Context, streamName, durableName string, h bus.DurableHandler, opts ...bus.ConsumeOption) (bus.Subscription, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := checkName(durableName); err != nil {
		return nil, err
	}
	o := bus.NewConsumeOptions(opts...)
	if o.FilterSubject != "" {
		if err := checkSubject(o.FilterSubject, true); err != nil {
			return nil, err
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, bus.ErrClosed
	}
	s, ok := b.streams[streamName]
	if !ok {
		return nil, fmt.Errorf("%w: %q", bus.ErrNoStream, streamName)
	}
	d, ok := s.durables[durableName]
	if !ok {
		d = &durable{changed: make(chan struct{})}
		for _, m := range s.msgs {
			d.pending = append(d.pending, &delivery{msg: m})
		}
		s.durables[durableName] = d
	}
	d.filter = o.FilterSubject
	cctx, cancel := context.WithCancel(b.ctx)
	for range o.Concurrency {
		b.wg.Add(1)
		go b.consume(cctx, s, d, h, o)
	}
	return consumer{cancel}, nil
}

func (b *Bus) consume(ctx context.Context, s *stream, d *durable, h bus.DurableHandler, o bus.ConsumeOptions) {
	defer b.wg.Done()
	for ctx.Err() == nil {
		b.mu.Lock()
		s.trim()
		item, wait := d.take()
		changed := d.changed
		b.mu.Unlock()

		if item == nil {
			var due <-chan time.Time
			if wait >= 0 {
				due = time.After(wait)
			}
			select {
			case <-ctx.Done():
			case <-changed:
			case <-due:
			}
			continue
		}

		hctx, cancel := context.WithTimeout(ctx, o.AckWait)
		err := h(hctx, bus.NewMsg(item.msg.subject, maps.Clone(item.msg.header), bytes.Clone(item.msg.data), nil))
		cancel()
		item.attempts++
		if err == nil || o.MaxDeliver > 0 && item.attempts >= o.MaxDeliver {
			continue
		}
		item.notBefore = time.Now().Add(min(time.Millisecond<<min(item.attempts, 10), 200*time.Millisecond))
		b.mu.Lock()
		d.add(item)
		b.mu.Unlock()
	}
}

// Ping implements bus.Bus.
func (b *Bus) Ping(context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return bus.ErrClosed
	}
	return nil
}

// Close implements bus.Bus.
func (b *Bus) Close() error {
	b.mu.Lock()
	b.closed = true
	b.subs = nil
	b.mu.Unlock()
	b.cancel()
	b.wg.Wait()
	return nil
}

func checkSubject(s string, wildcards bool) error {
	tokens := strings.Split(s, ".")
	for i, t := range tokens {
		wild := t == "*" || t == ">" && i == len(tokens)-1
		if t == "" || strings.ContainsAny(t, " \t\r\n") || !wild && strings.ContainsAny(t, "*>") || wild && !wildcards {
			return fmt.Errorf("infratest: invalid subject %q", s)
		}
	}
	return nil
}

func checkName(s string) error {
	if s == "" || strings.ContainsAny(s, ".*> \t\r\n") {
		return fmt.Errorf("infratest: invalid stream or durable name %q", s)
	}
	return nil
}

// matches reports whether the literal subject is covered by pattern.
func matches(pattern, subject string) bool { return overlap(pattern, subject) }

// overlap reports whether some subject is covered by both patterns.
func overlap(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(x), len(y)) {
		if x[i] == ">" || y[i] == ">" {
			return true
		}
		if x[i] != y[i] && x[i] != "*" && y[i] != "*" {
			return false
		}
	}
	return len(x) == len(y)
}
