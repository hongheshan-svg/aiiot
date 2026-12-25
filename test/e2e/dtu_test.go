package e2e

// The industrial slice from end to end: a DTU with two meters on its bus, set up
// with the operator commands against the normal build, and read back with them.

import (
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
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

const (
	dtuMeterModel = `{"properties":[
	 {"id":"voltage","name":"Voltage","type":"float","access":"r","unit":"V"},
	 {"id":"energy","type":"int","access":"r","unit":"Wh"},
	 {"id":"setpoint","type":"float","access":"rw","min":0,"max":100},
	 {"id":"relay","type":"bool","access":"rw"}]}`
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

// reading is a latest value or a sample, as `device data --json` prints them.
type reading struct {
	Property string          `json:"property"`
	Value    json.RawMessage `json:"value"`
	At       time.Time       `json:"at"`
	Quality  string          `json:"quality"`
}

type alarm struct {
	Device    uuid.UUID  `json:"device_id"`
	Property  string     `json:"property"`
	Active    bool       `json:"active"`
	Count     int        `json:"count"`
	Value     float64    `json:"value"`
	ClearedAt *time.Time `json:"cleared_at"`
}

// decode runs a command with --json and reads what it prints.
func decode[T any](t *testing.T, s *server, args ...string) T {
	t.Helper()
	var out T
	raw := s.must(t, append(args, "--json")...)
	require.NoError(t, json.Unmarshal([]byte(raw), &out), "%s", raw)
	return out
}

func industrial(t *testing.T, db config.Store) {
	if testing.Short() {
		t.Skip("builds and runs the server")
	}
	data := t.TempDir()
	addr, dtuAddr := freeAddr(t), freeAddr(t)
	s := &server{binary: build(t, "")}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "AIIOT_") {
			s.env = append(s.env, v)
		}
	}
	s.env = append(s.env, "AIIOT_DATA_DIR="+data, "AIIOT_HTTP__LISTEN="+addr, "AIIOT_HTTP__PUBLIC_URL=http://"+addr,
		"AIIOT_OPS__LISTEN="+freeAddr(t), "AIIOT_STORE__DRIVER="+db.Driver,
		"AIIOT_DTU__LISTEN="+dtuAddr, "AIIOT_DTU__HEARTBEAT=1s", "AIIOT_DTU__RELOAD_INTERVAL=1s",
		"AIIOT_GATEWAY__COMMAND_CHECK_INTERVAL=1s")
	if db.DSN != "" {
		s.env = append(s.env, "AIIOT_STORE__DSN="+db.DSN.Reveal())
	} else {
		db.DSN = config.DSN(filepath.Join(data, "aiiot.db"))
	}
	file := func(name, content string) string {
		path := filepath.Join(data, name)
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		return path
	}

	// What an operator does.
	s.must(t, "tenant", "create", "--name", "Plant", "--slug", "plant")
	s.must(t, "product", "create", "--name", "Gateway", "--key", "gateway-e2e", "--category", "industrial_gateway")
	s.must(t, "product", "create", "--name", "Meter", "--key", "meter-e2e", "--category", "modbus_meter",
		"--model-file", file("model.json", dtuMeterModel))
	s.must(t, "product", "set", "meter-e2e", "--protocol-config-file", file("points.json", dtuMeterTable))
	s.must(t, "product", "set", "gateway-e2e", "--protocol-config", dtuLink)
	gateway := s.must(t, "device", "add", "--product", "gateway-e2e", "--key", "SN-GW-1")
	add := func(key, address string) string {
		return s.must(t, "device", "add", "--product", "meter-e2e", "--key", key, "--parent", gateway, "--address", address)
	}
	meter1 := add("M1", "1")
	add("M2", "2")
	add("M3", "3") // no meter has this address
	s.must(t, "alarm-rule", "create", "--product", "meter-e2e", "--property", "voltage", "--op", ">",
		"--threshold", "250", "--clear", "245", "--severity", "critical")

	s.start(t, addr)
	encoded := s.must(t, "device", "serial-key", "--product", "gateway-e2e", "--serial", "SN-GW-1")
	s.secret(encoded)
	key, err := hex.DecodeString(encoded)
	require.NoError(t, err)

	first, second := sim.DefaultMeter(1, 11), sim.DefaultMeter(2, 11)
	first.SetHolding(0, 2301)
	second.SetHolding(0, 2210)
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
		require.Eventually(t, f, 20*time.Second, 100*time.Millisecond, "%s: %s", what, &s.logs)
	}
	latest := func(key string) map[string]reading {
		t.Helper()
		out := map[string]reading{}
		for _, r := range decode[[]reading](t, s, "device", "data", key) {
			out[r.Property] = r
		}
		return out
	}
	history := func(key, property string) []reading {
		t.Helper()
		return decode[[]reading](t, s, "device", "data", key, "--property", property, "--limit", "1000")
	}
	reads := func(key, property, want string) func() bool {
		return func() bool { return string(latest(key)[property].Value) == want }
	}

	// Readings, scaled, of the right meter.
	for key, want := range map[string]map[string]string{
		"M1": {"voltage": "230.1", "setpoint": "50", "relay": "false"},
		"M2": {"voltage": "221", "setpoint": "70", "relay": "false"},
	} {
		for property, value := range want {
			eventually(key+" "+property, reads(key, property, value))
		}
		var wh int
		require.NoError(t, json.Unmarshal(latest(key)["energy"].Value, &wh))
		require.InDelta(t, 100300, wh, 300)
	}
	require.Equal(t, "230.1", string(history(meter1, "voltage")[0].Value))

	status := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, row := range decode[[]struct {
			Key    string `json:"device_key"`
			Status string `json:"status"`
			Online bool   `json:"online"`
		}](t, s, "device", "list") {
			state := "offline"
			if row.Online {
				state = "online"
			}
			out[row.Key] = row.Status + " " + state
		}
		return out
	}
	eventually("all online", func() bool {
		now := status()
		return now["SN-GW-1"] == "active online" && now["M1"] == "active online" && now["M2"] == "active online"
	})

	// A meter that has never answered is not activated, though it is asked for.
	eventually("M3 reported", func() bool { return len(history("M3", "voltage")) > 0 })
	for _, sample := range history("M3", "voltage") {
		require.Equal(t, "bad", sample.Quality)
	}
	require.Empty(t, latest("M3"))
	require.Equal(t, "inactive offline", status()["M3"])

	// One meter falls silent: bad samples, its latest values stay, the other goes on.
	second.SetSilent(true)
	eventually("bad samples", func() bool {
		samples := history("M2", "voltage")
		return samples[len(samples)-1].Quality == "bad" && status()["M2"] == "active offline"
	})
	stale, other := latest("M2"), latest("M1")["voltage"].At
	require.Equal(t, "221", string(stale["voltage"].Value))
	require.Empty(t, stale["voltage"].Quality)
	eventually("M1 goes on", func() bool { return latest("M1")["voltage"].At.After(other.Add(2 * time.Second)) })
	require.Equal(t, stale, latest("M2"))
	require.Equal(t, "active online", status()["M1"])
	second.SetSilent(false)
	eventually("answering again", func() bool { return latest("M2")["voltage"].At.After(stale["voltage"].At) })

	// Over the threshold, and back.
	alarms := func() []alarm { return decode[[]alarm](t, s, "alarm", "list") }
	require.Empty(t, alarms())
	first.SetHolding(0, 2600)
	eventually("raised", func() bool { a := alarms(); return len(a) == 1 && a[0].Count > 2 })
	raised := alarms()[0]
	require.True(t, raised.Active)
	require.Equal(t, meter1, raised.Device.String())
	require.Equal(t, "voltage", raised.Property)
	require.Equal(t, 260.0, raised.Value)
	first.SetHolding(0, 2480) // under the threshold, not past the clear threshold
	eventually("248", reads("M1", "voltage", "248"))
	require.True(t, alarms()[0].Active)
	first.SetHolding(0, 2301)
	eventually("cleared", func() bool { a := alarms(); return len(a) == 1 && !a[0].Active && a[0].ClearedAt != nil })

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
	succeeds := func(id uuid.UUID) string {
		t.Helper()
		eventually("command", func() bool {
			return st.Client(all).PendingCommand.GetX(all, id).Status == pendingcommand.StatusSucceeded
		})
		return string(st.Client(all).PendingCommand.GetX(all, id).Result)
	}
	// By the safety net: the DTU stays connected.
	require.JSONEq(t, `{"values":{"setpoint":23.5}}`, succeeds(command(meter1, "--set", "setpoint=23.5")))
	require.Equal(t, uint16(235), first.Holding(10))
	require.Equal(t, 1, d.Sessions())
	eventually("in the data", reads("M1", "setpoint", "23.5"))
	require.Equal(t, "70", string(latest("M2")["setpoint"].Value), "the other meter is not written")

	// At the next connection.
	d.Drop()
	eventually("offline", func() bool {
		now := status()
		return now["SN-GW-1"] == "active offline" && now["M1"] == "active offline"
	})
	id := command("M1", "--set", "relay=true", "--ttl", "1h")
	time.Sleep(1500 * time.Millisecond)
	require.Equal(t, pendingcommand.StatusPending, st.Client(all).PendingCommand.GetX(all, id).Status)
	require.False(t, first.Coil(0))
	d.Resume()
	succeeds(id)
	require.True(t, first.Coil(0))
	require.Equal(t, 2, d.Sessions())
	eventually("read back and recorded", reads("M1", "relay", "true"))
	require.Len(t, alarms(), 1, "one alarm, once")
}
