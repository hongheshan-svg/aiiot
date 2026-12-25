// Package mcp is the capability that uses the tools of a device which is an MCP
// server on its own connection: the platform is the client. It finds out what
// tools the device has, runs them as services of the uniform model, and reads
// and sets the properties that the thing model backs with a tool. It works over
// every adapter that carries core.MCP, and knows nothing about the kind of
// device. Importing it registers "mcp".
//
// The design is in docs/device-tools.md.
package mcp

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
)

// Name is what products list to get this capability.
const Name = "mcp"

// Options tune the capability; zero fields take the defaults.
type Options struct {
	// RequestTimeout bounds each request that the capability makes by itself:
	// those of the discovery, and the reading of properties.
	RequestTimeout time.Duration
	// RefreshDelay is how long after a call the properties are read again. It
	// lets a change that a device makes gradually come to its end.
	RefreshDelay time.Duration
	// RetryDelay is how long after a failed discovery it is tried again while the
	// device stays connected. It doubles with each failure, up to 20 times this.
	RetryDelay time.Duration
}

// Deps are the parts of the capability. Metrics is required. Store is only used
// by attached sessions.
type Deps struct {
	Store   *store.Store
	Metrics prometheus.Registerer
	Options Options
}

func init() {
	capability.Register(Name, func(env capability.Env) (capability.Capability, error) {
		return New(Deps{Store: env.Infra.Store, Metrics: env.Metrics})
	})
}

// Capability implements capability.Capability. It does not serve devices behind
// a gateway: core.MCP has no address.
type Capability struct {
	store       *store.Store
	opts        Options
	discoveries *prometheus.CounterVec
	calls       *prometheus.CounterVec
}

var _ capability.Capability = (*Capability)(nil)

// New builds the capability.
func New(d Deps) (*Capability, error) {
	if d.Metrics == nil {
		return nil, errors.New("mcp: Metrics is required")
	}
	if d.Options.RequestTimeout <= 0 {
		d.Options.RequestTimeout = 10 * time.Second
	}
	if d.Options.RefreshDelay <= 0 {
		d.Options.RefreshDelay = 2 * time.Second
	}
	if d.Options.RetryDelay <= 0 {
		d.Options.RetryDelay = 30 * time.Second
	}
	counter := func(name, help string) *prometheus.CounterVec {
		return prometheus.NewCounterVec(prometheus.CounterOpts{Namespace: "aiiot", Subsystem: "mcp", Name: name, Help: help}, []string{"outcome"})
	}
	c := &Capability{store: d.Store, opts: d.Options,
		discoveries: counter("discoveries_total", "Attempts to find out the tools of a connected device, by outcome."),
		calls:       counter("tool_calls_total", "Calls of device tools, by outcome."),
	}
	for _, m := range []prometheus.Collector{c.discoveries, c.calls} {
		if err := d.Metrics.Register(m); err != nil {
			return nil, fmt.Errorf("mcp: metrics: %w", err)
		}
	}
	return c, nil
}

// Name implements capability.Capability.
func (c *Capability) Name() string { return Name }

// Attach implements capability.Capability. The discovery runs beside the
// session, which does not wait for it.
func (c *Capability) Attach(ctx context.Context, s capability.Session) (capability.Handler, error) {
	ctx, cancel := context.WithCancel(ctx)
	h := &handler{c: c, s: s, ctx: ctx, cancel: cancel, pending: map[int64]chan message{},
		settled: make(chan struct{}), stale: make(chan struct{}, 1)}
	for _, p := range s.Product().Model.Properties {
		if p.Read != nil || p.Write != nil {
			h.properties = append(h.properties, p)
		}
	}
	h.wg.Go(func() {
		defer h.recover()
		h.run()
	})
	return h, nil
}

var (
	_ capability.ServiceHandler  = (*handler)(nil)
	_ capability.PropertyHandler = (*handler)(nil)
	_ capability.ServiceSource   = (*handler)(nil)
)
