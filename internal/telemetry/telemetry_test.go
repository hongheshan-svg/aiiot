package telemetry

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
)

func TestCoerce(t *testing.T) {
	for _, c := range []struct {
		typ  core.PropertyType
		in   string
		want string // "" means refused
	}{
		{core.TypeBool, "true", "true"}, {core.TypeBool, "0", "false"}, {core.TypeBool, `"1"`, "true"},
		{core.TypeBool, "2", ""}, {core.TypeBool, `"yes"`, ""}, {core.TypeBool, "null", ""},
		{core.TypeInt, "5", "5"}, {core.TypeInt, `"-5"`, "-5"}, {core.TypeInt, "5.0", "5.0"}, {core.TypeInt, "5.5", ""},
		{core.TypeInt, `"0x10"`, ""}, {core.TypeInt, "true", ""}, {core.TypeInt, "[1]", ""}, {core.TypeInt, "1 2", ""},
		{core.TypeFloat, "1e2", "100"}, {core.TypeFloat, `"2.5"`, "2.5"}, {core.TypeFloat, `"NaN"`, ""},
		{core.TypeFloat, `"Inf"`, ""}, {core.TypeFloat, "1e999", ""},
		{core.TypeString, `"x"`, `"x"`}, {core.TypeString, "false", `"false"`}, {core.TypeString, "{}", ""},
		{core.TypeString, `"a\u0000b"`, ""}, {core.TypeEnum, "3", `"3"`},
		{core.TypeJSON, `{"a": 1}`, `{"a":1}`}, {core.TypeJSON, "null", ""}, {core.TypeJSON, "{", ""},
		{core.TypeJSON, `["\u0000"]`, ""},
	} {
		v, ok := coerce(c.typ, json.RawMessage(c.in))
		require.Equal(t, c.want != "", ok, "%s %s", c.typ, c.in)
		require.Equal(t, c.want, string(v.raw), "%s %s", c.typ, c.in)
	}
}

func TestQualityAndOrder(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		c := w.rules()
		w.send(c, report(10*time.Second, "temperature", "20", "count", "1"))

		bad := report(11*time.Second, "temperature", "999") // the value is not to be taken
		bad.Quality = map[string]core.Quality{"temperature": core.QualityBad, "count": core.QualityBad}
		late := report(12*time.Second, "temperature", "30")
		late.Backfill = true
		w.send(c, bad, late, report(9*time.Second, "temperature", "10"))
		require.Equal(t, map[string]string{"temperature": "20", "count": "1"}, w.latest(w.device))
		require.Equal(t, []string{"10", "20", "-/bad", "30"}, w.series(w.device, "temperature"))
		require.Equal(t, []string{"1", "-/bad"}, w.series(w.device, "count"))

		doubtful := report(13*time.Second, "temperature", "25")
		doubtful.Quality = map[string]core.Quality{"temperature": core.QualityUncertain}
		w.send(c, doubtful)
		require.Equal(t, "25/uncertain", w.latest(w.device)["temperature"])
		require.Equal(t, "25/uncertain", w.series(w.device, "temperature")[4])

		// Older than the latest only for one of the properties.
		w.send(c, report(10500*time.Millisecond, "temperature", "1", "count", "2"))
		require.Equal(t, map[string]string{"temperature": "25/uncertain", "count": "2"}, w.latest(w.device))

	})
}

func TestNormalizeClock(t *testing.T) {
	model, err := core.ParseThingModel(json.RawMessage(gatewayModel))
	require.NoError(t, err)
	now := time.Now()
	ahead := core.PropertyReport{At: now.Add(24 * time.Hour), Values: map[string]json.RawMessage{
		"temperature": json.RawMessage("26"), "count": json.RawMessage(`"x"`), "nothing": json.RawMessage("1")}}
	n := Normalize(model, uuid.New(), ahead, now)
	require.True(t, n.ClockAdjusted)
	require.Len(t, n.Current, 1)
	require.False(t, n.Samples[0].At.After(now))
	require.Equal(t, 1, n.Invalid)
	require.Equal(t, 1, n.Undeclared)

	ahead.Backfill = true
	n = Normalize(model, uuid.New(), ahead, now)
	require.Equal(t, 3, n.Future)
	require.Empty(t, n.Samples)

	n = Normalize(model, uuid.New(), core.PropertyReport{Values: map[string]json.RawMessage{"temperature": json.RawMessage("1")}}, now)
	require.Equal(t, now.UnixMilli(), n.Samples[0].At.UnixMilli(), "no time of its own: that of arrival")
}

func TestHistoryAndSummary(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	w.send(w.rules(), report(0, "temperature", "1", "mode", `"a"`), report(time.Second, "temperature", "3"),
		report(2*time.Second, "temperature", "5"))
	series := tsdb.Series{Device: w.device.ID, Property: "temperature"}
	points, err := History(w.ctx, w.db, series, tsdb.Range{}, 2)
	require.NoError(t, err)
	require.Equal(t, []Point{{At: base.Add(time.Second), Value: 3.0}, {At: base.Add(2 * time.Second), Value: 5.0}}, points)
	series.Property = "mode"
	points, err = History(w.ctx, w.db, series, tsdb.Range{}, 2)
	require.NoError(t, err)
	require.Equal(t, "a", points[0].Value)

	series.Property = "temperature"
	intervals, err := Summary(w.ctx, w.db, series, tsdb.Range{From: base}, 24*365*time.Hour)
	require.NoError(t, err)
	require.Len(t, intervals, 1)
	require.Equal(t, 3, intervals[0].Count)
	require.Equal(t, 3.0, *intervals[0].Avg)
}

func TestSummaryBound(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	w.send(w.rules(), report(0, "temperature", "1"), report(time.Second, "temperature", "3"),
		report(2*time.Second, "temperature", "5"))
	series := tsdb.Series{Device: w.device.ID, Property: "temperature"}
	all := tsdb.Range{From: base, To: base.Add(time.Minute)}
	bound := func(width time.Duration, limit int) (time.Time, bool) {
		r, truncated, err := Bound(w.ctx, w.db, series, all, width, limit)
		require.NoError(t, err)
		require.Equal(t, all.To, r.To)
		return r.From, truncated
	}
	from, truncated := bound(time.Second, 3)
	require.Equal(t, base, from)
	require.False(t, truncated)
	from, truncated = bound(time.Second, 2)
	require.True(t, from.Equal(base.Add(time.Second)), from)
	require.True(t, truncated)
	// No whole interval is left: what there is of the last one.
	from, truncated = bound(time.Hour, 2)
	require.True(t, from.Equal(base.Add(time.Second)), from)
	require.True(t, truncated)
}
