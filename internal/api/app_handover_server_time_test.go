package api_test

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

// skewed reports from a device whose clock is off by skew.
func (x *handover) skewed(id, volts string, skew time.Duration) {
	time.Sleep(5 * time.Millisecond)
	now := time.Now().UTC().Truncate(time.Millisecond)
	x.w.reportReceived(id, now.Add(skew), now, `{"volts":`+volts+`,"relay":true}`)
	time.Sleep(5 * time.Millisecond)
}

// member adds a user with a member's binding to a device.
func (x *handover) member(email, deviceID string) app {
	r := register(x.t, app{e: x.w.e, key: x.w.f.appKey}, email)
	x.w.e.Store.Client(x.w.f.ctx).DeviceBinding.Create().SetDeviceID(uuid.MustParse(deviceID)).
		SetUserID(uuid.MustParse(r.Object("user")["id"].(string))).SetRole("member").ExecX(x.w.f.ctx)
	return app{e: x.w.e, key: x.w.f.appKey}.as(r)
}

// ownGateway is a second gateway of the first user.
func (x *handover) ownGateway() string {
	product := x.w.device(x.g).ProductID.String()
	k := x.w.register(body{"product_id": product, "device_key": "k"})
	x.keys[k] = "k"
	x.claim(x.first, k)
	return k
}

func TestAppAccessStart(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		x := newHandover(t, s)
		k := x.ownGateway()
		late := x.member("late@example.com", k)
		both := x.member("both@example.com", k)
		// The second member was at the first gateway all along.
		db := x.w.e.Store.Client(x.w.f.ctx)
		bound := db.DeviceBinding.Query().Where(devicebinding.RoleEQ(devicebinding.RoleMember)).Order(devicebinding.ByID()).AllX(x.w.f.ctx)
		db.DeviceBinding.Create().SetDeviceID(uuid.MustParse(x.g)).SetUserID(bound[len(bound)-1].UserID).
			SetRole(devicebinding.RoleMember).SetCreatedAt(x.beforeAll).ExecX(x.w.f.ctx)
		require.Equal(t, 404, late.do("GET", "/devices/"+x.m, nil).Status)
		x.report(x.m, "252.5") // before the late member can see the meter

		x.move(x.m, k, "1")

		// The member who had no access before sees nothing earlier; the name is
		// the owner's current one and may show.
		require.Empty(t, x.history(late, x.m, ""))
		require.Empty(t, list(expect(t, late.do("GET", "/alarms", nil), 200, "")))
		require.Empty(t, list(expect(t, late.do("GET", "/devices/"+x.m+"/sessions", nil), 200, "")))
		shown := expect(t, late.do("GET", "/devices/"+x.m, nil), 200, "")
		require.Empty(t, shown.JSON["values"])
		require.EqualValues(t, 0, shown.JSON["active_alarms"])
		require.Empty(t, expect(t, late.do("GET", "/devices/"+x.m+"/shadow", nil), 200, "").Object("reported"))
		// Those who had it without a gap keep it, members and owner alike.
		for _, who := range []app{x.first, both} {
			require.Len(t, x.history(who, x.m, ""), 2)
			require.Len(t, list(expect(t, who.do("GET", "/devices/"+x.m+"/alarms", nil), 200, "")), 1)
			require.Len(t, list(expect(t, who.do("GET", "/devices/"+x.m+"/sessions", nil), 200, "")), 1)
		}
		// And so it stays through a further move.
		x.move(x.m, x.g, "1")
		require.Len(t, x.history(both, x.m, ""), 2)
		require.Len(t, x.history(x.first, x.m, ""), 2)
	})
}

func TestAppDeviceClock(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		x := newHandover(t, s)
		// Fast under the old holder.
		x.skewed(x.o, "253.5", 8*time.Minute)
		expect(t, x.first.do("DELETE", "/devices/"+x.o+"/binding", nil), 204, "")
		time.Sleep(5 * time.Millisecond)
		x.claim(x.next, x.o)
		x.nothing(x.next, []string{x.o}, leftName, leftVolts, "253.5")

		// Slow under the new one: it is live all the same.
		x.skewed(x.o, "280", -2*time.Minute)
		require.Len(t, list(expect(t, x.next.do("GET", "/devices/"+x.o+"/alarms", nil), 200, "")), 1)
		require.Len(t, list(expect(t, x.next.do("GET", "/alarms", nil), 200, "")), 1)
		detail := expect(t, x.next.do("GET", "/devices/"+x.o, nil), 200, "")
		require.EqualValues(t, 1, detail.JSON["active_alarms"])
		require.Len(t, detail.JSON["values"], 2)
		require.EqualValues(t, 280, expect(t, x.next.do("GET", "/devices/"+x.o+"/shadow", nil), 200, "").Object("reported")["volts"])
		require.Len(t, x.history(x.next, x.o, ""), 1)
		require.Len(t, x.history(x.next, x.o, "&width=3600"), 1)
	})
}

// A report that the server received before the device changed hands, and records
// after, is nobody's.
func TestAppReportInFlight(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		x := newHandover(t, s)
		received := time.Now().UTC().Truncate(time.Millisecond)
		time.Sleep(5 * time.Millisecond)
		expect(t, x.first.do("DELETE", "/devices/"+x.g+"/binding", nil), 204, "")
		x.claim(x.next, x.g)
		x.w.reportReceived(x.m, received, received, `{"volts":290.4375}`)
		x.nothing(x.next, []string{x.m}, leftName, "290.4375")
		db := x.w.e.Store.Client(x.w.f.ctx)
		for _, a := range db.Alarm.Query().AllX(x.w.f.ctx) {
			require.False(t, a.Active && a.DeviceID == uuid.MustParse(x.m), "an alarm is left")
		}
	})
}

// A gateway with very many devices behind it.
func TestAppManyChildren(t *testing.T) {
	parallel(t)
	const many = 2000
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newConsole(t, s)
		x := &handover{t: t, w: w, keys: map[string]string{}}
		u := app{e: w.e, key: w.f.appKey}
		u = u.as(register(t, u, "many@example.com"))
		gateways := w.product(body{"name": "DTU", "category": "industrial_gateway"})
		meters := w.product(body{"name": "Meter", "category": "modbus_meter", "thing_model": json.RawMessage(meterModel)})
		expect(t, w.boss.do("POST", "/alarm-rules", body{"product_id": meters, "property": "volts",
			"comparison": ">", "threshold": 240, "severity": "critical"}), 201, "")
		g := w.register(body{"product_id": gateways, "device_key": "g"})
		db := w.e.Store.Client(w.f.ctx)
		ids := make([]uuid.UUID, many)
		for i := range ids {
			ids[i] = db.Device.Create().SetProductID(uuid.MustParse(meters)).SetDeviceKey(fmt.Sprint("k", i)).
				SetAddress(fmt.Sprint(i)).SetParentID(uuid.MustParse(g)).SaveX(w.f.ctx).ID
		}
		x.claim(u, g)
		// Each put behind the gateway at a time of its own.
		for i, id := range ids {
			db.Device.UpdateOneID(id).SetParentSince(time.Now().UTC().Add(time.Duration(i-many) * time.Microsecond)).ExecX(w.f.ctx)
		}
		time.Sleep(5 * time.Millisecond)
		for _, id := range []uuid.UUID{ids[0], ids[many/2], ids[many-1]} {
			x.report(id.String(), "250")
		}
		for _, path := range []string{"/devices", "/devices/" + g, "/alarms", "/devices/" + g + "/alarms",
			"/devices/" + g + "/children", "/devices/" + ids[0].String()} {
			require.Equal(t, 200, u.do("GET", path, nil).Status, path)
		}
		require.Len(t, list(u.do("GET", "/alarms", nil)), 3)
		require.Len(t, list(u.do("GET", "/devices/"+g+"/alarms", nil)), 3)
		require.EqualValues(t, 3, expect(t, u.do("GET", "/devices/"+g, nil), 200, "").JSON["active_alarms"])
		expect(t, u.do("DELETE", "/devices/"+g+"/binding", nil), 204, "")
		require.Empty(t, list(u.do("GET", "/alarms", nil)))
	})
}

// What is bound stays bound, so it is not answered with a failure.
func TestAppBindAnswersWhatCannotBeRendered(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		x := newHandover(t, s)
		expect(t, x.first.do("DELETE", "/devices/"+x.o+"/binding", nil), 204, "")
		x.w.e.Store.Client(x.w.f.ctx).Product.UpdateOneID(x.w.device(x.o).ProductID).
			SetThingModel(json.RawMessage(`{"properties":1}`)).ExecX(x.w.f.ctx)
		x.claim(x.next, x.o)
	})
}

// Data that a device has buffered is as old as its own time says, or newer: what
// was measured under the previous holder does not reach the next.
func TestAppBufferedData(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		x := newHandover(t, s)
		time.Sleep(5 * time.Millisecond)
		measured := time.Now().UTC().Truncate(time.Millisecond)
		time.Sleep(5 * time.Millisecond)
		expect(t, x.first.do("DELETE", "/devices/"+x.g+"/binding", nil), 204, "")
		time.Sleep(5 * time.Millisecond)
		x.claim(x.next, x.g)

		d := x.w.device(x.m)
		db := x.w.e.Store.Client(x.w.f.ctx)
		model, err := core.ParseThingModel(db.Product.GetX(x.w.f.ctx, d.ProductID).ThingModel)
		require.NoError(t, err)
		series, err := tsdb.Open(x.w.f.ctx, config.TSDB{Driver: "store"},
			tsdb.Env{Env: driver.Env{Logger: slog.New(slog.DiscardHandler)}, Store: x.w.e.Store})
		require.NoError(t, err)
		out := telemetry.Normalize(model, d.ID, core.PropertyReport{At: measured, Backfill: true,
			Values: map[string]json.RawMessage{"volts": json.RawMessage("299")}}, time.Now())
		require.NoError(t, series.Write(x.w.f.ctx, out.Samples))
		_, err = telemetry.Record(x.w.f.ctx, x.w.e.Store, telemetry.NewRuleCache(x.w.e.Store, 0),
			core.DeviceRef{TenantID: d.TenantID, ProductID: d.ProductID, DeviceID: d.ID, Via: *d.ParentID}, out.Current)
		require.NoError(t, err)
		x.nothing(x.next, []string{x.m}, leftName, "299")
	})
}
