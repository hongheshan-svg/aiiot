//go:build cluster

package cluster

// Idle toys that stay connected over MQTT: the main load of a fleet. They behave
// as the firmware does: after a lost connection they connect again 60 s later,
// all of them after the same wait.

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/sim"
)

// firmwareRetry is what the firmware waits before it connects again.
const firmwareRetry = 60 * time.Second

type mqttFleet struct {
	product, id string // key and id of the product
	toys        []*mqttToy
	connected   atomic.Int64
	refused     atomic.Int64 // attempts to connect that failed
	lastRefusal atomic.Value // the error of the latest, a string
}

type mqttToy struct {
	mac  string
	d    *sim.Device
	stop context.CancelFunc
	done chan struct{}
}

func fleetSize() int {
	if n, err := strconv.Atoi(os.Getenv("AIIOT_CLUSTER_TOYS")); err == nil && n > 0 {
		return n
	}
	return 500
}

// newMQTTFleet enters n toys of a product of its own and connects them.
func newMQTTFleet(t *testing.T, name string, n int) *mqttFleet {
	t.Helper()
	f := &mqttFleet{product: fmt.Sprintf("drill-mqtt-%s-%d", name, time.Now().Unix())}
	f.id = ensure(t, f.product, map[string]any{"name": "Drill " + name, "category": "ai_toy",
		"provisioning": "preregistered", "allow_plaintext_control": true,
		"protocol_config": map[string]any{"transport": "mqtt"}})
	f.toys = make([]*mqttToy, n)
	var wg sync.WaitGroup
	slots := make(chan struct{}, 32)
	failures := make(chan error, n)
	t.Cleanup(f.close)
	for i := range n {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			toy, err := f.enter(i)
			if err != nil {
				failures <- err
				return
			}
			f.toys[i] = toy
		})
	}
	wg.Wait()
	select {
	case err := <-failures:
		require.NoError(t, err)
	default:
	}
	f.waitOnline(t, n, 60*time.Second)
	return f
}

func (f *mqttFleet) enter(i int) (*mqttToy, error) {
	id, err := sim.NewIdentity("02:30:00:00:00:00", i)
	if err != nil {
		return nil, err
	}
	if _, err := admin.try("POST", "/devices", map[string]any{"product_id": f.id, "device_key": id.MAC}, nil); err != nil {
		return nil, err
	}
	d, err := sim.NewDevice(sim.Config{Identity: id, OTAURL: baseURL + "/d/" + f.product + "/xiaozhi/ota/",
		Transport: sim.TransportMQTT, Scenario: sim.Scenario{Mode: sim.ModeManual}})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	if _, err := d.Boot(ctx); err != nil {
		cancel()
		return nil, err
	}
	if err := d.ConnectBroker(ctx); err != nil {
		cancel()
		return nil, err
	}
	toy := &mqttToy{mac: id.MAC, d: d, stop: cancel, done: make(chan struct{})}
	f.connected.Add(1)
	go f.stayOn(ctx, toy)
	return toy, nil
}

func (f *mqttFleet) stayOn(ctx context.Context, toy *mqttToy) {
	defer close(toy.done)
	defer toy.d.Disconnect()
	up := true
	for ctx.Err() == nil {
		if up {
			_ = toy.d.Idle(ctx, -1)
			f.connected.Add(-1)
			up = false
			toy.d.Disconnect()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(firmwareRetry):
		}
		if err := toy.d.ConnectBroker(ctx); err != nil {
			f.refused.Add(1)
			f.lastRefusal.Store(err.Error())
			continue
		}
		f.connected.Add(1)
		up = true
	}
}

// switchOff ends the toy, as pulling its plug does.
func (toy *mqttToy) switchOff() {
	toy.stop()
	<-toy.done
}

func (f *mqttFleet) close() {
	for _, toy := range f.toys {
		if toy != nil {
			toy.stop()
		}
	}
	for _, toy := range f.toys {
		if toy != nil {
			<-toy.done
		}
	}
}

// online is how many toys the platform calls online.
func (f *mqttFleet) online(t *testing.T) int {
	t.Helper()
	n, err := strconv.Atoi(psql(t, "SELECT count(*) FROM devices WHERE online AND product_id = '"+f.id+"'")[0])
	require.NoError(t, err)
	return n
}

// waitOnline waits until n toys are connected and the platform says the same.
func (f *mqttFleet) waitOnline(t *testing.T, n int, within time.Duration) time.Duration {
	t.Helper()
	start := time.Now()
	defer func() {
		if t.Failed() {
			t.Logf("connected %d; %d attempts failed, the latest: %v", f.connected.Load(), f.refused.Load(), f.lastRefusal.Load())
		}
	}()
	require.Eventuallyf(t, func() bool { return f.connected.Load() == int64(n) && f.online(t) == n },
		within, time.Second, "%d online wanted", n)
	return time.Since(start)
}

// talk has one toy hold a conversation: its MQTT connection goes through the
// balancer, its audio straight to the node.
func talk(t *testing.T, toy *mqttToy) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	s, err := toy.d.Connect(ctx)
	require.NoError(t, err)
	defer s.Close()
	turn, err := s.Turn(ctx, voice())
	require.NoError(t, err)
	require.NotNil(t, turn.FirstAudioMS, "no reply audio")
}

// A node is killed while idle toys are connected to it. Some of them lose power
// with it.
//
// Pass: the others are back within the firmware's wait and a margin; those that
// are gone are marked offline; a toy talks, over UDP to its new node.
func TestMQTTKillGateway(t *testing.T) {
	healthy(t)
	n := fleetSize()
	f := newMQTTFleet(t, "kill", n)
	for i := range 3 {
		talk(t, f.toys[i])
	}
	victim := busiest(t)
	t.Logf("%d toys, connections %v; killing %s", n, connections(t), node(victim))
	compose(t, "kill", node(victim))
	killed := time.Now()
	gone := f.toys[n-n/5:]
	for _, toy := range gone {
		toy.switchOff()
	}
	want := n - len(gone)
	f.waitOnline(t, want, 100*time.Second)
	t.Logf("back to %d online (%d switched off) %s after the kill; %d attempts failed",
		want, len(gone), time.Since(killed).Round(time.Second), f.refused.Load())
	t.Logf("connections %v", connections(t))
	for i := range 3 {
		talk(t, f.toys[i])
	}
}

// Every node is restarted in turn under idle toys.
//
// Pass: after each, all toys are back within a few of the firmware's waits.
func TestMQTTRollingRestart(t *testing.T) {
	healthy(t)
	n := fleetSize()
	f := newMQTTFleet(t, "roll", n)
	for i := 1; i <= 3; i++ {
		share := connections(t)[i-1]
		start := time.Now()
		compose(t, "stop", "-t", "30", node(i))
		compose(t, "up", "-d", "--wait", "--no-build", node(i))
		healthy(t)
		f.waitOnline(t, n, severalRetries)
		t.Logf("%s restarted: about %.0f toys were offline, all back after %s", node(i), share, time.Since(start).Round(time.Second))
	}
	t.Logf("connections at the end %v: nothing moves toys back to a node that returns", connections(t))
	talk(t, f.toys[0])
}

// severalRetries is the time allowed where all toys connect at the same instant
// from this machine: Docker Desktop's port forwarder resets some connections of
// such a burst (none does inside the cluster's network), and each of those is
// tried again 60 s later.
const severalRetries = 4*firmwareRetry + 20*time.Second

// The balancer restarts: every connection drops at once, and every toy returns
// at the same moment 60 s later.
//
// Pass: all are back, within a few of the firmware's waits.
func TestMQTTReconnectStorm(t *testing.T) {
	healthy(t)
	n := fleetSize()
	f := newMQTTFleet(t, "storm", n)
	start := time.Now()
	compose(t, "restart", "-t", "1", "lb")
	healthy(t)
	require.Eventually(t, func() bool { return f.connected.Load() < int64(n/10) }, 20*time.Second, 100*time.Millisecond)
	f.waitOnline(t, n, severalRetries)
	took := time.Since(start)
	t.Logf("%d toys back %s after the balancer restarted; %d attempts failed; connections %v",
		n, took.Round(time.Second), f.refused.Load(), connections(t))
}

// A product with many connected toys is disabled, and enabled again.
//
// Pass: all its connections end and none gets back in; the API answers at once;
// after enabling they return.
func TestDisableProduct(t *testing.T) {
	healthy(t)
	n := fleetSize()
	f := newMQTTFleet(t, "off", n)
	start := time.Now()
	admin.call(t, "PATCH", "/products/"+f.id, map[string]any{"status": "disabled"})
	answered := time.Since(start)
	require.Less(t, answered, 5*time.Second)
	require.Eventually(t, func() bool { return f.connected.Load() == 0 && f.online(t) == 0 }, 90*time.Second, 200*time.Millisecond,
		"connections of a disabled product remain: %d", f.connected.Load())
	t.Logf("disabling answered in %s; all %d toys disconnected after %s", answered.Round(time.Millisecond), n, time.Since(start).Round(100*time.Millisecond))
	time.Sleep(firmwareRetry + 10*time.Second)
	require.Zero(t, f.connected.Load(), "a toy of a disabled product got back in")
	require.Positive(t, f.refused.Load())
	admin.call(t, "PATCH", "/products/"+f.id, map[string]any{"status": "active"})
	start = time.Now()
	f.waitOnline(t, n, severalRetries)
	t.Logf("enabled again: all back after %s", time.Since(start).Round(time.Second))
}
