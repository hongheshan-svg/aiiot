package telemetry

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb/storetsdb"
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
			SetCapabilities([]string{"telemetry"}).SetThingModel(json.RawMessage(model)).SaveX(w.ctx)
	}
	w.product, w.meterProduct = product("Box", gatewayModel), product("Meter", meterModel)
	w.device = c.Device.Create().SetProductID(w.product.ID).SetDeviceKey("box").SetStatus("active").SaveX(w.ctx)
	w.meter = c.Device.Create().SetProductID(w.meterProduct.ID).SetDeviceKey("meter").SetStatus("active").
		SetParentID(w.device.ID).SetAddress("1").SaveX(w.ctx)
	return w
}

func ref(d *ent.Device) core.DeviceRef {
	r := core.DeviceRef{TenantID: d.TenantID, ProductID: d.ProductID, DeviceID: d.ID, DeviceKey: d.DeviceKey}
	if d.ParentID != nil {
		r.Via = *d.ParentID
	}
	return r
}

// send records reports the way one flush of a session does.
func (w *world) send(rules *RuleCache, reports ...core.PropertyReport) Changes {
	w.t.Helper()
	var samples []tsdb.Sample
	var devices []*ent.Device
	current := map[uuid.UUID][]Current{}
	for _, r := range reports {
		d := w.device
		if r.Sub != "" {
			d = w.children()[r.Sub]
		}
		model, err := core.ParseThingModel(w.store.Client(w.ctx).Product.GetX(w.ctx, d.ProductID).ThingModel)
		require.NoError(w.t, err)
		n := Normalize(model, d.ID, r, time.Now())
		samples = append(samples, n.Samples...)
		if _, ok := current[d.ID]; !ok {
			devices = append(devices, d)
		}
		current[d.ID] = append(current[d.ID], n.Current...)
	}
	require.NoError(w.t, w.db.Write(w.ctx, samples))
	var total Changes
	for _, d := range devices {
		c, err := Record(w.ctx, w.store, rules, ref(d), current[d.ID])
		require.NoError(w.t, err)
		total.Raised += c.Raised
		total.Cleared += c.Cleared
	}
	return total
}

func (w *world) children() map[string]*ent.Device {
	out := map[string]*ent.Device{}
	for _, d := range w.store.Client(w.ctx).Device.Query().AllX(w.ctx) {
		if d.ParentID != nil {
			out[d.Address] = d
		}
	}
	return out
}

func (w *world) rules() *RuleCache { return NewRuleCache(w.store, time.Minute) }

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
	list, err := Latest(w.ctx, w.store, d.ID)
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
