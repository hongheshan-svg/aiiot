package dtu_test

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/device/devicetest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol/dtu"
	"github.com/hongheshan-svg/aiiot/internal/gateway/session"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/bus/natsbus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/kv/memkv"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

const wait = 15 * time.Second

// meterTable is the point table of the simulator's default meter.
const meterTable = `{
 "points": [
  {"id":"voltage","function":3,"address":0,"type":"uint16","scale":0.1},
  {"id":"current","function":3,"address":1,"type":"uint16","scale":0.01},
  {"id":"energy","function":3,"address":2,"type":"uint32"},
  {"id":"power","function":3,"address":4,"type":"float32"},
  {"id":"setpoint","function":3,"address":10,"type":"uint16","scale":0.1,"access":"rw","min":0,"max":100},
  {"id":"flag","function":3,"address":10,"type":"bool","bit":15,"access":"rw"},
  {"id":"relay","function":1,"address":0,"type":"bool","access":"rw"},
  {"id":"temperature","function":4,"address":0,"type":"int16","scale":0.1},
  {"id":"unmapped","function":3,"address":99,"type":"uint16","access":"rw"}
 ],
 "poll_groups": [{"name":"fast","interval":"500ms","points":["voltage","current","energy","power","setpoint","flag","relay","temperature"]}]
}`

const fastLink = `{"link":{"response_timeout":"300ms","retries":1,"quiet_time":"100ms","request_gap":"0s","backoff_initial":"600ms","backoff_max":"1200ms"}}`

type world struct {
	t       *testing.T
	store   *store.Store
	ctx     context.Context
	bus     bus.Bus
	gateway *ent.Product
	meters  *ent.Product
	master  []byte
	address string
	secure  string // the address of the TLS listener, if there is one
	metrics *prometheus.Registry
	runtime *session.Runtime
	client  *downlink.Client

	mu       sync.Mutex
	received []core.Message
	at       []time.Time
}

type settings struct {
	idle time.Duration
	dtu  config.DTU
}

func defaults() settings {
	return settings{idle: time.Minute, dtu: config.DTU{
		Listen: "127.0.0.1:0", HelloTimeout: 2 * time.Second, ClockWindow: time.Minute, Heartbeat: time.Second,
		ReloadInterval: time.Second, ConnectionsPerSource: 100, MaxOpening: 100,
	}}
}

func newWorld(t *testing.T, s *store.Store, o settings) *world {
	t.Helper()
	b, err := bus.Open(t.Context(), config.Bus{Driver: config.BusEmbedded}, bus.Env{NodeID: "test", DataDir: t.TempDir()})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	keys, err := kv.Open(t.Context(), config.KV{Driver: config.KVMemory}, kv.Env{})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, keys.Close()) })
	master := make([]byte, 32)
	_, err = rand.Read(master)
	require.NoError(t, err)
	w := &world{t: t, store: s, ctx: storetest.Tenant(t, s), bus: b, master: master, metrics: prometheus.NewRegistry(),
		client: downlink.NewClient(b, downlink.WithStore(s))}
	// The listener of these tests is plain, and they write over it.
	w.gateway = w.product("gw", fastLink, "probe").Update().SetAllowPlaintextControl(true).SaveX(w.ctx)
	w.meters = w.product("meter", meterTable, "probe")

	cfg := &config.Config{DTU: o.dtu}
	cfg.Gateway.IdleTimeout = o.idle
	cfg.Security.MasterKey = config.Secret(base64.StdEncoding.EncodeToString(master))
	log := slog.New(slog.DiscardHandler)
	if testing.Verbose() {
		log = slog.New(slog.NewTextHandler(t.Output(), nil))
	}
	adapter, err := dtu.New(protocol.Env{Infra: &infra.Infra{Config: cfg, Store: s, KV: keys, Log: log}, Log: log, Metrics: w.metrics})
	require.NoError(t, err)
	probe := &gatewaytest.Capability{Called: "probe", SubDevices: true, OnHandle: func(_ context.Context, _ capability.Session, m core.Message) {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.received, w.at = append(w.received, m), append(w.at, time.Now())
	}}
	w.runtime, err = session.New(session.Deps{Store: s, Bus: b, Metrics: prometheus.NewRegistry(), Log: log,
		Capabilities: []capability.Capability{probe},
		Limits: session.Limits{MaxConnections: 100, HandshakeTimeout: wait, IdleTimeout: o.idle, PresenceInterval: time.Minute,
			MaxFrameBytes: 64 << 10, ControlQueue: 64, MediaQueue: 64, WriteTimeout: wait}})
	require.NoError(t, err)
	adapter.Mount(chi.NewRouter(), protocol.Endpoints{Acceptor: w.runtime.Acceptor(adapter)})
	runner := adapter.(protocol.Runner)
	require.NoError(t, runner.Start(t.Context()))
	w.address = dtu.Address(adapter)
	if o.dtu.TLS.Listen != "" {
		w.secure = dtu.TLSAddress(adapter)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		defer cancel()
		require.NoError(t, runner.Stop(ctx))
		require.NoError(t, w.runtime.Drain(ctx))
	})
	return w
}

func (w *world) product(name, cfg string, capabilities ...string) *ent.Product {
	create := w.store.Client(w.ctx).Product.Create().SetKey(name + "-" + uuid.NewString()[:8]).SetName(name).
		SetCategory("generic").SetProtocol(dtu.Name).SetProvisioning(category.ProvisioningPreregistered).
		SetProtocolConfig(json.RawMessage(cfg))
	if len(capabilities) > 0 {
		create.SetCapabilities(capabilities)
	}
	return create.SaveX(w.ctx)
}

func (w *world) register(p *ent.Product, key string, parent *ent.Device, address string) *ent.Device {
	w.t.Helper()
	in := device.Registration{ProductID: p.ID, Key: key}
	if parent != nil {
		in.ParentID, in.Address = &parent.ID, address
	}
	d, err := device.New(w.store, nil, devicetest.Options()).Register(w.ctx, in)
	require.NoError(w.t, err)
	return w.get(d.ID)
}

func (w *world) get(id uuid.UUID) *ent.Device { return w.store.Client(w.ctx).Device.GetX(w.ctx, id) }

func (w *world) key(p *ent.Product, serial string) []byte {
	k, err := device.SerialKey(w.master, p.Key, serial)
	require.NoError(w.t, err)
	return k
}

// dtu runs a simulated DTU until the test ends.
func (w *world) dtu(serial string, meters ...*sim.Meter) *sim.DTU {
	w.t.Helper()
	return w.run(sim.DTUConfig{Address: w.address, Product: w.gateway.Key, Serial: serial,
		Key: w.key(w.gateway, serial), Meters: meters, Retry: 100 * time.Millisecond})
}

// run runs a simulated DTU until the test ends.
func (w *world) run(c sim.DTUConfig) *sim.DTU {
	w.t.Helper()
	d, err := sim.NewDTU(c)
	require.NoError(w.t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	w.t.Cleanup(func() {
		cancel()
		require.NoError(w.t, <-done)
	})
	return d
}

func (w *world) eventually(what string, f func() bool) {
	w.t.Helper()
	require.Eventually(w.t, f, wait, 10*time.Millisecond, what)
}

// messages returns those received since from.
func (w *world) messages(from int) []core.Message {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]core.Message(nil), w.received[from:]...)
}

func (w *world) mark() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.received)
}

// report returns the latest value and quality of a property of the meter at sub.
func (w *world) report(from int, sub, property string) (value string, quality core.Quality, found bool) {
	for _, m := range w.messages(from) {
		r, ok := m.(core.PropertyReport)
		if !ok || r.Sub != sub {
			continue
		}
		if v, ok := r.Values[property]; ok {
			value, quality, found = string(v), "", true
		}
		if q, ok := r.Quality[property]; ok {
			value, quality, found = "", q, true
		}
	}
	return value, quality, found
}

func (w *world) presence(from int, sub string) (online, found bool) {
	for _, m := range w.messages(from) {
		if p, ok := m.(core.Presence); ok && p.Sub == sub {
			online, found = p.Online, true
		}
	}
	return online, found
}

func (w *world) counter(name string) float64 {
	families, err := w.metrics.Gather()
	require.NoError(w.t, err)
	total := 0.0
	for _, f := range families {
		if f.GetName() == name {
			for _, m := range f.GetMetric() {
				total += m.GetCounter().GetValue()
			}
		}
	}
	return total
}

// opening sends one line and returns the answer.
func (w *world) opening(line []byte) (sim.DTUAnswer, net.Conn) {
	w.t.Helper()
	c, err := net.Dial("tcp", w.address)
	require.NoError(w.t, err)
	w.t.Cleanup(func() { _ = c.Close() })
	require.NoError(w.t, c.SetDeadline(time.Now().Add(wait)))
	_, err = c.Write(line)
	require.NoError(w.t, err)
	answer, err := bufio.NewReader(c).ReadBytes('\n')
	require.NoError(w.t, err)
	var a sim.DTUAnswer
	require.NoError(w.t, json.Unmarshal(answer, &a))
	return a, c
}

func nonce() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
