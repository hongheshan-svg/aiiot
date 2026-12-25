package dtu

import (
	"strconv"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/hongheshan-svg/aiiot/internal/modbus"
)

// metrics count what happens on all buses of the node. No label carries anything
// a device or an operator chooses.
type metrics struct {
	requests   *prometheus.CounterVec // kind
	exceptions *prometheus.CounterVec // code
	refused    *prometheus.CounterVec // reason
	timeouts   prometheus.Counter
	crc        prometheus.Counter
	bad        prometheus.Counter
	drained    prometheus.Counter
	overruns   prometheus.Counter
}

func newMetrics(r prometheus.Registerer) (*metrics, error) {
	opts := func(name, help string) prometheus.CounterOpts {
		return prometheus.CounterOpts{Namespace: "aiiot", Subsystem: "dtu", Name: name, Help: help}
	}
	m := &metrics{
		requests:   prometheus.NewCounterVec(opts("requests_total", "Modbus requests sent."), []string{"kind"}),
		exceptions: prometheus.NewCounterVec(opts("exceptions_total", "Modbus exception responses."), []string{"code"}),
		refused:    prometheus.NewCounterVec(opts("connections_refused_total", "Connections refused by the DTU listener."), []string{"reason"}),
		timeouts:   prometheus.NewCounter(opts("timeouts_total", "Modbus requests without a response.")),
		crc:        prometheus.NewCounter(opts("crc_errors_total", "Modbus responses with a wrong checksum.")),
		bad:        prometheus.NewCounter(opts("bad_responses_total", "Modbus responses that were not the ones asked for.")),
		drained:    prometheus.NewCounter(opts("drained_bytes_total", "Bytes from a bus that were dropped as stray or late.")),
		overruns:   prometheus.NewCounter(opts("cycle_overruns_total", "Poll cycles that could not keep their interval.")),
	}
	if r == nil {
		return m, nil
	}
	for _, c := range []prometheus.Collector{m.requests, m.exceptions, m.refused, m.timeouts, m.crc, m.bad, m.drained, m.overruns} {
		if err := r.Register(c); err != nil {
			return nil, err
		}
	}
	return m, nil
}

var _ modbus.Observer = (*metrics)(nil)

func (m *metrics) Request(f modbus.Function) {
	kind := "write"
	if f.IsRead() {
		kind = "read"
	}
	m.requests.WithLabelValues(kind).Inc()
}

func (m *metrics) Exception(code uint8) {
	label := "other"
	if modbus.ExceptionName(code) != "unknown" {
		label = strconv.Itoa(int(code))
	}
	m.exceptions.WithLabelValues(label).Inc()
}

func (m *metrics) Timeout()      { m.timeouts.Inc() }
func (m *metrics) CRCError()     { m.crc.Inc() }
func (m *metrics) BadResponse()  { m.bad.Inc() }
func (m *metrics) Drained(n int) { m.drained.Add(float64(n)) }
