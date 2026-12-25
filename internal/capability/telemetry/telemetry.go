// Package telemetry is the capability that records what devices measure. It
// takes core.PropertyReport, from the connected device and from the devices
// behind it, buffers them per session and hands them to package
// internal/telemetry, which decides what is kept. It knows nothing about the
// protocol or the kind of device. Importing it registers "telemetry".
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

// Name is what products list to get this capability.
const Name = "telemetry"

// Options tune the capability; zero fields take the defaults.
type Options struct {
	// FlushInterval is the longest a value waits to be written.
	FlushInterval time.Duration
	// BatchSize is how many waiting values are written without further wait.
	BatchSize int
	// MaxBuffered bounds the values that wait in one session; more are dropped.
	MaxBuffered int
	// StoreTimeout bounds the writing of one batch, and what Close waits for.
	StoreTimeout time.Duration
	// ModelMaxAge is how old the thing model of a device behind the connected
	// one may get.
	ModelMaxAge time.Duration
	// RuleMaxAge is how old the alarm rules of a session may get.
	RuleMaxAge time.Duration
}

func (o Options) withDefaults() Options {
	def := func(p *time.Duration, v time.Duration) {
		if *p <= 0 {
			*p = v
		}
	}
	def(&o.FlushInterval, 500*time.Millisecond)
	def(&o.StoreTimeout, 5*time.Second)
	def(&o.ModelMaxAge, time.Minute)
	def(&o.RuleMaxAge, 30*time.Second)
	if o.BatchSize <= 0 {
		o.BatchSize = 500
	}
	if o.MaxBuffered <= 0 {
		o.MaxBuffered = 8192
	}
	return o
}

// Deps are the parts of the capability. Metrics is required. Store and TSDB are
// only used by attached sessions: a node may be built without them, as
// infra.Infra allows in tests.
type Deps struct {
	Store   *store.Store
	TSDB    tsdb.Store
	Metrics prometheus.Registerer
	Options Options
}

func init() {
	capability.Register(Name, func(env capability.Env) (capability.Capability, error) {
		return New(Deps{Store: env.Infra.Store, TSDB: env.Infra.TSDB, Metrics: env.Metrics})
	})
}

// Capability implements capability.Capability.
type Capability struct {
	store   *store.Store
	tsdb    tsdb.Store
	opts    Options
	metrics metrics

	mu     sync.Mutex
	models map[uuid.UUID]cachedModel // by product
}

var _ capability.Capability = (*Capability)(nil)

// New builds the capability.
func New(d Deps) (*Capability, error) {
	if d.Metrics == nil {
		return nil, errors.New("telemetry: Metrics is required")
	}
	m, err := newMetrics(d.Metrics)
	if err != nil {
		return nil, fmt.Errorf("telemetry: metrics: %w", err)
	}
	return &Capability{store: d.Store, tsdb: d.TSDB, opts: d.Options.withDefaults(), metrics: m,
		models: map[uuid.UUID]cachedModel{}}, nil
}

// Name implements capability.Capability.
func (c *Capability) Name() string { return Name }

// Attach implements capability.Capability. Nothing is started until the device
// reports something.
func (c *Capability) Attach(ctx context.Context, s capability.Session) (capability.Handler, error) {
	return &handler{c: c, s: s, base: context.WithoutCancel(ctx),
		wake: make(chan struct{}, 1), full: make(chan struct{}, 1), stop: make(chan struct{}),
		rules: telemetry.NewRuleCache(c.store, c.opts.RuleMaxAge)}, nil
}

type cachedModel struct {
	model  core.ThingModel
	loaded time.Time
}

// model returns the thing model of a product, at most ModelMaxAge old. When it
// cannot be read again, an older one is better than none.
func (c *Capability) model(ctx context.Context, product uuid.UUID) (core.ThingModel, error) {
	c.mu.Lock()
	old, ok := c.models[product]
	c.mu.Unlock()
	if ok && time.Since(old.loaded) < c.opts.ModelMaxAge {
		return old.model, nil
	}
	m, err := telemetry.Model(ctx, c.store, product)
	if err != nil {
		if ok {
			return old.model, nil
		}
		return core.ThingModel{}, err
	}
	c.mu.Lock()
	c.models[product] = cachedModel{m, time.Now()}
	c.mu.Unlock()
	return m, nil
}

// The changes of alarms; metric labels.
const (
	raised  = "raised"
	cleared = "cleared"
)

// Why a value is dropped; metric labels.
const (
	dropUndeclared = "undeclared" // the thing model does not have the property
	dropInvalid    = "invalid"    // the value does not fit the declared type
	dropFuture     = "future"     // buffered data from a time that has not come
	dropOverflow   = "overflow"   // the store is too slow
	dropStore      = "store"      // the database failed
)

type metrics struct {
	written prometheus.Counter
	dropped *prometheus.CounterVec
	clock   prometheus.Counter
	alarms  *prometheus.CounterVec
}

func newMetrics(r prometheus.Registerer) (metrics, error) {
	opts := func(name, help string) prometheus.CounterOpts {
		return prometheus.CounterOpts{Namespace: "aiiot", Subsystem: "telemetry", Name: name, Help: help}
	}
	m := metrics{
		written: prometheus.NewCounter(opts("samples_written_total", "Samples handed to the time series store.")),
		dropped: prometheus.NewCounterVec(opts("values_dropped_total", "Property values not recorded, by reason."), []string{"reason"}),
		clock:   prometheus.NewCounter(opts("future_times_total", "Live reports from the future, recorded at their arrival.")),
		alarms:  prometheus.NewCounterVec(opts("alarms_total", "Alarms raised and cleared."), []string{"change"}),
	}
	for _, c := range []prometheus.Collector{m.written, m.dropped, m.clock, m.alarms} {
		if err := r.Register(c); err != nil {
			return metrics{}, err
		}
	}
	return m, nil
}
