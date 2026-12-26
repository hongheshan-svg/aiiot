package natsbus

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
)

const (
	// noStreamCheck is how long PublishDurable waits for the acknowledgement
	// before asking whether any stream captures the subject at all.
	noStreamCheck = time.Second

	// Redelivery backoff after a handler error: doubles from the minimum.
	minBackoff = 200 * time.Millisecond
	maxBackoff = 30 * time.Second

	// The server waits this much longer than the handler's deadline before it
	// redelivers, so that the failure of a handler that honours its context
	// arrives first and is redelivered with backoff, only once.
	minAckGrace = 500 * time.Millisecond

	// A pull that hears nothing for two heartbeats, for example because the
	// server restarted, is replaced.
	pullHeartbeat = 2 * time.Second
	// Backoff of a consumer whose pull failed.
	minPullRetry = 100 * time.Millisecond
	maxPullRetry = 2 * time.Second

	ackTimeout   = 5 * time.Second
	setupTimeout = 5 * time.Second
)

// EnsureStream implements bus.Bus.
func (b *Bus) EnsureStream(ctx context.Context, cfg bus.StreamConfig) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.isClosing() {
		return bus.ErrClosed
	}
	if err := checkName(cfg.Name); err != nil {
		return err
	}
	if len(cfg.Subjects) == 0 {
		return fmt.Errorf("natsbus: stream %q has no subjects", cfg.Name)
	}
	for _, s := range cfg.Subjects {
		if err := checkSubject(s, true); err != nil {
			return err
		}
	}
	sc := jetstream.StreamConfig{
		Name:       cfg.Name,
		Subjects:   cfg.Subjects,
		Retention:  jetstream.LimitsPolicy,
		Discard:    jetstream.DiscardOld,
		Storage:    jetstream.FileStorage,
		MaxAge:     cfg.MaxAge,
		MaxBytes:   -1,
		Duplicates: cfg.DedupWindow(),
		Replicas:   b.replicas,
	}
	if cfg.MaxBytes > 0 {
		sc.MaxBytes = cfg.MaxBytes
	}
	var err error
	// Another node creating the stream at the same moment with a different
	// config makes the create fail; the next round updates it.
	for range 3 {
		if _, err = b.js.CreateOrUpdateStream(ctx, sc); !errors.Is(err, jetstream.ErrStreamNameAlreadyInUse) {
			break
		}
	}
	if err != nil {
		return b.mapErr(fmt.Errorf("ensure stream %q: %w", cfg.Name, err))
	}
	return nil
}

// PublishDurable implements bus.Bus.
func (b *Bus) PublishDurable(ctx context.Context, subject string, data []byte, opts ...bus.PubOption) error {
	o := bus.NewPubOptions(opts...)
	m, err := b.message(ctx, subject, data, o)
	if err != nil {
		return err
	}
	if m.Header == nil {
		m.Header = nats.Header{}
	}
	m.Header[durableHeader] = []string{"1"}
	var popts []jetstream.PublishOpt
	if o.MsgID != "" {
		popts = append(popts, jetstream.WithMsgID(o.MsgID))
	}

	// With plain subscribers on the subject but no stream, the server does not
	// report "no responders" and no acknowledgement ever comes.
	check := noStreamCheck
	if d, ok := ctx.Deadline(); ok {
		check = min(check, time.Until(d)/2)
	}
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var noStream atomic.Bool
	timer := time.AfterFunc(check, func() {
		if b.noStreamFor(pctx, subject) {
			noStream.Store(true)
			cancel()
		}
	})
	defer timer.Stop()

	_, err = b.js.PublishMsg(pctx, m, popts...)
	switch {
	case err == nil:
		return nil
	case noStream.Load() || errors.Is(err, jetstream.ErrNoStreamResponse):
		return fmt.Errorf("%w for subject %q", bus.ErrNoStream, subject)
	default:
		return b.mapErr(err)
	}
}

// noStreamFor reports whether the server says that no stream captures subject.
func (b *Bus) noStreamFor(ctx context.Context, subject string) bool {
	ctx, cancel := context.WithTimeout(ctx, noStreamCheck)
	defer cancel()
	_, err := b.js.StreamNameBySubject(ctx, subject)
	return errors.Is(err, jetstream.ErrStreamNotFound)
}

// consumer is one Consume: several workers that each pull one message at a
// time, so that no message waits, with its ack wait running, behind another.
type consumer struct {
	b      *Bus
	stream string
	cfg    jetstream.ConsumerConfig
	h      bus.DurableHandler
	o      bus.ConsumeOptions
	ctx    context.Context
	cancel context.CancelFunc

	mu    sync.Mutex
	pulls map[*pull]struct{} // open, or being withdrawn
}

// Unsubscribe implements bus.Subscription. It withdraws the open pulls itself
// instead of leaving that to the workers, so that it does not wait for them and
// may be called from a handler.
func (c *consumer) Unsubscribe() error {
	c.mu.Lock()
	c.cancel() // under the lock: no pull is added after the snapshot
	open := slices.Collect(maps.Keys(c.pulls))
	c.mu.Unlock()
	var wg sync.WaitGroup
	for _, p := range open {
		wg.Go(p.withdraw)
	}
	wg.Wait()
	return nil
}

// Consume implements bus.Bus.
func (b *Bus) Consume(ctx context.Context, stream, durable string, h bus.DurableHandler, opts ...bus.ConsumeOption) (bus.Subscription, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if b.isClosing() {
		return nil, bus.ErrClosed
	}
	if err := errors.Join(checkName(stream), checkName(durable)); err != nil {
		return nil, err
	}
	o := bus.NewConsumeOptions(opts...)
	if o.FilterSubject != "" {
		if err := checkSubject(o.FilterSubject, true); err != nil {
			return nil, err
		}
	}
	cfg := jetstream.ConsumerConfig{
		Durable:       durable,
		DeliverPolicy: jetstream.DeliverAllPolicy,
		AckPolicy:     jetstream.AckExplicitPolicy,
		AckWait:       o.AckWait + max(o.AckWait/10, minAckGrace),
		MaxDeliver:    -1,
		FilterSubject: o.FilterSubject,
		// Unlimited: messages waiting for redelivery must not stall the others.
		MaxAckPending: -1,
	}
	if o.MaxDeliver > 0 {
		cfg.MaxDeliver = o.MaxDeliver
	}
	_, err := b.js.CreateOrUpdateConsumer(ctx, stream, cfg)
	switch {
	case errors.Is(err, jetstream.ErrStreamNotFound):
		return nil, fmt.Errorf("%w: %q", bus.ErrNoStream, stream)
	case err != nil:
		return nil, b.mapErr(fmt.Errorf("consume %q as %q: %w", stream, durable, err))
	}

	c := &consumer{b: b, stream: stream, cfg: cfg, h: h, o: o, pulls: map[*pull]struct{}{}}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closing {
		return nil, bus.ErrClosed
	}
	c.ctx, c.cancel = context.WithCancel(b.ctx)
	b.running.Add(o.Concurrency)
	for range o.Concurrency {
		go c.work()
	}
	return c, nil
}

// work pulls and handles messages until the consumer stops. Pull failures, as
// during an outage, are retried for ever.
func (c *consumer) work() {
	defer c.b.running.Done()
	log := c.b.log.With("stream", c.stream, "durable", c.cfg.Durable)
	retry := time.Duration(0)
	for c.ctx.Err() == nil {
		msg, err := c.pull()
		if msg != nil {
			c.handle(msg)
		}
		if c.ctx.Err() != nil {
			return
		}
		if err == nil {
			if retry > 0 {
				log.Info("bus consumer resumed")
				retry = 0
			}
			continue
		}
		if retry == 0 {
			log.Warn("bus consumer cannot pull, retrying", "error", err)
			retry = minPullRetry
		} else {
			log.Debug("bus consumer cannot pull, retrying", "error", err)
			retry = min(2*retry, maxPullRetry)
		}
		select {
		case <-c.ctx.Done():
			return
		case <-time.After(retry):
		}
		c.restore()
	}
}

// pull waits for one message. It returns neither a message nor an error when
// the request expired or the consumer is stopping.
func (c *consumer) pull() (*nats.Msg, error) {
	if !c.b.nc.IsConnected() {
		return nil, nats.ErrDisconnected
	}
	p, err := newPull(c.b.nc, c.b.log.With("stream", c.stream, "durable", c.cfg.Durable))
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.ctx.Err() != nil {
		c.mu.Unlock()
		p.close()
		return nil, nil
	}
	c.pulls[p] = struct{}{}
	c.mu.Unlock()
	// Removed only after it is withdrawn: Unsubscribe waits for those listed.
	defer func() {
		c.mu.Lock()
		delete(c.pulls, p)
		c.mu.Unlock()
	}()

	if err := p.request(c.stream, c.cfg.Durable); err != nil {
		p.close()
		return nil, err
	}
	msg, done, err := p.wait(c.ctx)
	if done {
		p.close()
	} else {
		p.withdraw()
	}
	return msg, err
}

// restore recreates a durable consumer the server no longer has, for example
// after its data was lost. It then starts from the oldest retained message.
func (c *consumer) restore() {
	ctx, cancel := context.WithTimeout(c.ctx, setupTimeout)
	defer cancel()
	if _, err := c.b.js.Consumer(ctx, c.stream, c.cfg.Durable); errors.Is(err, jetstream.ErrConsumerNotFound) {
		_, _ = c.b.js.CreateConsumer(ctx, c.stream, c.cfg) // a failure shows at the next pull
	}
}

func (c *consumer) handle(msg *nats.Msg) {
	log := c.b.log.With("stream", c.stream, "durable", c.cfg.Durable, "subject", msg.Subject)
	// Acknowledgements must still get through while the consumer is stopping.
	var err error
	if c.ctx.Err() != nil {
		err = c.reply(msg, nakBody) // arrived while unsubscribing: hand it back
	} else {
		ctx, cancel := context.WithTimeout(c.ctx, c.o.AckWait)
		herr := c.h(ctx, bus.NewMsg(msg.Subject, header(msg.Header), msg.Data, nil))
		cancel()
		switch {
		case herr == nil:
			// Waiting for the confirmation keeps the position across a restart.
			actx, cancel := context.WithTimeout(context.Background(), ackTimeout)
			_, err = c.b.nc.RequestWithContext(actx, msg.Reply, []byte(ackBody))
			cancel()
		case c.ctx.Err() != nil:
			err = c.reply(msg, nakBody) // cut short by the shutdown: redeliver at once
		default:
			delivered := uint64(1)
			if meta, merr := msg.Metadata(); merr == nil {
				delivered = meta.NumDelivered
			}
			if c.o.MaxDeliver > 0 && delivered >= uint64(c.o.MaxDeliver) {
				log.Warn("bus message given up", "attempts", delivered, "error", herr)
				err = c.reply(msg, termBody)
			} else {
				log.Debug("bus handler failed", "attempts", delivered, "error", herr)
				err = c.reply(msg, fmt.Sprintf(`%s {"delay": %d}`, nakBody, backoff(delivered).Nanoseconds()))
			}
		}
	}
	if err != nil {
		log.Warn("bus acknowledgement failed, the message will be redelivered", "error", err)
	}
}

// reply answers a delivery without waiting for the server.
func (c *consumer) reply(msg *nats.Msg, body string) error {
	return c.b.nc.Publish(msg.Reply, []byte(body))
}

// backoff is the delay before the attempt after the given one.
func backoff(delivered uint64) time.Duration {
	return min(minBackoff<<min(max(delivered, 1)-1, 16), maxBackoff)
}
