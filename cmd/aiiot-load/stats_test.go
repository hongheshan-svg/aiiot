package main

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseMetrics(t *testing.T) {
	m, err := parseMetrics(strings.NewReader(`# HELP go_goroutines x
go_goroutines 12
aiiot_gateway_connections{adapter="dtu",transport="tcp"} 3
aiiot_gateway_connections{adapter="xiaozhi",transport="websocket"} 4
process_resident_memory_bytes 1.048576e+06
`))
	require.NoError(t, err)
	require.Equal(t, 7.0, m["aiiot_gateway_connections"])
	require.Equal(t, 12.0, m["go_goroutines"])
	require.Equal(t, 1048576.0, m["process_resident_memory_bytes"])
}

func TestPercentilesAndRates(t *testing.T) {
	var v []float64
	for i := range 100 {
		v = append(v, float64(100-i))
	}
	require.Equal(t, latency{100, 50, 95, 99, 100}, percentiles(v))

	start := time.Now()
	at := func(s int, cpu, bus, writes float64) sample {
		return sample{at: start.Add(time.Duration(s) * time.Second), bus: bus,
			nodes: map[string]nodeSample{"a": {cpu: cpu, rss: 2 << 20}},
			db:    &dbSample{writes: writes, tables: map[string]float64{"devices": writes}}}
	}
	u := summarize([]sample{at(0, 1, 100, 10), at(10, 16, 600, 210)})
	require.Equal(t, 1.5, u.Nodes[0].Cores)
	require.Equal(t, 50.0, u.BusPerSecond)
	require.Equal(t, 20.0, u.RowsPerSecond)
	require.Equal(t, 20.0, u.Tables["devices"])
}

func TestGeneralize(t *testing.T) {
	require.Equal(t, generalize(errors.New("dial tcp 10.0.0.1:5000: refused").Error()),
		generalize(errors.New("dial tcp 10.0.0.2:6000: refused").Error()))
}

func TestListenFlag(t *testing.T) {
	o, err := parse([]string{"-toys", "1", "-listen", "auto"}, io.Discard)
	require.NoError(t, err)
	require.Equal(t, "auto", o.listen)
	_, err = parse([]string{"-toys", "1", "-listen", "realtime"}, io.Discard)
	require.Error(t, err)
}
