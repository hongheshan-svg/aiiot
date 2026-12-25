package api_test

import (
	"encoding/json"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

// Reports, binds, unbinds and moves at once: no report fails, no request fails,
// and no alarm of an earlier holding goes on.
func TestStressHandover(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	parallel(t)
	x := newHandover(t, storetest.NewPostgres(t))
	w := x.w
	db := w.e.Store.Client(w.f.ctx)
	d := w.device(x.m)
	model, err := core.ParseThingModel(db.Product.GetX(w.f.ctx, d.ProductID).ThingModel)
	require.NoError(t, err)
	ref := core.DeviceRef{TenantID: d.TenantID, ProductID: d.ProductID, DeviceID: d.ID, Via: *d.ParentID}

	var stop atomic.Bool
	var reports, failed atomic.Int64
	var first sync.Once
	var wg sync.WaitGroup
	for k := range 4 {
		wg.Go(func() {
			cache := telemetry.NewRuleCache(w.e.Store, time.Minute)
			for i := k; !stop.Load(); i++ {
				v := "250"
				if i%3 == 0 {
					v = "10"
				}
				r := core.PropertyReport{At: time.Now(), Values: map[string]json.RawMessage{"volts": json.RawMessage(v)}}
				out := telemetry.Normalize(model, d.ID, r, r.At)
				if _, err := telemetry.Record(w.f.ctx, w.e.Store, cache, ref, out.Current); err != nil {
					failed.Add(1)
					first.Do(func() { t.Log("report:", err) })
				}
				reports.Add(1)
			}
		})
	}
	refused := map[string]int{}
	note := func(what string, status int, raw []byte) {
		if status >= 500 {
			refused[what+" "+strconv.Itoa(status)]++
		}
	}
	old := 0
	check := func() {
		now := db.Device.GetX(w.f.ctx, d.ID)
		if now.HeldSince != nil && db.Alarm.Query().Where(alarm.DeviceID(d.ID), alarm.Active(true),
			alarm.FirstAtLT(now.HeldSince.Truncate(time.Millisecond))).ExistX(w.f.ctx) {
			old++
		}
	}
	move := func(to string) {
		r := w.boss.do("PUT", "/devices/"+x.m+"/parent", body{"parent_id": to, "address": "1", "confirm": "m"})
		note("move", r.Status, r.Raw)
		check()
	}
	// x.next holds h throughout; x.first takes and leaves g.
	k := uuid.MustParse(x.g).String()
	expect(t, x.first.do("DELETE", "/devices/"+k+"/binding", nil), 204, "")
	for range 40 {
		code := w.boss.do("POST", "/devices/"+x.g+"/claim-code", body{}).String("code")
		r := x.first.do("POST", "/devices/bind", body{"activation_code": code})
		note("bind", r.Status, r.Raw)
		check()
		move(x.h)
		time.Sleep(5 * time.Millisecond)
		check()
		move(x.g)
		r = x.first.do("DELETE", "/devices/"+x.g+"/binding", nil)
		note("unbind", r.Status, r.Raw)
		check()
	}
	stop.Store(true)
	wg.Wait()
	t.Logf("%d reports", reports.Load())
	require.Zero(t, failed.Load(), "reports failed")
	require.Empty(t, refused)
	require.Zero(t, old, "alarms of an earlier holding went on")
}
