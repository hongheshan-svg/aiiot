package telemetry

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb/storetsdb"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

var base = time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)

const gatewayModel = `{"properties":[
	{"id":"temperature","type":"float","access":"r"},
	{"id":"count","type":"int","access":"r"},
	{"id":"on","type":"bool","access":"rw"},
	{"id":"mode","type":"enum","access":"rw"},
	{"id":"label","type":"string","access":"r"},
	{"id":"config","type":"json","access":"r"}]}`

const meterModel = `{"properties":[{"id":"voltage","type":"float","access":"r"}]}`

// world is a tenant with a device and another one behind it, of another product.
type world struct {
	t            *testing.T
	store        *store.Store
	ctx          context.Context
	db           tsdb.Store
	product      *ent.Product
	meterProduct *ent.Product
	device       *ent.Device
	meter        *ent.Device
}

func newWorld(t *testing.T, s *store.Store) *world {
	t.Helper()
	w := &world{t: t, store: s, ctx: storetest.Tenant(t, s), db: storetsdb.New(s)}
	c := s.Client(w.ctx)
	product := func(name, model string) *ent.Product {
		return c.Product.Create().SetKey(uuid.NewString()).SetName(name).SetCategory("generic").SetProtocol("mqtt-thing").
			SetCapabilities([]string{Name}).SetThingModel(json.RawMessage(model)).SaveX(w.ctx)
	}
	w.product, w.meterProduct = product("Box", gatewayModel), product("Meter", meterModel)
	w.device = c.Device.Create().SetProductID(w.product.ID).SetDeviceKey("box").SetStatus("active").SaveX(w.ctx)
	w.meter = c.Device.Create().SetProductID(w.meterProduct.ID).SetDeviceKey("meter").SetStatus("active").
		SetParentID(w.device.ID).SetAddress("1").SaveX(w.ctx)
	return w
}

func ref(d *ent.Device) core.DeviceRef {
	return core.DeviceRef{TenantID: d.TenantID, ProductID: d.ProductID, DeviceID: d.ID, DeviceKey: d.DeviceKey}
}

// behind is ref for a device behind a gateway, as its session has it.
func behind(d *ent.Device) core.DeviceRef {
	r := ref(d)
	r.Via = *d.ParentID
	return r
}

// fakeSession has what the capability uses of a session.
type fakeSession struct {
	capability.Session // the rest must not be called
	device             core.DeviceRef
	product            *core.Product
	subs               map[string]core.DeviceRef
	meter              *core.Product // of those in subs

	mu     sync.Mutex
	closed bool
}

func (s *fakeSession) Device() core.DeviceRef { return s.device }
func (s *fakeSession) Product() *core.Product { return s.product }
func (s *fakeSession) Log() *slog.Logger      { return slog.New(slog.DiscardHandler) }
func (s *fakeSession) SubDevice(a string) (core.DeviceRef, *core.Product, bool) {
	d, ok := s.subs[a]
	return d, s.meter, ok
}

func (s *fakeSession) Close(core.CloseReason) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
}

func (w *world) session() *fakeSession {
	model, err := core.ParseThingModel(w.product.ThingModel)
	require.NoError(w.t, err)
	meter, err := core.ParseThingModel(w.meterProduct.ThingModel)
	require.NoError(w.t, err)
	return &fakeSession{device: ref(w.device), product: &core.Product{ID: w.product.ID, Model: model},
		meter: &core.Product{ID: w.meterProduct.ID, Model: meter}, subs: map[string]core.DeviceRef{"1": behind(w.meter)}}
}

func (w *world) capability(o Options, change ...func(*Deps)) *Capability {
	w.t.Helper()
	d := Deps{Store: w.store, TSDB: w.db, Metrics: prometheus.NewRegistry(), Options: o}
	for _, f := range change {
		f(&d)
	}
	c, err := New(d)
	require.NoError(w.t, err)
	return c
}

func (w *world) attach(c *Capability, s *fakeSession) capability.Handler {
	w.t.Helper()
	ctx, end := context.WithCancel(tenancy.WithTenant(context.Background(), s.device.TenantID))
	h, err := c.Attach(ctx, s)
	require.NoError(w.t, err)
	w.t.Cleanup(func() { end(); h.Close() })
	return h
}

// send is a whole session: it reports and ends, which writes everything.
func (w *world) send(c *Capability, reports ...core.PropertyReport) {
	w.t.Helper()
	h := w.attach(c, w.session())
	for _, r := range reports {
		h.Handle(w.ctx, r)
	}
	h.Close()
}

// report builds a report; pairs are property ids and JSON values.
func report(at time.Duration, pairs ...string) core.PropertyReport {
	r := core.PropertyReport{At: base.Add(at), Values: map[string]json.RawMessage{}}
	for i := 0; i < len(pairs); i += 2 {
		r.Values[pairs[i]] = json.RawMessage(pairs[i+1])
	}
	return r
}

// series lists the samples of a property, as "value/quality".
func (w *world) series(d *ent.Device, property string) []string {
	w.t.Helper()
	samples, err := w.db.Read(w.ctx, tsdb.Series{Device: d.ID, Property: property}, tsdb.Range{}, tsdb.OldestFirst, tsdb.MaxRead)
	require.NoError(w.t, err)
	out := []string{}
	for _, s := range samples {
		v := "-"
		switch {
		case s.Value != nil:
			b, _ := json.Marshal(*s.Value)
			v = string(b)
		case s.Text != nil:
			v = *s.Text
		}
		if s.Quality != "" {
			v += "/" + string(s.Quality)
		}
		out = append(out, v)
	}
	return out
}

// latest maps the properties of a device to "value/quality".
func (w *world) latest(d *ent.Device) map[string]string {
	w.t.Helper()
	list, err := telemetry.Latest(w.ctx, w.store, d.ID)
	require.NoError(w.t, err)
	out := map[string]string{}
	for _, v := range list {
		out[v.Property] = string(v.Value)
		if v.Quality != "" {
			out[v.Property] += "/" + string(v.Quality)
		}
	}
	return out
}

// count reads a counter.
func count(t *testing.T, c prometheus.Collector) float64 {
	t.Helper()
	r := prometheus.NewRegistry()
	require.NoError(t, r.Register(c))
	families, err := r.Gather()
	require.NoError(t, err)
	require.Len(t, families, 1)
	return families[0].GetMetric()[0].GetCounter().GetValue()
}

func (w *world) dropped(c *Capability, reason string) float64 {
	return count(w.t, c.metrics.dropped.WithLabelValues(reason))
}
