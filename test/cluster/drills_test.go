//go:build cluster

package cluster

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/sim"
)

// A gateway node is killed while its devices talk and idle.
//
// Pass: the devices come back on the others within 30 s; a device that does not
// come back is marked offline within a minute, not never; every command ends
// (those the dead node had claimed by the sweep) and none runs twice.
func TestKillGateway(t *testing.T) {
	healthy(t)
	p := newPlant(t, "kill", 30)
	talking := newToys(t, "kill", 9)
	require.Eventually(t, func() bool { return talking.turns.Load() > 9 }, 30*time.Second, 100*time.Millisecond)
	commands := p.commands(100 * time.Millisecond)
	time.Sleep(3 * time.Second)

	victim := busiest(t)
	t.Logf("connections %v; killing %s", connections(t), node(victim))
	// Half of the devices lose power together with the node: nobody will ever
	// speak for them again.
	gone, back := p.gateways[:15], p.gateways[15:]
	before := p.sessions()
	compose(t, "kill", node(victim))
	for _, g := range gone {
		g.dtu.Drop()
	}
	killed := time.Now()
	states, err := p.states(t)
	require.NoError(t, err)
	stale := 0
	for _, g := range gone {
		if states[g.id] {
			stale++
		}
	}
	t.Logf("%d of the 15 silent devices are still marked online just after", stale)
	require.Positive(t, stale, "none was on the killed node: nothing is proven")

	p.waitOnline(t, len(back), 75*time.Second)
	t.Logf("the others were online, and the silent ones offline, %s after the kill", time.Since(killed).Round(time.Second))
	states, err = p.states(t)
	require.NoError(t, err)
	for _, g := range gone {
		require.Falsef(t, states[g.id], "%s is gone and still online", g.serial)
	}
	t.Logf("sessions opened again: %d", p.sessions()-before)
	for _, g := range gone {
		g.dtu.Resume()
	}
	p.allOnline(t, 30*time.Second)
	commands.check(t)
	turns := talking.turns.Load()
	require.Eventually(t, func() bool { return talking.turns.Load() > turns+9 }, 30*time.Second, 100*time.Millisecond,
		"the toys do not talk again")
	talking.stop()
	talking.log(t)
}

// Two connections of one device on two nodes take turns while commands arrive,
// so that sessions on both nodes try to claim the same ones over real NATS.
//
// Pass: each command is carried out at most once and gets an end.
func TestCommandsRacedByTwoNodes(t *testing.T) {
	healthy(t)
	p := newPlant(t, "race", 6)
	// A second DTU with the same serial number for each: they replace each other
	// for as long as both run.
	twins := make([]*gatewayDevice, len(p.gateways))
	for i, g := range p.gateways {
		twins[i] = &gatewayDevice{serial: g.serial, key: g.key, meter: g.meter}
		twins[i].connect(t, p.key)
	}
	defer func() {
		for _, w := range twins {
			w.stop()
			<-w.done
		}
	}()
	before := p.sessions()
	commands := p.commands(30 * time.Millisecond)
	time.Sleep(30 * time.Second)
	replaced := p.sessions() - before
	for _, w := range twins {
		w.stop()
		<-w.done
	}
	t.Logf("%d connections replaced meanwhile", replaced)
	require.Greater(t, replaced, 20)
	p.allOnline(t, 30*time.Second)
	o := commands.check(t)
	require.Positive(t, o.byEnd["succeeded"])
}

// All nodes are restarted one after the other while devices report, talk and
// are commanded.
//
// Pass: every device is back within 30 s of each node's return, no command is
// lost or run twice, and the API stays usable.
func TestRollingRestart(t *testing.T) {
	healthy(t)
	p := newPlant(t, "roll", 30)
	talking := newToys(t, "roll", 9)
	require.Eventually(t, func() bool { return talking.turns.Load() > 9 }, 30*time.Second, 100*time.Millisecond)
	commands := p.commands(100 * time.Millisecond)
	var requests, failed atomic.Int64
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for ctx.Err() == nil {
			requests.Add(1)
			if _, err := admin.try("GET", "/overview", nil, nil); err != nil {
				failed.Add(1)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}()
	before := p.sessions()
	for n := 1; n <= 3; n++ {
		start := time.Now()
		compose(t, "stop", "-t", "30", node(n))
		stopped := time.Since(start)
		compose(t, "up", "-d", "--wait", "--no-build", node(n))
		healthy(t)
		took := p.allOnline(t, 30*time.Second)
		t.Logf("%s: stopped in %s, all devices online %s after it was back", node(n), stopped.Round(time.Millisecond), took.Round(time.Millisecond))
	}
	cancel()
	commands.check(t)
	talking.stop()
	talking.log(t)
	t.Logf("sessions opened again: %d; API requests %d, failed %d", p.sessions()-before, requests.Load(), failed.Load())
	require.LessOrEqual(t, failed.Load(), requests.Load()/50, "the API failed too often")
}

// outage stops a service for a while, telling what the platform does meanwhile,
// and brings it back.
func outage(t *testing.T, p *plant, service string, lasts time.Duration, meanwhile func()) {
	t.Helper()
	compose(t, "stop", "-t", "2", service)
	start := time.Now()
	meanwhile()
	time.Sleep(time.Until(start.Add(lasts)))
	compose(t, "start", service)
	healthy(t)
	t.Logf("%s was away for %s; all devices online %s after the cluster was ready again",
		service, time.Since(start).Round(time.Second), p.allOnline(t, 60*time.Second).Round(time.Second))
}

// probe tries what a user and a new device do, and says what works.
func probe(t *testing.T, p *plant) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	note := func(what string, err error) {
		out[what] = err == nil
		if err != nil {
			t.Logf("  %s: %s", what, tail(err.Error(), 1))
		} else {
			t.Logf("  %s: works", what)
		}
	}
	_, err := admin.try("GET", "/devices?limit=1", nil, nil)
	note("read the device list", err)
	g := p.gateways[0]
	var cmd struct {
		Outcome string `json:"outcome"`
	}
	_, err = admin.try("POST", "/devices/"+g.meterID+"/properties",
		map[string]any{"values": map[string]any{"setpoint": 42}, "wait_seconds": 5}, &cmd)
	if err == nil && cmd.Outcome != "applied" {
		err = fmt.Errorf("outcome %s", cmd.Outcome)
	}
	note("command a connected device", err)
	_, err = (&console{}).signIn()
	note("sign in", err)
	sessions := g.dtu.Sessions()
	g.dtu.Drop()
	time.Sleep(time.Second)
	g.dtu.Resume()
	err = fmt.Errorf("no new session within 15 s")
	for range 150 {
		if g.dtu.Sessions() > sessions {
			err = nil
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	note("a DTU connects", err)
	d, err := sim.NewDevice(sim.Config{Identity: sim.Identity{MAC: "02:20:ff:ff:ff:01", ClientID: "4c3a2e2a-7b37-4d0b-9c0e-6a7c0f4b1e11",
		Board: "aiiot-sim", Version: "2.6.1", Language: "en-US"}, OTAURL: baseURL + "/d/drill-toy/xiaozhi/ota/"})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	_, err = d.Boot(ctx)
	if err == nil {
		var s *sim.Session
		if s, err = d.Connect(ctx); err == nil {
			_, err = s.Turn(ctx, voice())
			_ = s.Close()
		}
	}
	note("a toy checks in, connects and talks", err)
	return out
}

func probeToy(t *testing.T) {
	t.Helper()
	product := ensure(t, "drill-toy", map[string]any{"name": "Drill toy", "category": "ai_toy", "provisioning": "preregistered"})
	enter(t, map[string]any{"product_id": product, "device_key": "02:20:ff:ff:ff:01"})
}

// One of the three NATS servers is lost.
//
// Pass: commands keep working (a moment's hiccup aside), no device disconnects,
// and none runs twice.
func TestLoseOneNATSServer(t *testing.T) {
	healthy(t)
	p := newPlant(t, "nats", 15)
	probeToy(t)
	commands := p.commands(200 * time.Millisecond)
	before := p.sessions()
	outage(t, p, "nats-1", 30*time.Second, func() { time.Sleep(10 * time.Second); probe(t, p) })
	o := commands.check(t)
	t.Logf("sessions opened again: %d (one by the probe)", p.sessions()-before)
	require.LessOrEqual(t, p.sessions()-before, 1)
	require.Greater(t, o.byEnd["succeeded"], o.total*9/10)
}

// Redis is lost. Devices that are connected stay and report; signing in,
// check-ins and new toy connections go on, limits being counted by each node.
// What must happen only once is refused for the moment: a request with an
// idempotency key answers 503 with Retry-After, and a DTU cannot open a new
// connection, whose replay protection is kept there. Nothing answers 500.
//
// Pass: that, and after Redis is back everything works again within a minute.
func TestLoseRedis(t *testing.T) {
	healthy(t)
	p := newPlant(t, "redis", 10)
	probeToy(t)
	_, err := admin.signIn()
	require.NoError(t, err)
	before := p.sessions()
	var during map[string]bool
	outage(t, p, "redis", 30*time.Second, func() {
		time.Sleep(8 * time.Second)
		samples := samples(t)
		during = probe(t, p)
		token, err := admin.signIn()
		require.NoError(t, err)
		path := "/devices/" + p.gateways[1].meterID + "/properties"
		write := map[string]any{"values": map[string]any{"setpoint": 7}, "wait_seconds": 5}
		header, status, err := admin.exchange(token, "POST", path, "drill-"+uuid.NewString(), write, nil)
		require.Equal(t, http.StatusServiceUnavailable, status, "%v", err)
		require.NotEmpty(t, header.Get("Retry-After"))
		_, _, err = admin.exchange(token, "POST", path, "", write, nil)
		require.NoError(t, err, "a command without an idempotency key")
		require.Greater(t, samplesAfter(t, 2*time.Second), samples, "telemetry has stopped")
		// The probe has dropped the first one, which cannot come back yet.
		require.GreaterOrEqual(t, count(must(p.states(t))(t)), len(p.gateways)-1)
	})
	require.LessOrEqual(t, p.sessions()-before, 1, "connected devices were disconnected")
	for _, open := range []string{"read the device list", "sign in", "a toy checks in, connects and talks"} {
		require.True(t, during[open], "%s without Redis", open)
	}
	require.False(t, during["a DTU connects"], "a new DTU connection without replay protection")
	for what, works := range probe(t, p) {
		require.True(t, works, "after Redis is back: %s", what)
	}
}

// PostgreSQL is away for 30 s.
//
// Pass: no node exits, no connected device is disconnected, telemetry resumes,
// no command runs twice.
func TestLosePostgres(t *testing.T) {
	healthy(t)
	p := newPlant(t, "pg", 15)
	probeToy(t)
	commands := p.commands(200 * time.Millisecond)
	starts := []float64{metric(1, "process_start_time_seconds"), metric(2, "process_start_time_seconds"), metric(3, "process_start_time_seconds")}
	before := p.sessions()
	outage(t, p, "postgres", 30*time.Second, func() { time.Sleep(5 * time.Second); probe(t, p) })
	for n := 1; n <= 3; n++ {
		require.Equal(t, starts[n-1], metric(n, "process_start_time_seconds"), "%s restarted", node(n))
	}
	t.Logf("sessions opened again: %d", p.sessions()-before)
	require.LessOrEqual(t, p.sessions()-before, 1)
	n := samples(t)
	require.Greater(t, samplesAfter(t, 3*time.Second), n, "telemetry does not resume")
	commands.check(t)
}

// The object storage is away.
//
// Pass: devices and commands work; only what stores or reads files fails.
func TestLoseObjectStorage(t *testing.T) {
	healthy(t)
	p := newPlant(t, "s3", 10)
	probeToy(t)
	var during map[string]bool
	outage(t, p, "minio", 20*time.Second, func() {
		time.Sleep(8 * time.Second)
		during = probe(t, p)
	})
	for what, works := range during {
		require.True(t, works, "without object storage: %s", what)
	}
}

// ipOf is the address of a service's container.
func ipOf(t *testing.T, service string) string {
	t.Helper()
	out := compose(t, "exec", "-T", service, "hostname", "-i")
	return strings.Fields(out)[0]
}

// route changes the routes of a node's network namespace from a side container,
// which alone has the right to.
func route(t *testing.T, service string, args ...string) {
	t.Helper()
	container := strings.TrimSpace(compose(t, "ps", "-q", service))
	cmd := []string{"run", "--rm", "--label", "com.docker.compose.project=" + project, "--network", "container:" + container,
		"--cap-add", "NET_ADMIN", "--user", "0", "--entrypoint", "ip", "aiiotd:cluster-test", "route"}
	out, err := dockerRun(append(cmd, args...)...)
	require.NoError(t, err, out)
}

// A node is cut off from the bus but not from its devices.
//
// Pass: what is documented. Its devices stay connected and online and their
// telemetry is stored; commands still arrive, by the node looking into the
// database; the balancer sends it no new devices; after the cut ends,
// everything works as before.
func TestNodeCutOffFromTheBus(t *testing.T) {
	healthy(t)
	p := newPlant(t, "cut", 30)
	before := p.sessions()
	victim := busiest(t)
	var cut []string
	for _, s := range []string{"nats-1", "nats-2", "nats-3"} {
		ip := ipOf(t, s) + "/32"
		cut = append(cut, ip)
		route(t, node(victim), "add", "blackhole", ip)
	}
	restored := false
	restore := func() {
		if restored {
			return
		}
		restored = true
		for _, ip := range cut {
			route(t, node(victim), "del", "blackhole", ip)
		}
	}
	defer restore()
	time.Sleep(45 * time.Second) // until the client has noticed
	t.Logf("cut off %s; connections %v", node(victim), connections(t))
	states := must(p.states(t))(t)
	t.Logf("online: %d of %d", count(states), len(p.gateways))
	require.Equal(t, len(p.gateways), count(states))
	commands := p.commands(200 * time.Millisecond)
	// A command through the API is queued, so it arrives although the bus does not.
	time.Sleep(10 * time.Second)
	n := samples(t)
	require.Greater(t, samplesAfter(t, 2*time.Second), n)
	o := commands.check(t)
	require.Greater(t, o.byEnd["succeeded"], o.total*9/10, "queued commands do not arrive")
	require.LessOrEqual(t, p.sessions()-before, 0)
	restore()
	healthy(t)
	p.allOnline(t, 30*time.Second)
}

// The clock of one node is five minutes ahead.
//
// Pass: no device is taken for offline; commands, which carry an expiry time,
// may expire early (the skew here is longer than their time to live) but none
// runs twice; everything is right again once the clock is.
func TestClockAhead(t *testing.T) {
	healthy(t)
	p := newPlant(t, "clock", 30)
	skewed := environment("SKEW_3=300")
	_, err := composeEnv(skewed, "up", "-d", "--wait", "--no-build", "--no-deps", "aiiotd-3")
	require.NoError(t, err)
	defer healthy(t)
	time.Sleep(20 * time.Second)
	require.Eventually(t, func() bool { return metric(3, "aiiot_clock_offset_seconds") < -250 }, 40*time.Second, time.Second,
		"the node whose clock is off does not notice")
	offline := 0
	for range 20 {
		m, err := p.states(t)
		if err == nil {
			offline += len(p.gateways) - count(m)
		}
		time.Sleep(time.Second)
	}
	t.Logf("connections %v; device readings found offline in 20 looks: %d; sessions %d", connections(t), offline, p.sessions())
	require.Zero(t, offline, "healthy devices are taken for offline")
	commands := p.commands(200 * time.Millisecond)
	time.Sleep(10 * time.Second)
	o := commands.check(t)
	require.Positive(t, o.byEnd["succeeded"])
	healthy(t)
	p.allOnline(t, 60*time.Second)
}

// Alarms, the live message stream and scheduled jobs across nodes.
//
// Pass: one alarm for each device whatever node holds it, raised and cleared
// once; the stream of a device on another node shows its frames, and goes on
// when it moves; an expired command expires once.
func TestAlarmsStreamAndJobsAcrossNodes(t *testing.T) {
	healthy(t)
	p := newPlant(t, "alarm", 12)
	meters := ensure(t, "drill-meter", nil)
	rule := admin.call(t, "POST", "/alarm-rules", map[string]any{"product_id": meters, "property": "voltage",
		"comparison": ">", "threshold": 250.0, "clear_threshold": 245.0, "severity": "critical"})["id"].(string)
	defer admin.try("DELETE", "/alarm-rules/"+rule, nil, nil)
	psql(t, "DELETE FROM alarms WHERE device_id IN (SELECT id FROM devices WHERE device_key LIKE 'alarm-%')")
	raisedSQL := "SELECT count(*), count(DISTINCT device_id), count(*) FILTER (WHERE active) FROM alarms " +
		"WHERE device_id IN (SELECT id FROM devices WHERE device_key LIKE 'alarm-%')"
	for _, g := range p.gateways {
		g.meter.SetHolding(0, 2600)
	}
	require.Eventually(t, func() bool { return psql(t, raisedSQL)[0] == "12|12|12" }, 60*time.Second, time.Second,
		"one active alarm per meter")
	time.Sleep(3 * time.Second)
	require.Equal(t, "12|12|12", psql(t, raisedSQL)[0])
	for _, g := range p.gateways {
		g.meter.SetHolding(0, 2300)
	}
	require.Eventually(t, func() bool { return psql(t, raisedSQL)[0] == "12|12|0" }, 30*time.Second, time.Second)
	t.Logf("alarms: one raised and cleared per meter on %v connections", connections(t))

	// The stream, watched through the balancer, of a device that is on whatever
	// node; with three nodes some watch crosses nodes.
	for i, g := range p.gateways[:3] {
		frames := watch(t, g.id)
		require.Eventuallyf(t, func() bool { return frames.Load() > 3 }, 20*time.Second, 100*time.Millisecond,
			"stream %d shows nothing", i)
		g.dtu.Drop()
		time.Sleep(time.Second)
		g.dtu.Resume()
		seen := frames.Load()
		require.Eventually(t, func() bool { return frames.Load() > seen+5 }, 20*time.Second, 100*time.Millisecond,
			"the stream stops when the device moves")
	}

	// Commands for a device that is away expire; three workers sweep.
	g := p.gateways[11]
	g.dtu.Drop()
	p.waitOnline(t, 11, 15*time.Second)
	out := admin.call(t, "POST", "/devices/"+g.meterID+"/properties",
		map[string]any{"values": map[string]any{"setpoint": 1}, "ttl_seconds": 2, "wait_seconds": 0})
	id := out["id"].(string)
	require.Eventually(t, func() bool {
		return psql(t, "SELECT status FROM pending_commands WHERE id = '"+id+"'")[0] == "expired"
	}, 90*time.Second, time.Second)
	g.dtu.Resume()
	p.allOnline(t, 20*time.Second)
}

// watch opens the live message stream of a device and counts its frames.
func watch(t *testing.T, id string) *atomic.Int64 {
	t.Helper()
	token, err := admin.signIn()
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, "GET", baseURL+"/api/admin/v1/devices/"+id+"/messages", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "text/event-stream")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, 200, res.StatusCode)
	frames := &atomic.Int64{}
	go func() {
		defer res.Body.Close()
		lines := bufio.NewScanner(res.Body)
		lines.Buffer(make([]byte, 1<<20), 1<<20)
		for lines.Scan() {
			frames.Add(int64(strings.Count(lines.Text(), `"kind":"frame"`)))
		}
	}()
	return frames
}

// A firmware campaign for DTUs spread over the nodes.
//
// Pass: each device is upgraded once, with one attempt, although three workers
// sweep and a node restarts meanwhile.
func TestFirmwareCampaignAcrossNodes(t *testing.T) {
	healthy(t)
	campaign(t)
}

func dockerRun(args ...string) (string, error) { return command("docker", args...) }

func samples(t *testing.T) int {
	t.Helper()
	n, err := strconv.Atoi(psql(t, "SELECT count(*) FROM telemetry_samples")[0])
	require.NoError(t, err)
	return n
}

func samplesAfter(t *testing.T, d time.Duration) int {
	t.Helper()
	time.Sleep(d)
	return samples(t)
}

func must[T any](v T, err error) func(t *testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		require.NoError(t, err)
		return v
	}
}
