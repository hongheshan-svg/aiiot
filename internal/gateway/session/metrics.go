package session

import (
	"errors"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
)

type metrics struct {
	connections *prometheus.GaugeVec
	closed      *prometheus.CounterVec
	rejected    *prometheus.CounterVec
	frames      *prometheus.CounterVec
	dropped     *prometheus.CounterVec
	subDropped  *prometheus.CounterVec

	attachFailed   *prometheus.CounterVec
	controlRefused *prometheus.CounterVec
}

func newMetrics(r prometheus.Registerer) (*metrics, error) {
	opts := func(name, help string) prometheus.Opts {
		return prometheus.Opts{Namespace: "aiiot", Subsystem: "gateway", Name: name, Help: help}
	}
	counter := func(name, help string, labels ...string) *prometheus.CounterVec {
		return prometheus.NewCounterVec(prometheus.CounterOpts(opts(name, help)), labels)
	}
	m := &metrics{
		connections: prometheus.NewGaugeVec(prometheus.GaugeOpts(opts("connections", "Open device connections.")), []string{"adapter", "transport"}),
		closed:      counter("connections_closed_total", "Ended device connections by reason.", "adapter", "transport", "reason"),
		rejected:    counter("connections_rejected_total", "Connections refused during the handshake.", "adapter", "transport", "reason"),
		frames:      counter("messages_total", "Frames received from (up) and sent to (down) devices.", "adapter", "transport", "direction", "lane"),
		dropped:     counter("messages_dropped_total", "Frames dropped because a device was too slow.", "adapter", "transport", "lane"),
		subDropped: counter("sub_device_messages_dropped_total",
			"Messages dropped because no usable device is registered at their address behind the gateway.", "adapter", "reason"),
		attachFailed: counter("capability_attach_failures_total",
			"Capabilities that could not be attached for a device behind a gateway.", "capability"),
		controlRefused: counter("control_refused_total",
			"Property writes and service calls refused because the link is not encrypted.", "adapter", "transport"),
	}
	for _, c := range []prometheus.Collector{m.connections, m.closed, m.rejected, m.frames, m.dropped, m.subDropped, m.attachFailed, m.controlRefused} {
		if err := r.Register(c); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// observe fills in the counting hooks of a connection.
func (m *metrics) observe(o *transport.Options, adapter string, kind transport.Kind) {
	lanes := func(v *prometheus.CounterVec, labels ...string) func(transport.Lane) {
		var c [2]prometheus.Counter // resolved once: this runs for every frame
		for _, l := range []transport.Lane{transport.Control, transport.Media} {
			c[l] = v.WithLabelValues(append(labels[:len(labels):len(labels)], l.String())...)
		}
		return func(l transport.Lane) { c[l].Inc() }
	}
	o.Received = lanes(m.frames, adapter, string(kind), "up")
	o.Sent = lanes(m.frames, adapter, string(kind), "down")
	o.Dropped = lanes(m.dropped, adapter, string(kind))
}

func rejection(err error) string {
	switch {
	case errors.Is(err, transport.ErrUnauthenticated):
		return "unauthenticated"
	case errors.Is(err, transport.ErrForbidden):
		return "forbidden"
	case errors.Is(err, transport.ErrUnavailable):
		return "unavailable"
	}
	return "error"
}
