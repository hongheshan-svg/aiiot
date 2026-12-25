package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/session"
	"github.com/hongheshan-svg/aiiot/internal/gateway/token"

	wstransport "github.com/hongheshan-svg/aiiot/internal/gateway/transport/websocket"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"

	// What the server of the tests can run, as cmd/aiiotd names its plugins.
	_ "github.com/hongheshan-svg/aiiot/internal/capability/telemetry"
	_ "github.com/hongheshan-svg/aiiot/internal/category/aitoy"
	_ "github.com/hongheshan-svg/aiiot/internal/category/industrial"
	_ "github.com/hongheshan-svg/aiiot/internal/gateway/protocol/dtu"
	_ "github.com/hongheshan-svg/aiiot/internal/gateway/protocol/xiaozhi"
)

// meterModel has one property of every kind that a write treats differently.
const meterModel = `{"properties":[
	{"id":"volts","name":"Voltage","type":"float","access":"r","unit":"V"},
	{"id":"limit","type":"int","access":"rw","min":0,"max":100},
	{"id":"relay","type":"bool","access":"rw"},
	{"id":"mode","type":"enum","access":"rw","options":[{"value":"auto"},{"value":"manual"}]},
	{"id":"label","type":"string","access":"rw"},
	{"id":"extra","type":"json","access":"r"}],
	"services":[{"id":"reboot","input_schema":{"type":"object","properties":{"delay":{"type":"integer","minimum":0}},"additionalProperties":false}}]}`

// world is a tenant with its accounts, and another one that must see nothing of
// it.
type consoleWorld struct {
	t              *testing.T
	e              *apitest.Env
	f              tenantFixture
	boss, ops, eye admin
	stranger       admin
}

func newConsole(t *testing.T, s *store.Store) *consoleWorld {
	t.Helper()
	return newConsoleWith(t, s, apitest.Options{})
}

func newConsoleWith(t *testing.T, s *store.Store, o apitest.Options) *consoleWorld {
	t.Helper()
	e := apitest.New(t, s, o)
	w := &consoleWorld{t: t, e: e, f: newTenant(t, e, "acme")}
	other := newTenant(t, e, "other")
	account(t, e, w.f.id, "boss", iam.TenantAdmin)
	account(t, e, w.f.id, "ops", iam.Operator)
	account(t, e, w.f.id, "eye", iam.Viewer)
	account(t, e, other.id, "stranger", iam.TenantAdmin)
	w.boss, _ = signIn(t, e, "boss")
	w.ops, _ = signIn(t, e, "ops")
	w.eye, _ = signIn(t, e, "eye")
	w.stranger, _ = signIn(t, e, "stranger")
	return w
}

// product creates a product through the API and returns its id.
func (w *consoleWorld) product(in body) string {
	w.t.Helper()
	return expect(w.t, w.boss.do("POST", "/products", in), 201, "").String("id")
}

// register registers a device through the API and returns its id.
func (w *consoleWorld) register(in body) string {
	w.t.Helper()
	return expect(w.t, w.boss.do("POST", "/devices", in), 201, "").String("id")
}

func (w *consoleWorld) get(path string) apitest.Response {
	w.t.Helper()
	return expect(w.t, w.boss.do("GET", path, nil), 200, "")
}

// entries returns the entries of a list answer.
func entries(r apitest.Response) []map[string]any {
	out := []map[string]any{}
	list, _ := r.JSON["items"].([]any)
	for _, v := range list {
		out = append(out, v.(map[string]any))
	}
	return out
}

// refusedFields are the fields of a refusal, with their codes.
func refusedFields(r apitest.Response) map[string]string {
	out := map[string]string{}
	for _, f := range r.Fields() {
		name, code, _ := strings.Cut(f, ":")
		out[name] = code
	}
	return out
}

func field(list []map[string]any, name string) []any {
	out := []any{}
	for _, item := range list {
		out = append(out, item[name])
	}
	return out
}

func (w *consoleWorld) device(id string) *ent.Device {
	w.t.Helper()
	return w.e.Store.Client(w.f.ctx).Device.GetX(w.f.ctx, uuid.MustParse(id))
}

// report records values of a device as its session would.
func (w *consoleWorld) report(id string, at time.Time, values string) {
	w.t.Helper()
	w.reportReceived(id, at, time.Now(), values)
}

// reportReceived is report for a device whose clock says at when the server
// receives the report at received.
func (w *consoleWorld) reportReceived(id string, at, received time.Time, values string) {
	w.t.Helper()
	d := w.device(id)
	p := w.e.Store.Client(w.f.ctx).Product.GetX(w.f.ctx, d.ProductID)
	model, err := core.ParseThingModel(p.ThingModel)
	require.NoError(w.t, err)
	var report core.PropertyReport
	require.NoError(w.t, json.Unmarshal([]byte(values), &report.Values))
	report.At = at
	out := telemetry.Normalize(model, d.ID, report, received)
	require.Zero(w.t, out.Undeclared+out.Invalid+out.Future)
	series, err := tsdb.Open(w.f.ctx, config.TSDB{Driver: "store"}, tsdb.Env{Env: driver.Env{Logger: slog.New(slog.DiscardHandler)}, Store: w.e.Store})
	require.NoError(w.t, err)
	require.NoError(w.t, series.Write(w.f.ctx, out.Samples))
	ref := core.DeviceRef{TenantID: d.TenantID, ProductID: d.ProductID, DeviceID: d.ID}
	if d.ParentID != nil {
		ref.Via = *d.ParentID
	}
	_, err = telemetry.Record(w.f.ctx, w.e.Store, telemetry.NewRuleCache(w.e.Store, 0),
		ref, out.Current)
	require.NoError(w.t, err)
}

// node is a gateway node that serves devices over the bus of the API.
type node struct {
	w       *consoleWorld
	url     string
	adapter *gatewaytest.Adapter
}

func (w *consoleWorld) node() *node {
	w.t.Helper()
	signer, err := token.NewSigner(make([]byte, 32))
	require.NoError(w.t, err)
	n := &node{w: w, adapter: &gatewaytest.Adapter{Store: w.e.Store, Tokens: signer}}
	log := slog.New(slog.DiscardHandler)
	runtime, err := session.New(session.Deps{Store: w.e.Store, Bus: w.e.Bus, Metrics: prometheus.NewRegistry(), Log: log,
		Limits: session.Limits{MaxConnections: 10, HandshakeTimeout: 5 * time.Second, IdleTimeout: time.Minute,
			PresenceInterval: time.Minute, MaxFrameBytes: 64 << 10, ControlQueue: 64, MediaQueue: 64, WriteTimeout: 5 * time.Second}})
	require.NoError(w.t, err)
	router := chi.NewRouter()
	acceptor := runtime.Acceptor(n.adapter)
	n.adapter.Mount(router, protocol.Endpoints{Acceptor: acceptor,
		WebSocket: wstransport.Handler(acceptor, wstransport.Options{MaxFrameBytes: 64 << 10, PingInterval: 30 * time.Second, Log: log})})
	srv := httptest.NewServer(router)
	n.url = srv.URL
	w.t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		require.NoError(w.t, runtime.Drain(ctx))
		srv.Close()
	})
	return n
}

// connect connects a device and waits until the platform shows it online.
// answer is what it replies to a command.
func (n *node) connect(id string, answer func(core.Message) *core.ServiceReply) {
	t := n.w.t
	t.Helper()
	d := n.w.device(id)
	tok, err := n.adapter.Tokens.Issue(gatewaytest.Protocol, core.DeviceRef{TenantID: d.TenantID, ProductID: d.ProductID,
		DeviceID: d.ID, ClientID: "client-1", Epoch: core.Epoch(d.CredentialEpoch)}, time.Minute)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	c, _, err := gatewaytest.Dial(ctx, n.url, tok)
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			m, err := c.Recv(ctx)
			if err != nil {
				return
			}
			if reply := answer(m); reply != nil {
				switch m := m.(type) {
				case core.PropertySet:
					reply.ID, reply.Sub = m.ID, m.Sub
				case core.ServiceCall:
					reply.ID, reply.Sub = m.ID, m.Sub
				default:
					continue
				}
				if err := c.Send(ctx, *reply); err != nil {
					return
				}
			}
		}
	}()
	t.Cleanup(func() {
		cancel()
		_ = c.WS.CloseNow()
		<-done
	})
	require.Eventually(t, func() bool { return n.w.device(id).Online }, 10*time.Second, 10*time.Millisecond)
}

// thing creates a product of the test protocol, which the API does not offer,
// and a device of it.
func (w *consoleWorld) thing(key string) (product, device string) {
	w.t.Helper()
	c := w.e.Store.Client(w.f.ctx)
	p := c.Product.Create().SetKey(fmt.Sprintf("%s-%s", key, "product")).SetName(key).SetCategory("generic").
		SetProtocol(gatewaytest.Protocol).SetCapabilities([]string{}).SetProvisioning("preregistered").
		// The nodes of these tests serve plain HTTP.
		SetAllowPlaintextControl(true).
		SetThingModel(json.RawMessage(meterModel)).SaveX(w.f.ctx)
	d := c.Device.Create().SetProductID(p.ID).SetDeviceKey(key).SetStatus(entdevice.StatusActive).SaveX(w.f.ctx)
	return p.ID.String(), d.ID.String()
}
