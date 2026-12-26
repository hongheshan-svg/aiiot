// Package push sends alarms to the phones of app users, as docs/push.md says.
//
// Raising an alarm writes an event in the same transaction (the outbox, see
// internal/telemetry). Dispatch turns events into one delivery per person and
// stage, and sends the deliveries of one person at a time, under a lease, so
// that any number of workers can run it. Who may be told is decided by
// device.Access, at the moment of sending.
//
// A push can go out twice if a worker dies between the sending and the writing
// down of it; nothing else sends one alarm to one person twice at one stage.
package push

import (
	"context"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	channel "github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
)

// Resolver gives the sender of a channel for the tenant that ctx is bound to,
// nil if none is set up.
type Resolver func(ctx context.Context, name string) (channel.Sender, error)

// Options configure a Service. Only Dispatch needs Devices and Senders.
type Options struct {
	Config  config.Push
	Devices *device.Registry
	Senders Resolver
	// Now is the clock, time.Now if nil.
	Now     func() time.Time
	Log     *slog.Logger
	Metrics prometheus.Registerer
}

// Service is safe for concurrent use.
type Service struct {
	store    *store.Store
	cfg      config.Push
	devices  *device.Registry
	senders  Resolver
	now      func() time.Time
	log      *slog.Logger
	messages *prometheus.CounterVec
}

// New returns a Service.
func New(s *store.Store, o Options) (*Service, error) {
	out := &Service{store: s, cfg: o.Config, devices: o.Devices, senders: o.Senders, now: o.Now, log: o.Log,
		messages: prometheus.NewCounterVec(prometheus.CounterOpts{Namespace: "aiiot", Subsystem: "push",
			Name: "messages_total", Help: "Notifications to phones, by channel and result."}, []string{"channel", "result"})}
	if out.cfg == (config.Push{}) {
		out.cfg = config.DefaultPush()
	}
	if out.now == nil {
		out.now = time.Now
	}
	if out.log == nil {
		out.log = slog.New(slog.DiscardHandler)
	}
	if o.Metrics != nil {
		if err := o.Metrics.Register(out.messages); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// clock is the time as the database keeps it.
func (s *Service) clock() time.Time { return s.now().UTC().Truncate(time.Microsecond) }
