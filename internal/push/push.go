// Package push sends alarms to the phones of app users, as docs/push.md says.
//
// Raising an alarm writes an event in the same transaction (the outbox, see
// internal/telemetry). Dispatch turns events into one delivery per person and
// stage, and sends the deliveries of one person at a time, under a lease, so
// that any number of workers can run it. Who may be told is decided by
// device.Access, at the moment of sending.
//
// Critical alarms have a lane of their own (Urgent), so that they do not wait
// for the others (Rest). In a lane, tenants and users are served side by side,
// none of them holding up the next.
//
// A push can go out twice if a worker dies between the sending and the writing
// down of it; nothing else sends one alarm to one person twice at one stage.
package push

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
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
	dropped  *prometheus.CounterVec

	// How long one send may take, and after how long no further push is begun
	// for a user in one turn.
	sendLimit, userLimit time.Duration

	urgent, rest *lane
	running      sync.WaitGroup
}

// New returns a Service.
func New(s *store.Store, o Options) (*Service, error) {
	out := &Service{store: s, cfg: o.Config, devices: o.Devices, senders: o.Senders, now: o.Now, log: o.Log,
		messages: prometheus.NewCounterVec(prometheus.CounterOpts{Namespace: "aiiot", Subsystem: "push",
			Name: "messages_total", Help: "Notifications to phones, by channel and result."}, []string{"channel", "result"}),
		dropped: prometheus.NewCounterVec(prometheus.CounterOpts{Namespace: "aiiot", Subsystem: "push",
			Name: "critical_dropped_total", Help: "Pushes of critical alarms that were given up, by reason."}, []string{"reason"}),
		sendLimit: 10 * time.Second, userLimit: 30 * time.Second, urgent: newLane(), rest: newLane()}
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
		for _, c := range []prometheus.Collector{out.messages, out.dropped} {
			if err := o.Metrics.Register(c); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// Wait returns when nothing that Urgent or Rest began is running any more.
func (s *Service) Wait() { s.running.Wait() }

// drop makes it visible that the push of a critical alarm is given up.
func (s *Service) drop(reason string, alarmID uuid.UUID) {
	s.dropped.WithLabelValues(reason).Inc()
	s.log.Warn("the push of a critical alarm is given up", "reason", reason, "alarm_id", alarmID)
}

// clock is the time as the database keeps it.
func (s *Service) clock() time.Time { return s.now().UTC().Truncate(time.Microsecond) }
