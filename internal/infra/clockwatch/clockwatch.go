// Package clockwatch compares the clocks of the nodes of a cluster. Deadlines
// such as the expiry of a command are set by one node and checked by another,
// so clocks that disagree end them early or late. Nodes must run NTP; this
// notices when one does not.
package clockwatch

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
)

// Subject is where the nodes tell each other the time.
const Subject = "cluster.clock"

const (
	// Tolerance is how far two clocks may be apart without a warning. What a
	// message takes on the bus is small against it.
	Tolerance = 5 * time.Second
	// DefaultInterval is how often a node says what time it is.
	DefaultInterval = 30 * time.Second
	// A node not heard of for so many intervals is forgotten.
	missed   = 3
	logEvery = 5 * time.Minute
)

// Options configure a Watch.
type Options struct {
	Node     string
	Log      *slog.Logger
	Interval time.Duration    // DefaultInterval if zero
	Now      func() time.Time // time.Now if nil
}

type announcement struct {
	Node string `json:"node"`
	Time int64  `json:"time"` // Unix nanoseconds
	// Hello asks the others to answer, so that a node that starts learns at
	// once.
	Hello bool `json:"hello,omitempty"`
}

type peer struct {
	offset time.Duration // its clock minus this one
	heard  time.Time     // monotonic, for forgetting
}

// Watch is an app component.
type Watch struct {
	bus bus.Bus
	o   Options

	offset prometheus.Gauge
	sub    bus.Subscription
	stop   context.CancelFunc
	done   chan struct{}

	mu     sync.Mutex
	peers  map[string]peer
	logged time.Time
}

// New returns a Watch.
func New(b bus.Bus, metrics prometheus.Registerer, o Options) (*Watch, error) {
	if o.Interval == 0 {
		o.Interval = DefaultInterval
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	w := &Watch{bus: b, o: o, peers: map[string]peer{}, offset: prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "aiiot_clock_offset_seconds",
		Help: "Median of how far the clocks of the other nodes are ahead of this one.",
	})}
	if err := metrics.Register(w.offset); err != nil {
		return nil, fmt.Errorf("clockwatch: metrics: %w", err)
	}
	return w, nil
}

// Name implements app.Component.
func (w *Watch) Name() string { return "clockwatch" }

// Start implements app.Component.
func (w *Watch) Start(ctx context.Context) error {
	sub, err := w.bus.Subscribe(Subject, w.receive)
	if err != nil {
		return fmt.Errorf("clockwatch: subscribe: %w", err)
	}
	w.sub = sub
	w.tell(ctx, true)
	run, stop := context.WithCancel(context.Background())
	w.stop, w.done = stop, make(chan struct{})
	go func() {
		defer close(w.done)
		t := time.NewTicker(w.o.Interval)
		defer t.Stop()
		for {
			select {
			case <-run.Done():
				return
			case <-t.C:
				w.tell(run, false)
				w.check()
			}
		}
	}()
	return nil
}

// Stop implements app.Component.
func (w *Watch) Stop(context.Context) error {
	if w.stop == nil {
		return nil
	}
	w.stop()
	<-w.done
	return w.sub.Unsubscribe()
}

func (w *Watch) tell(ctx context.Context, hello bool) {
	data, err := json.Marshal(announcement{Node: w.o.Node, Time: w.o.Now().UnixNano(), Hello: hello})
	if err == nil {
		err = w.bus.Publish(ctx, Subject, data)
	}
	if err != nil && ctx.Err() == nil {
		w.o.Log.Debug("could not tell the other nodes the time", "error", err)
	}
}

func (w *Watch) receive(m *bus.Msg) {
	var a announcement
	if json.Unmarshal(m.Data, &a) != nil || a.Node == "" || a.Node == w.o.Node {
		return
	}
	w.mu.Lock()
	w.peers[a.Node] = peer{offset: time.Unix(0, a.Time).Sub(w.o.Now()), heard: time.Now()}
	w.mu.Unlock()
	if a.Hello {
		w.tell(context.Background(), false) // Publish does not wait
	}
	w.check()
}

// check updates the metric and logs a warning, not too often.
func (w *Watch) check() {
	warning := w.Warning()
	w.mu.Lock()
	defer w.mu.Unlock()
	offsets := make([]time.Duration, 0, len(w.peers))
	for _, p := range w.peers {
		offsets = append(offsets, p.offset)
	}
	slices.Sort(offsets)
	median := time.Duration(0)
	if n := len(offsets); n > 0 {
		median = (offsets[(n-1)/2] + offsets[n/2]) / 2
	}
	w.offset.Set(median.Seconds())
	if warning != "" && time.Since(w.logged) >= logEvery {
		w.logged = time.Now()
		w.o.Log.Warn("clocks disagree; deadlines end early or late, check NTP", "detail", warning)
	}
}

// Warning says which clock is off, or is empty.
func (w *Watch) Warning() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var off []string
	var apart time.Duration
	for _, node := range slices.Sorted(maps.Keys(w.peers)) {
		p := w.peers[node]
		if time.Since(p.heard) > missed*w.o.Interval {
			delete(w.peers, node)
			continue
		}
		if p.offset.Abs() > Tolerance {
			off = append(off, node)
			apart = max(apart, p.offset.Abs())
		}
	}
	apart = apart.Round(time.Second)
	switch {
	case len(off) == 0:
		return ""
	case len(w.peers) == 1:
		return fmt.Sprintf("the clocks of this node and node %s are %s apart", off[0], apart)
	case 2*len(off) > len(w.peers):
		return fmt.Sprintf("the clock of this node is up to %s apart from the others", apart)
	default:
		return fmt.Sprintf("the clock of node %s is up to %s apart from the others", strings.Join(off, ", "), apart)
	}
}
