package e2e

// What a node pays for idle toys that stay connected over MQTT. It takes
// minutes and many ports, so it runs only when asked:
//
//	AIIOT_TEST_IDLE_TOYS=10000 go test -v -run IdleToys ./test/e2e/

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

// footprint is what the server process holds.
type footprint struct {
	rss, heap, stacks, goroutines float64
	cpu                           time.Duration
}

func measure(t *testing.T, s *server, ops string) footprint {
	t.Helper()
	res, err := http.Get("http://" + ops + "/metrics")
	require.NoError(t, err)
	defer res.Body.Close()
	var f footprint
	for lines := bufio.NewScanner(res.Body); lines.Scan(); {
		name, value, _ := strings.Cut(lines.Text(), " ")
		v, _ := strconv.ParseFloat(value, 64)
		switch name {
		case "go_memstats_heap_inuse_bytes":
			f.heap = v
		case "go_memstats_stack_inuse_bytes":
			f.stacks = v
		case "go_goroutines":
			f.goroutines = v
		}
	}
	out, err := exec.Command("ps", "-o", "rss=,time=", "-p", strconv.Itoa(s.pid)).Output()
	require.NoError(t, err)
	fields := strings.Fields(string(out))
	require.Len(t, fields, 2)
	kb, err := strconv.ParseFloat(fields[0], 64)
	require.NoError(t, err)
	f.rss = kb * 1024
	minutes, seconds, _ := strings.Cut(fields[1], ":")
	m, _ := strconv.Atoi(minutes)
	sec, _ := strconv.ParseFloat(seconds, 64)
	f.cpu = time.Duration(m)*time.Minute + time.Duration(sec*float64(time.Second))
	return f
}

func TestIdleToys(t *testing.T) {
	toys, _ := strconv.Atoi(os.Getenv("AIIOT_TEST_IDLE_TOYS"))
	if toys <= 0 {
		t.Skip("set AIIOT_TEST_IDLE_TOYS to the number of toys")
	}
	const renewEvery = 20 * time.Second
	data, addr, ops := t.TempDir(), freeAddr(t), freeAddr(t)
	s := &server{binary: build(t, "demo")}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "AIIOT_") {
			s.env = append(s.env, v)
		}
	}
	n := strconv.Itoa(toys + 100)
	s.env = append(s.env, "AIIOT_DATA_DIR="+data, "AIIOT_HTTP__LISTEN="+addr, "AIIOT_HTTP__PUBLIC_URL=http://"+addr,
		"AIIOT_OPS__LISTEN="+ops, "AIIOT_LOG__LEVEL=warn", "AIIOT_GATEWAY__MAX_CONNECTIONS="+n,
		"AIIOT_GATEWAY__PRESENCE_INTERVAL="+renewEvery.String(), "AIIOT_MQTT__CONNECTIONS_PER_SOURCE="+n,
		"AIIOT_XIAOZHI__REQUESTS_PER_MINUTE=10000000", "AIIOT_OPS__PPROF=true")
	s.over(t, sim.TransportMQTT)
	var setup struct {
		CheckInURL string `json:"check_in_url"`
		ProductKey string `json:"product_key"`
	}
	require.NoError(t, json.Unmarshal([]byte(s.must(t, "setup", "--json", "--locale", "en-US")), &setup))
	s.choose(t, setup.ProductKey)

	db, err := store.Open(t.Context(), config.Store{Driver: config.StoreSQLite,
		DSN: config.DSN(filepath.Join(data, "aiiot.db"))}, driver.Env{})
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	all := tenancy.Bypass(t.Context(), tenancy.Background)
	p := db.Client(all).Product.Query().Where(product.Key(setup.ProductKey)).OnlyX(all)
	own := tenancy.WithTenant(t.Context(), p.TenantID)
	identities := make([]sim.Identity, toys)
	for first := 0; first < toys; first += 500 {
		var batch []*ent.DeviceCreate
		for i := first; i < min(first+500, toys); i++ {
			identities[i] = identity(t, i)
			batch = append(batch, db.Client(own).Device.Create().SetProductID(p.ID).SetDeviceKey(identities[i].MAC).
				SetStatus(entdevice.StatusActive).SetClientID(identities[i].ClientID))
		}
		require.NoError(t, db.Client(own).Device.CreateBulk(batch...).Exec(own))
	}
	s.start(t, addr)
	before := measure(t, s, ops)

	ctx, cancel := context.WithCancel(t.Context())
	var wg, connecting sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	slots := make(chan struct{}, 32)
	began := time.Now()
	devices := make([]*sim.Device, toys)
	for i := range toys {
		d, err := sim.NewDevice(sim.Config{Identity: identities[i], OTAURL: setup.CheckInURL, Transport: sim.TransportMQTT})
		require.NoError(t, err)
		devices[i] = d
		slots <- struct{}{}
		connecting.Go(func() {
			defer func() { <-slots }()
			_, err := d.Boot(ctx)
			if err == nil {
				err = d.ConnectBroker(ctx)
			}
			if err != nil {
				t.Error(err)
				return
			}
			wg.Go(func() { _ = d.Idle(ctx, -1) })
		})
		if t.Failed() {
			break
		}
	}
	connecting.Wait()
	defer func() {
		for _, d := range devices {
			if d != nil {
				d.Disconnect()
			}
		}
	}()
	require.False(t, t.Failed())
	t.Logf("%d toys connected in %s", toys, time.Since(began).Round(time.Second))
	online := func(since time.Time) int {
		q := db.Client(own).Device.Query().Where(entdevice.Online(true))
		if !since.IsZero() {
			q = q.Where(entdevice.LastSeenAtGT(since))
		}
		return q.CountX(own)
	}
	require.Eventually(t, func() bool { return online(time.Time{}) == toys }, time.Minute, time.Second)
	time.Sleep(10 * time.Second) // what connecting set off ends

	start, at := measure(t, s, ops), time.Now()
	time.Sleep(time.Minute)
	end := measure(t, s, ops)
	require.Equal(t, toys, online(at.Add(renewEvery)), "every idle toy is renewed")
	per := func(a, b float64) float64 { return (b - a) / float64(toys) / 1024 }
	t.Logf("before: rss %.0f MB, goroutines %.0f", before.rss/1e6, before.goroutines)
	t.Logf("idle:   rss %.0f MB, heap %.0f MB, stacks %.0f MB, goroutines %.0f", end.rss/1e6, end.heap/1e6, end.stacks/1e6, end.goroutines)
	t.Logf("per idle toy: rss %.1f KiB, heap+stacks %.1f KiB, %.1f goroutines", per(before.rss, end.rss),
		per(before.heap+before.stacks, end.heap+end.stacks), (end.goroutines-before.goroutines)/float64(toys))
	t.Logf("CPU over the idle minute, renewing every %s: %s", renewEvery, end.cpu-start.cpu)

	// Stacks shrink during collections, of which a process that only idles
	// does one every two minutes: this is where it gets to after a while.
	for range 4 {
		res, err := http.Get("http://" + ops + "/debug/pprof/heap?gc=1")
		require.NoError(t, err)
		require.NoError(t, res.Body.Close())
		time.Sleep(2 * time.Second)
	}
	settled := measure(t, s, ops)
	t.Logf("after collections: rss %.0f MB, heap %.0f MB, stacks %.0f MB; per toy rss %.1f KiB, heap+stacks %.1f KiB",
		settled.rss/1e6, settled.heap/1e6, settled.stacks/1e6, per(before.rss, settled.rss),
		per(before.heap+before.stacks, settled.heap+settled.stacks))
}
