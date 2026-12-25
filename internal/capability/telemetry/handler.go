package telemetry

import (
	"context"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

// logInterval is how often a session logs what it loses.
const logInterval = time.Minute

// pendingReport is a core.PropertyReport with the device it is about.
type pendingReport struct {
	device core.DeviceRef
	// model is set for the connected device, whose product the session has.
	model    *core.ThingModel
	values   core.PropertyReport
	received time.Time
}

func size(r core.PropertyReport) int { return len(r.Values) + len(r.Quality) }

// handler buffers the reports of one session. Handle only appends; a goroutine
// of its own does the rest.
type handler struct {
	c *Capability
	s capability.Session
	// base has the tenant of the session and outlives it: what has arrived is
	// written even when the connection ends.
	base context.Context

	mu      sync.Mutex
	pending []pendingReport
	queued  int // values in pending
	running bool
	closed  bool

	wake, full chan struct{} // capacity 1
	stop       chan struct{}
	done       sync.WaitGroup

	rules *telemetry.RuleCache // used by the goroutine only

	logMu  sync.Mutex
	logged time.Time
}

// Handle implements capability.Handler.
func (h *handler) Handle(_ context.Context, m core.Message) {
	r, ok := m.(core.PropertyReport)
	if !ok || size(r) == 0 {
		return
	}
	in := pendingReport{device: h.s.Device(), values: r, received: time.Now()}
	if r.Sub != "" {
		// The runtime has counted a report of an unknown address already.
		if in.device, ok = h.s.Sub(r.Sub); !ok {
			return
		}
	} else if p := h.s.Product(); p != nil {
		in.model = &p.Model
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	if h.queued+size(r) > h.c.opts.MaxBuffered {
		h.c.metrics.dropped.WithLabelValues(dropOverflow).Add(float64(size(r)))
		h.warn("dropping values: the store does not keep up", nil)
		return
	}
	h.pending = append(h.pending, in)
	h.queued += size(r)
	if !h.running {
		h.running = true
		h.done.Go(h.run)
	}
	signal(h.wake)
	if h.queued >= h.c.opts.BatchSize {
		signal(h.full)
	}
}

func signal(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// Close implements capability.Handler. It writes what waits.
func (h *handler) Close() {
	h.mu.Lock()
	if !h.closed {
		h.closed = true
		close(h.stop)
	}
	h.mu.Unlock()
	h.done.Wait()
}

func (h *handler) run() {
	for {
		select {
		case <-h.wake:
		case <-h.stop:
			h.flush()
			return
		}
		// Let a batch gather.
		wait := time.NewTimer(h.c.opts.FlushInterval)
		select {
		case <-wait.C:
		case <-h.full:
		case <-h.stop:
			wait.Stop()
			h.flush()
			return
		}
		wait.Stop()
		h.flush()
	}
}

// warn logs a failure now and then.
func (h *handler) warn(msg string, err error) {
	h.logMu.Lock()
	defer h.logMu.Unlock()
	if time.Since(h.logged) < logInterval {
		return
	}
	h.logged = time.Now()
	var attrs []any
	if err != nil {
		attrs = append(attrs, slog.Any("error", err))
	}
	h.s.Log().Warn("telemetry: "+msg+"; more may follow unlogged", attrs...)
}

// batch is what one flush records, by device in the order of first appearance.
type batch struct {
	samples []tsdb.Sample
	devices []core.DeviceRef
	current map[uuid.UUID][]telemetry.Current
}

func (h *handler) flush() {
	h.mu.Lock()
	reports := h.pending
	h.pending, h.queued = nil, 0
	h.mu.Unlock()
	if len(reports) == 0 {
		return
	}
	defer func() {
		if v := recover(); v != nil {
			h.s.Log().Error("telemetry: panic while recording", "panic", v, "stack", string(debug.Stack()))
		}
	}()
	ctx, cancel := context.WithTimeout(h.base, h.c.opts.StoreTimeout)
	defer cancel()

	b := batch{current: map[uuid.UUID][]telemetry.Current{}}
	for _, r := range reports {
		h.collect(ctx, r, &b)
	}
	if len(b.samples) > 0 {
		if err := h.c.tsdb.Write(ctx, b.samples); err != nil {
			h.c.metrics.dropped.WithLabelValues(dropStore).Add(float64(len(b.samples)))
			h.warn("could not write the samples", err)
		} else {
			h.c.metrics.written.Add(float64(len(b.samples)))
		}
	}
	for _, d := range b.devices {
		changes, err := telemetry.Record(ctx, h.c.store, h.rules, d, b.current[d.DeviceID])
		h.c.metrics.alarms.WithLabelValues(raised).Add(float64(changes.Raised))
		h.c.metrics.alarms.WithLabelValues(cleared).Add(float64(changes.Cleared))
		if err != nil {
			h.warn("could not update the latest values and alarms", err)
		}
	}
}

// collect adds what there is to keep of a report to the batch.
func (h *handler) collect(ctx context.Context, r pendingReport, b *batch) {
	model := r.model
	if model == nil {
		m, err := h.c.model(ctx, r.device.ProductID)
		if err != nil {
			h.c.metrics.dropped.WithLabelValues(dropStore).Add(float64(size(r.values)))
			h.warn("could not read a thing model", err)
			return
		}
		model = &m
	}
	n := telemetry.Normalize(*model, r.device.DeviceID, r.values, r.received)
	for reason, count := range map[string]int{dropUndeclared: n.Undeclared, dropInvalid: n.Invalid, dropFuture: n.Future} {
		if count > 0 {
			h.c.metrics.dropped.WithLabelValues(reason).Add(float64(count))
		}
	}
	if n.ClockAdjusted {
		h.c.metrics.clock.Inc()
	}
	b.samples = append(b.samples, n.Samples...)
	if len(n.Current) == 0 {
		return
	}
	id := r.device.DeviceID
	if _, ok := b.current[id]; !ok {
		b.devices = append(b.devices, r.device)
	}
	b.current[id] = append(b.current[id], n.Current...)
}
