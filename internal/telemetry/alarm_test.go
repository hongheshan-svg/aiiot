package telemetry

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func (c *Changes) add(d Changes) {
	c.Raised += d.Raised
	c.Cleared += d.Cleared
}

func (w *world) rule(change func(*Rule)) *ent.AlarmRule {
	w.t.Helper()
	clear := 70.0
	in := Rule{ProductID: w.product.ID, Property: "temperature", Comparison: ">", Threshold: 80, ClearThreshold: &clear}
	if change != nil {
		change(&in)
	}
	r, err := CreateRule(w.ctx, w.store, in)
	require.NoError(w.t, err)
	return r
}

// alarms lists the alarms, oldest first, as "state value count".
func (w *world) alarms() []string {
	w.t.Helper()
	list, err := Alarms(w.ctx, w.store, false, uuid.Nil, 100)
	require.NoError(w.t, err)
	out := make([]string, len(list))
	for i, a := range list {
		state := "cleared"
		if a.Active {
			state = "active"
		}
		out[len(list)-1-i] = fmt.Sprintf("%s %v %d", state, a.Value, a.Count)
	}
	return out
}

func TestAlarmLife(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		w.rule(nil)
		c := w.rules()
		var total Changes
		n := 0
		temp := func(v string) core.PropertyReport {
			n++
			return report(time.Duration(n)*time.Second, "temperature", v)
		}

		total.add(w.send(c, temp("79"), temp("80")))
		require.Empty(t, w.alarms())
		total.add(w.send(c, temp("81")))
		require.Equal(t, []string{"active 81 1"}, w.alarms())
		first := s.Client(w.ctx).Alarm.Query().OnlyX(w.ctx)
		require.Equal(t, base.Add(3*time.Second), first.FirstAt.UTC())

		bad := temp("0")
		bad.Quality = map[string]core.Quality{"temperature": core.QualityBad}
		backfilled := temp("0")
		backfilled.Backfill = true
		// Still high, then between the thresholds, data that must not count.
		total.add(w.send(c, temp("90"), bad, backfilled, temp("75"), temp("70"), report(2*time.Second, "temperature", "0"),
			temp(`"nonsense"`), temp("85")))
		require.Equal(t, []string{"active 81 3"}, w.alarms())
		last := s.Client(w.ctx).Alarm.GetX(w.ctx, first.ID)
		require.Equal(t, base.Add(time.Duration(n)*time.Second), last.LastAt.UTC())
		// The same value again does not count.
		total.add(w.send(c, report(time.Duration(n)*time.Second, "temperature", "85")))
		require.Equal(t, []string{"active 81 3"}, w.alarms())

		acked, err := Acknowledge(w.ctx, s, first.ID, "ann")
		require.NoError(t, err)
		require.True(t, acked.Active, "acknowledging does not clear")
		total.add(w.send(c, temp("69.9")))
		require.Equal(t, []string{"cleared 81 3"}, w.alarms())
		again, err := Acknowledge(w.ctx, s, first.ID, "bob")
		require.NoError(t, err)
		require.Equal(t, "ann", again.AcknowledgedBy)
		require.NotNil(t, again.ClearedAt)

		// Raised and cleared within one batch, then raised: each a new alarm.
		total.add(w.send(c, temp("82"), temp("83"), temp("60"), temp("84")))
		require.Equal(t, []string{"cleared 81 3", "cleared 82 2", "active 84 1"}, w.alarms())
		active, err := Alarms(w.ctx, s, true, uuid.Nil, 10)
		require.NoError(t, err)
		require.Len(t, active, 1)
		require.Nil(t, active[0].AcknowledgedAt)
		require.Equal(t, Changes{Raised: 3, Cleared: 2}, total)

		// The database itself refuses a second active one.
		a := active[0]
		err = s.Client(w.ctx).Alarm.Create().SetRuleID(*a.RuleID).SetDeviceID(a.DeviceID).SetProperty(a.Property).
			SetSeverity("info").SetFirstAt(base).SetLastAt(base).SetValue(1).Exec(w.ctx)
		require.True(t, store.IsDuplicate(err), "%v", err)
	})
}

func TestRuleScopes(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		low := w.rule(func(r *Rule) {
			r.ProductID, r.DeviceID, r.Property, r.Comparison, r.Threshold, r.ClearThreshold = w.meterProduct.ID, &w.meter.ID, "voltage", "<=", 200, nil
		})
		w.rule(func(r *Rule) { r.Property, r.Disabled = "count", true })
		w.rule(func(r *Rule) { r.Property, r.Comparison, r.Threshold, r.ClearThreshold = "on", ">=", 1, nil })
		other := s.Client(w.ctx).Device.Create().SetProductID(w.meterProduct.ID).SetDeviceKey("other").
			SetParentID(w.device.ID).SetAddress("2").SaveX(w.ctx)
		c := w.rules()
		send := func(at time.Duration, voltage string) {
			one, two := report(at, "voltage", voltage), report(at, "voltage", voltage)
			one.Sub, two.Sub = "1", "2"
			w.send(c, one, two, report(at, "count", "100", "on", "true"))
		}
		send(time.Second, "200")
		require.Equal(t, []string{"active 200 1", "active 1 1"}, sorted(w.alarms()))
		send(2*time.Second, "200.5")
		require.Equal(t, []string{"cleared 200 1", "active 1 2"}, sorted(w.alarms()))

		// Deleting a rule keeps its alarms and ends the active ones.
		send(3*time.Second, "100")
		require.NoError(t, DeleteRule(w.ctx, s, low.ID))
		require.True(t, ent.IsNotFound(DeleteRule(w.ctx, s, low.ID)))
		require.Equal(t, 3, s.Client(w.ctx).Alarm.Query().CountX(w.ctx))
		require.Len(t, mustActive(w), 1)

		// A cache that still has the deleted rule goes on with the others.
		c = w.rules()
		gone := w.rule(func(r *Rule) { r.Comparison, r.Threshold, r.ClearThreshold = "<", 0, nil })
		w.send(c, report(4*time.Second, "temperature", "5"))
		require.NoError(t, DeleteRule(w.ctx, s, gone.ID))
		w.send(c, report(5*time.Second, "temperature", "-5"))
		require.Equal(t, "-5", w.latest(w.device)["temperature"])
		require.Equal(t, 3, s.Client(w.ctx).Alarm.Query().CountX(w.ctx))

		// Deleting a device takes its rules, alarms and state with it.
		s.Client(w.ctx).Device.DeleteOneID(w.meter.ID).ExecX(w.ctx)
		s.Client(w.ctx).Device.DeleteOneID(other.ID).ExecX(w.ctx)
		s.Client(w.ctx).Device.DeleteOneID(w.device.ID).ExecX(w.ctx)
		require.Zero(t, s.Client(w.ctx).Alarm.Query().CountX(w.ctx))
		require.Zero(t, s.Client(w.ctx).TelemetryState.Query().CountX(w.ctx))
		// The time series do not depend on the device; see tsdb.Store.DeleteDevice.
		require.NotZero(t, s.Client(w.ctx).TelemetrySample.Query().CountX(w.ctx))
	})
}

// sorted puts the alarm of the meter first: alarms of one batch of reports may
// be listed either way.
func sorted(alarms []string) []string {
	slices.SortFunc(alarms, func(a, b string) int {
		return cmp.Compare(strings.Fields(b)[1], strings.Fields(a)[1])
	})
	return alarms
}

func mustActive(w *world) []*ent.Alarm {
	list, err := Alarms(w.ctx, w.store, true, uuid.Nil, 100)
	require.NoError(w.t, err)
	return list
}

func TestRulesAreReadAgain(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	c := NewRuleCache(w.store, time.Hour) // cannot pass during the test
	w.send(c, report(time.Second, "temperature", "100"))
	w.rule(nil)
	require.Zero(t, w.send(c, report(2*time.Second, "temperature", "101")).Raised, "still the old rules")
	c.maxAge = 0 // now it has
	require.Equal(t, 1, w.send(c, report(3*time.Second, "temperature", "102")).Raised)
}

func TestInvalidRules(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	above := 90.0
	for _, in := range []Rule{
		{Property: "temperature", Comparison: "=="},
		{Property: "temperature", Comparison: ">", Threshold: 80, ClearThreshold: &above},
		{Property: "temperature", Comparison: "<", Threshold: 100, ClearThreshold: &above},
		{Property: "temperature", Comparison: ">", Severity: "fatal"},
		{Property: "nothing", Comparison: ">"},
		{Property: "label", Comparison: ">"},
		{Property: "temperature", Comparison: ">", DeviceID: &w.meter.ID},
	} {
		in.ProductID = w.product.ID
		_, err := CreateRule(w.ctx, w.store, in)
		require.ErrorIs(t, err, ErrInvalidRule, "%+v", in)
	}
}
