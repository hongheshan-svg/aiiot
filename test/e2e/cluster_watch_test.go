package e2e

// The message stream across nodes, over one NATS server that listens: the
// watcher on an API node, the device on a gateway node that it leaves for
// another, and at last the API node dead. The nodes are in this process, built
// as aiiotd builds them, and the watcher reads through a reverse proxy that
// holds answers back as nginx does.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	natsserver "github.com/nats-io/nats-server/v2/server"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api"
	"github.com/hongheshan-svg/aiiot/internal/app"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/telemetry"
	_ "github.com/hongheshan-svg/aiiot/internal/category/industrial"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway"
	_ "github.com/hongheshan-svg/aiiot/internal/gateway/protocol/dtu"
	"github.com/hongheshan-svg/aiiot/internal/httpserver"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/blob/localblob"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/bus/natsbus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/kv/memkv"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/tsdb/storetsdb"
	"github.com/hongheshan-svg/aiiot/internal/product"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

type clusterNode struct {
	inf  *infra.Infra
	url  string
	stop func()
}

func startNode(t *testing.T, env []string, build func(*infra.Infra, *httpserver.Server) (stop func(context.Context))) clusterNode {
	t.Helper()
	cfg, err := config.Load("", config.WithEnviron(env))
	require.NoError(t, err)
	require.NoError(t, cfg.Prepare())
	inf, err := infra.Open(t.Context(), cfg)
	require.NoError(t, err)
	srv, err := httpserver.New(inf)
	require.NoError(t, err)
	stopRole := build(inf, srv)
	require.NoError(t, srv.Start(t.Context()))
	stop := sync.OnceFunc(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Stop(ctx)
		stopRole(ctx)
		_ = inf.Close()
	})
	t.Cleanup(stop)
	return clusterNode{inf: inf, url: "http://" + srv.Addr().String(), stop: stop}
}

// bufferingProxy keeps an answer until much of it has arrived, unless the
// answer asks not to be buffered, which is what nginx does.
func bufferingProxy(t *testing.T, target string) string {
	p := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req, err := http.NewRequestWithContext(r.Context(), r.Method, target+r.URL.RequestURI(), r.Body)
		if err != nil {
			return
		}
		req.Header = r.Header.Clone()
		res, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer res.Body.Close()
		for k, v := range res.Header {
			w.Header()[k] = v
		}
		w.WriteHeader(res.StatusCode)
		_ = http.NewResponseController(w).Flush()
		at := 32 << 10
		if res.Header.Get("X-Accel-Buffering") == "no" {
			at = 0
		}
		var held []byte
		chunk := make([]byte, 4<<10)
		for {
			n, err := res.Body.Read(chunk)
			held = append(held, chunk[:n]...)
			if len(held) > at || err != nil {
				_, _ = w.Write(held)
				_ = http.NewResponseController(w).Flush()
				held = held[:0]
			}
			if err != nil {
				return
			}
		}
	}))
	t.Cleanup(func() {
		p.CloseClientConnections()
		p.Close()
	})
	return p.URL
}

// lag is the longest time an entry took from the gateway to this reader.
func lag(t *testing.T, s *stream) {
	t.Helper()
	var longest time.Duration
	entries := 0
	for _, line := range strings.Split(s.String(), "\n") {
		stamped, data, ok := strings.Cut(line, " data: ")
		if !ok || !strings.Contains(data, `"items"`) {
			continue
		}
		arrived, err := time.Parse(time.RFC3339Nano, stamped)
		require.NoError(t, err)
		var batch struct {
			Items []struct{ At time.Time } `json:"items"`
		}
		require.NoError(t, json.Unmarshal([]byte(data), &batch))
		for _, item := range batch.Items {
			longest, entries = max(longest, arrived.Sub(item.At)), entries+1
		}
	}
	require.Positive(t, entries)
	require.Less(t, longest, time.Second, "of %d entries", entries)
}

func TestMessageStreamAcrossNodes(t *testing.T) {
	parallel(t)
	if testing.Short() {
		t.Skip("runs several nodes and waits out a lease")
	}
	ns, err := natsserver.NewServer(&natsserver.Options{Host: "127.0.0.1", Port: natsserver.RANDOM_PORT, JetStream: true,
		StoreDir: t.TempDir(), NoLog: true, NoSigs: true})
	require.NoError(t, err)
	ns.Start()
	t.Cleanup(ns.Shutdown)
	require.True(t, ns.ReadyForConnections(10*time.Second))

	secret := base64.StdEncoding.EncodeToString([]byte("cluster-test-not-a-real-secret!!"))
	data := t.TempDir()
	env := func(name string, more ...string) []string {
		return append([]string{"AIIOT_DATA_DIR=" + data, "AIIOT_NODE__ID=" + name, "AIIOT_HTTP__LISTEN=127.0.0.1:0",
			"AIIOT_BUS__DRIVER=nats", "AIIOT_BUS__URLS=" + ns.ClientURL(), "AIIOT_LOG__LEVEL=error",
			"AIIOT_SECURITY__JWT_SECRET=" + secret, "AIIOT_SECURITY__MASTER_KEY=" + secret}, more...)
	}
	a := startNode(t, env("api"), func(inf *infra.Infra, srv *httpserver.Server) func(context.Context) {
		_, admin, err := api.Build(inf, nil, time.Now,
			api.WithDevicePlugins(product.NewPlugins(product.Checker{Config: inf.Config, Store: inf.Store, Log: inf.Log})))
		require.NoError(t, err)
		srv.Router().Mount(api.AdminPath, admin)
		return func(context.Context) {}
	})
	gatewayNode := func(name string) (clusterNode, string) {
		listen := freeAddr(t)
		return startNode(t, env(name, "AIIOT_DTU__LISTEN="+listen, "AIIOT_DTU__HEARTBEAT=1s"),
			func(inf *infra.Infra, srv *httpserver.Server) func(context.Context) {
				role, err := gateway.New(app.Host{Infra: inf, Router: srv.Router(), API: srv.API(), Metrics: prometheus.NewRegistry()})
				require.NoError(t, err)
				require.NoError(t, role.Start(t.Context()))
				return func(ctx context.Context) { _ = role.Stop(ctx) }
			}), listen
	}
	first, firstDTU := gatewayNode("gateway-1")
	_, secondDTU := gatewayNode("gateway-2")

	// An account, a gateway with a meter.
	tenant, _, err := iam.CreateTenant(t.Context(), a.inf.Store, iam.TenantSpec{Name: "Plant", Slug: "plant", AppKey: "plant-app"})
	require.NoError(t, err)
	jwt, err := a.inf.Config.Security.JWTSecretBytes()
	require.NoError(t, err)
	accounts, err := iam.New(iam.Options{Store: a.inf.Store, KV: a.inf.KV, Secret: jwt})
	require.NoError(t, err)
	const password = "cluster-test-password-1"
	_, err = accounts.CreateAccount(tenancy.WithTenant(t.Context(), tenant), iam.System,
		iam.NewAccount{Username: "plant.admin", Password: password, Role: iam.TenantAdmin})
	require.NoError(t, err)
	c := &console{t: t, base: a.url + "/api/admin/v1"}
	c.token = c.call(200, "POST", "/auth/login", map[string]any{"username": "plant.admin", "password": password})["access_token"].(string)
	gatewayProduct := c.call(201, "POST", "/products", map[string]any{"name": "Gateway", "key": "gateway-cluster",
		"category": "industrial_gateway", "protocol_config": json.RawMessage(dtuLink)})
	meterProduct := c.call(201, "POST", "/products", map[string]any{"name": "Meter", "category": "modbus_meter",
		"thing_model": json.RawMessage(dtuMeterModel), "protocol_config": json.RawMessage(dtuMeterTable)})
	id := c.call(201, "POST", "/devices", map[string]any{"product_id": gatewayProduct["id"], "device_key": "SN-C-1"})["id"].(string)
	c.call(201, "POST", "/devices", map[string]any{"product_id": meterProduct["id"], "device_key": "C1",
		"parent_id": id, "address": "1"})
	master, err := a.inf.Config.Security.MasterKeyBytes()
	require.NoError(t, err)
	key, err := device.SerialKey(master, "gateway-cluster", "SN-C-1")
	require.NoError(t, err)

	through := &console{t: t, token: c.token, base: bufferingProxy(t, a.url) + "/api/admin/v1"}
	watched := through.watch(id)

	run := func(address string) (stop func()) {
		d, err := sim.NewDTU(sim.DTUConfig{Address: address, Product: "gateway-cluster", Serial: "SN-C-1", Key: key,
			Meters: []*sim.Meter{sim.DefaultMeter(1, 11)}, Retry: 100 * time.Millisecond})
		require.NoError(t, err)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- d.Run(ctx) }()
		stop = sync.OnceFunc(func() {
			cancel()
			require.NoError(t, <-done)
		})
		t.Cleanup(stop)
		return stop
	}
	frames := func() int { return strings.Count(watched.String(), `"kind":"frame"`) }

	stop := run(firstDTU)
	watched.shows(t, `"kind":"hello"`, `"kind":"connect"`, `"kind":"property"`)

	// The device moves; its first node is gone before it arrives at the other.
	stop()
	watched.shows(t, `"kind":"disconnect"`)
	first.stop()
	seen, hellos := frames(), strings.Count(watched.String(), `"name":"hello"`)
	run(secondDTU)
	require.Eventually(t, func() bool {
		return frames() > seen+4 && strings.Count(watched.String(), `"name":"hello"`) > hellos
	}, 20*time.Second, 50*time.Millisecond, "%s", watched)
	time.Sleep(3 * time.Second)
	lag(t, watched)

	// The watching node dies: it says nothing more, and the lease runs out.
	spy, err := bus.Open(t.Context(), a.inf.Config.Bus, bus.Env{NodeID: "spy", DataDir: t.TempDir()})
	require.NoError(t, err)
	t.Cleanup(func() { _ = spy.Close() })
	var published atomic.Int64
	sub, err := spy.Subscribe("tap.data."+id, func(*bus.Msg) { published.Add(1) })
	require.NoError(t, err)
	t.Cleanup(func() { _ = sub.Unsubscribe() })
	require.Eventually(t, func() bool { return published.Load() > 0 }, 10*time.Second, 50*time.Millisecond)
	require.NoError(t, a.inf.Bus.Close())
	died := time.Now()
	require.Eventually(t, func() bool {
		before := published.Load()
		time.Sleep(3 * time.Second)
		return published.Load() == before
	}, 30*time.Second, 10*time.Millisecond, "the device is still captured")
	require.Less(t, time.Since(died), 22*time.Second, "a lease of 15 s")
}
