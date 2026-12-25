package e2e

// The industrial slice: a DTU with two meters on its bus, set up with the
// operator commands, against the real server.

import (
	"bufio"
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

const (
	dtuMeterTable = `{
	 "points": [
	  {"id":"voltage","function":3,"address":0,"type":"uint16","scale":0.1},
	  {"id":"energy","function":3,"address":2,"type":"uint32"},
	  {"id":"setpoint","function":3,"address":10,"type":"uint16","scale":0.1,"access":"rw","min":0,"max":100},
	  {"id":"relay","function":1,"address":0,"type":"bool","access":"rw"}
	 ],
	 "poll_groups": [{"name":"fast","interval":"500ms","points":["voltage","energy","setpoint","relay"]}]
	}`
	dtuLink = `{"link":{"response_timeout":"300ms","retries":1,"quiet_time":"100ms","backoff_initial":"1s","backoff_max":"2s"}}`
)

func TestDTUSQLite(t *testing.T) {
	industrial(t, config.Store{Driver: config.StoreSQLite})
}

func TestDTUPostgres(t *testing.T) {
	industrial(t, config.Store{Driver: config.StorePostgres, DSN: config.DSN(storetest.PostgresDSN(t))})
}

// probeLine is what the demo build's probe capability logs.
type probeLine struct {
	Msg     string                     `json:"msg"`
	Sub     string                     `json:"sub"`
	Known   bool                       `json:"known"`
	SubKey  string                     `json:"sub_key"`
	Online  bool                       `json:"online"`
	Values  map[string]json.RawMessage `json:"values"`
	Quality map[string]string          `json:"quality"`
}

// probed returns the probe's lines about the meter at sub, after the first skip
// bytes of the log.
func (s *server) probed(skip int, sub string) (out []probeLine) {
	scan := bufio.NewScanner(strings.NewReader(s.logs.String()[skip:]))
	scan.Buffer(nil, 1<<20)
	for scan.Scan() {
		var l probeLine
		if json.Unmarshal(scan.Bytes(), &l) == nil && strings.HasPrefix(l.Msg, "probe ") && l.Sub == sub {
			out = append(out, l)
		}
	}
	return out
}

func industrial(t *testing.T, db config.Store) {
	if testing.Short() {
		t.Skip("builds and runs the server")
	}
	data := t.TempDir()
	addr, dtuAddr := freeAddr(t), freeAddr(t)
	s := &server{binary: build(t)}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "AIIOT_") {
			s.env = append(s.env, v)
		}
	}
	s.env = append(s.env, "AIIOT_DATA_DIR="+data, "AIIOT_HTTP__LISTEN="+addr, "AIIOT_HTTP__PUBLIC_URL=http://"+addr,
		"AIIOT_OPS__LISTEN="+freeAddr(t), "AIIOT_STORE__DRIVER="+db.Driver, "AIIOT_LOG__FORMAT=json",
		"AIIOT_DTU__LISTEN="+dtuAddr, "AIIOT_DTU__HEARTBEAT=1s", "AIIOT_DTU__RELOAD_INTERVAL=1s",
		"AIIOT_GATEWAY__COMMAND_CHECK_INTERVAL=1s")
	if db.DSN != "" {
		s.env = append(s.env, "AIIOT_STORE__DSN="+db.DSN.Reveal())
	} else {
		db.DSN = config.DSN(filepath.Join(data, "aiiot.db"))
	}

	s.must(t, "tenant", "create", "--name", "Plant", "--slug", "plant")
	s.must(t, "product", "create", "--name", "Gateway", "--key", "gateway-e2e",
		"--category", "industrial_gateway", "--capability", "probe")
	s.must(t, "product", "create", "--name", "Meter", "--key", "meter-e2e", "--category", "modbus_meter")
	_, err := s.command("product", "set", "meter-e2e", "--protocol-config",
		`{"points":[{"id":"volts","function":3,"address":0,"type":"uint8"}]}`)
	require.ErrorContains(t, err, `"volts"`, "a bad table is refused, naming the point")
	s.must(t, "product", "set", "meter-e2e", "--protocol-config", dtuMeterTable)
	s.must(t, "product", "set", "gateway-e2e", "--protocol-config", dtuLink)
	gateway := s.must(t, "device", "add", "--product", "gateway-e2e", "--key", "SN-GW-1")
	meter1 := s.must(t, "device", "add", "--product", "meter-e2e", "--key", "M1", "--parent", gateway, "--address", "1")
	s.must(t, "device", "add", "--product", "meter-e2e", "--key", "M2", "--parent", gateway, "--address", "2")

	s.start(t, addr)
	encoded := s.must(t, "device", "serial-key", "--product", "gateway-e2e", "--serial", "SN-GW-1")
	s.secret(encoded)
	key, err := hex.DecodeString(encoded)
	require.NoError(t, err)

	first, second := sim.DefaultMeter(1, 11), sim.DefaultMeter(2, 11)
	second.SetHolding(10, 700)
	d, err := sim.NewDTU(sim.DTUConfig{Address: dtuAddr, Product: "gateway-e2e", Serial: "SN-GW-1", Key: key,
		Meters: []*sim.Meter{first, second}, Retry: 100 * time.Millisecond})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	// Before the server is stopped, so that its cleanup finds no connection.
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})

	eventually := func(what string, f func() bool) {
		t.Helper()
		require.Eventually(t, f, 20*time.Second, 50*time.Millisecond, "%s: %s", what, &s.logs)
	}
	reading := func(skip int, sub, key, property, want string) func() bool {
		return func() bool {
			for _, l := range s.probed(skip, sub) {
				if v, ok := l.Values[property]; ok && l.Known && l.SubKey == key && string(v) == want && l.Quality == nil {
					return true
				}
			}
			return false
		}
	}
	eventually("meter 1", reading(0, "1", "M1", "setpoint", "50"))
	eventually("meter 2", reading(0, "2", "M2", "setpoint", "70"))
	eventually("relay", reading(0, "1", "M1", "relay", "false"))
	for _, l := range s.probed(0, "1") {
		if v, ok := l.Values["voltage"]; ok {
			var volts float64
			require.NoError(t, json.Unmarshal(v, &volts))
			require.InDelta(t, 230, volts, 10)
		}
		if v, ok := l.Values["energy"]; ok {
			var wh int
			require.NoError(t, json.Unmarshal(v, &wh))
			require.InDelta(t, 100300, wh, 300)
		}
	}

	online := func(key string) bool {
		var rows []struct {
			Key    string `json:"device_key"`
			Online bool   `json:"online"`
		}
		require.NoError(t, json.Unmarshal([]byte(s.must(t, "device", "list", "--json")), &rows))
		for _, r := range rows {
			if r.Key == key {
				return r.Online
			}
		}
		return false
	}
	eventually("all online", func() bool { return online("SN-GW-1") && online("M1") && online("M2") })

	// One meter falls silent.
	mark := len(s.logs.String())
	second.SetSilent(true)
	eventually("reported silent", func() bool {
		var bad, offline bool
		for _, l := range s.probed(mark, "2") {
			bad = bad || (l.Msg == "probe report" && l.Quality["voltage"] == "bad" && l.Quality["relay"] == "bad")
			offline = offline || (l.Msg == "probe presence" && !l.Online)
		}
		return bad && offline
	})
	require.False(t, online("M2"))
	since := time.Now()
	time.Sleep(3 * time.Second)
	requests := func(m *sim.Meter) (n int) {
		for _, r := range m.Requests() {
			if r.At.After(since) {
				n++
			}
		}
		return n
	}
	// Three requests a cycle for meter 1, six cycles; probes only for meter 2.
	require.GreaterOrEqual(t, requests(first), 12, "the other meter keeps its interval")
	require.LessOrEqual(t, requests(second), 3, "backed off")
	require.True(t, online("M1"))
	mark = len(s.logs.String())
	second.SetSilent(false)
	eventually("answering again", reading(mark, "2", "M2", "setpoint", "70"))

	// Writes, queued by a command that has no bus.
	st, err := store.Open(t.Context(), db, driver.Env{})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, st.Close()) })
	all := tenancy.Bypass(t.Context(), tenancy.Background)
	command := func(args ...string) uuid.UUID {
		t.Helper()
		id, state, _ := strings.Cut(s.must(t, append([]string{"device", "write"}, args...)...), "\t")
		require.Equal(t, "pending", state)
		return uuid.MustParse(id)
	}
	outcome := func(id uuid.UUID, want pendingcommand.Status) *ent.PendingCommand {
		t.Helper()
		var c *ent.PendingCommand
		eventually("command "+string(want), func() bool {
			c = st.Client(all).PendingCommand.GetX(all, id)
			return c.Status == want
		})
		return c
	}
	// By the safety net: the DTU stays connected.
	done1 := outcome(command(meter1, "--set", "setpoint=23.5"), pendingcommand.StatusSucceeded)
	require.JSONEq(t, `{"values":{"setpoint":23.5}}`, string(done1.Result))
	require.Equal(t, uint16(235), first.Holding(10))
	require.Equal(t, 1, d.Sessions())

	first.IgnoreWrites(true)
	ignored := outcome(command("M1", "--set", "setpoint=40"), pendingcommand.StatusFailed)
	require.Contains(t, ignored.Error, "read back 23.5")
	first.IgnoreWrites(false)

	// At the next connection.
	d.Drop()
	eventually("offline", func() bool { return !online("SN-GW-1") && !online("M1") })
	id := command("M1", "--set", "relay=true", "--ttl", "1h")
	time.Sleep(1500 * time.Millisecond)
	require.Equal(t, pendingcommand.StatusPending, st.Client(all).PendingCommand.GetX(all, id).Status)
	require.False(t, first.Coil(0))
	d.Resume()
	outcome(id, pendingcommand.StatusSucceeded)
	require.True(t, first.Coil(0))
	require.Equal(t, 2, d.Sessions())
	eventually("read back and reported", reading(0, "1", "M1", "relay", "true"))
}
