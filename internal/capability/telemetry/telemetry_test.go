package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

func TestRecordsConnectedAndChild(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		c := w.capability(Options{})
		child := report(0, "voltage", "230.5", "temperature", "1")
		child.Sub = "1"
		unknown := report(0, "voltage", "1")
		unknown.Sub = "9"
		w.send(c, report(0, "temperature", "21.5", "count", `"7"`, "on", "1", "mode", `"eco"`, "label", "5",
			"config", `{"a": [1, 2]}`, "nothing", "1"), child, unknown)

		require.Equal(t, map[string]string{"temperature": "21.5", "count": "7", "on": "true", "mode": `"eco"`,
			"label": `"5"`, "config": `{"a":[1,2]}`}, w.latest(w.device))
		require.Equal(t, map[string]string{"voltage": "230.5"}, w.latest(w.meter))
		require.Equal(t, []string{"21.5"}, w.series(w.device, "temperature"))
		require.Equal(t, []string{"7"}, w.series(w.device, "count"))
		require.Equal(t, []string{"1"}, w.series(w.device, "on"))
		require.Equal(t, []string{"eco"}, w.series(w.device, "mode"))
		require.Empty(t, w.series(w.device, "config"), "json has no series")
		require.Empty(t, w.series(w.device, "nothing"))
		require.Equal(t, []string{"230.5"}, w.series(w.meter, "voltage"))
		require.Empty(t, w.series(w.meter, "temperature"), "not of the child's model")
		require.Equal(t, 2.0, w.dropped(c, dropUndeclared))

		shadow := s.Client(w.ctx).DeviceShadow.Query().AllX(w.ctx)
		require.Len(t, shadow, 2)

		// An integer keeps its digits.
		w.send(c, report(time.Second, "count", "9007199254740993"))
		require.Equal(t, "9007199254740993", w.latest(w.device)["count"])
		// Without a time of its own a value has that of arrival.
		before := time.Now().Add(-time.Second)
		w.send(c, core.PropertyReport{Values: map[string]json.RawMessage{"temperature": json.RawMessage("22")}})
		list, err := telemetry.Latest(w.ctx, s, w.device.ID)
		require.NoError(t, err)
		for _, v := range list {
			if v.Property == "temperature" {
				require.True(t, v.At.After(before))
			}
		}
	})
}

// gate is a time series store that can hang or fail.
type gate struct {
	tsdb.Store
	hold    chan struct{} // if set, Write waits for it
	err     error
	writes  atomic.Int32
	samples atomic.Int32
}

func (g *gate) Write(ctx context.Context, samples []tsdb.Sample) error {
	g.writes.Add(1)
	if g.hold != nil {
		select {
		case <-g.hold:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if g.err != nil {
		return g.err
	}
	g.samples.Add(int32(len(samples)))
	return g.Store.Write(ctx, samples)
}

func TestBatching(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	g := &gate{Store: w.db}
	c := w.capability(Options{FlushInterval: time.Hour, BatchSize: 5}, func(d *Deps) { d.TSDB = g })
	h := w.attach(c, w.session())
	for i := range 4 {
		h.Handle(w.ctx, report(time.Duration(i)*time.Second, "temperature", "1"))
	}
	time.Sleep(20 * time.Millisecond)
	require.Zero(t, g.writes.Load(), "a batch is still gathering")
	h.Handle(w.ctx, report(4*time.Second, "temperature", "1"))
	require.Eventually(t, func() bool { return g.samples.Load() == 5 }, 5*time.Second, time.Millisecond)
	require.EqualValues(t, 1, g.writes.Load())
	h.Handle(w.ctx, report(5*time.Second, "temperature", "2"))
	h.Close()
	require.EqualValues(t, 6, g.samples.Load(), "close writes what waits")
	require.Equal(t, "2", w.latest(w.device)["temperature"])
	h.Handle(w.ctx, report(6*time.Second, "temperature", "3")) // not called by the runtime, but harmless
	require.EqualValues(t, 6, g.samples.Load())

	// The interval writes a small batch.
	c = w.capability(Options{FlushInterval: 10 * time.Millisecond}, func(d *Deps) { d.TSDB = g })
	h = w.attach(c, w.session())
	h.Handle(w.ctx, report(7*time.Second, "temperature", "3"))
	require.Eventually(t, func() bool { return g.samples.Load() == 7 }, 5*time.Second, time.Millisecond)
}

func TestSlowStore(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	g := &gate{Store: w.db, hold: make(chan struct{})}
	c := w.capability(Options{FlushInterval: time.Millisecond, BatchSize: 1, MaxBuffered: 10, StoreTimeout: time.Minute},
		func(d *Deps) { d.TSDB = g })
	s := w.session()
	h := w.attach(c, s)
	h.Handle(w.ctx, report(0, "temperature", "1"))
	require.Eventually(t, func() bool { return g.writes.Load() == 1 }, 5*time.Second, time.Millisecond)
	start := time.Now()
	for i := range 1000 {
		h.Handle(w.ctx, report(time.Duration(i+1)*time.Second, "temperature", "1"))
	}
	require.Less(t, time.Since(start), time.Second)
	require.Equal(t, 990.0, w.dropped(c, dropOverflow))
	close(g.hold)
	h.Close()
	require.EqualValues(t, 11, g.samples.Load())
	require.False(t, s.closed)
}

func TestFailingStore(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	g := &gate{Store: w.db, err: errors.New("disk full")}
	c := w.capability(Options{}, func(d *Deps) { d.TSDB = g })
	w.send(c, report(0, "temperature", "1"))
	require.Equal(t, 1.0, w.dropped(c, dropStore))
	require.Equal(t, "1", w.latest(w.device)["temperature"], "the latest values are still kept")

	// The relational store gone as well, and one that hangs.
	broken := storetest.New(t)
	require.NoError(t, broken.Close())
	c = w.capability(Options{}, func(d *Deps) { d.Store, d.TSDB = broken, g })
	s := w.session()
	h := w.attach(c, s)
	child := report(0, "voltage", "1")
	child.Sub = "1"
	h.Handle(w.ctx, report(0, "temperature", "1"))
	h.Handle(w.ctx, child)
	h.Close()
	require.False(t, s.closed)

	hang := &gate{Store: w.db, hold: make(chan struct{})}
	c = w.capability(Options{StoreTimeout: 50 * time.Millisecond}, func(d *Deps) { d.TSDB = hang })
	start := time.Now()
	w.send(c, report(time.Second, "temperature", "2"))
	require.Less(t, time.Since(start), 5*time.Second, "close does not wait for ever")
	require.Equal(t, 1.0, w.dropped(c, dropStore))
}

func TestReportsOfUnusableChildrenAreIgnored(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	c := w.capability(Options{})
	s := w.session()
	s.subs["2"] = core.DeviceRef{TenantID: w.device.TenantID, ProductID: w.meterProduct.ID, DeviceID: uuid.New()} // deleted since
	h := w.attach(c, s)
	gone, fine := report(0, "voltage", "1"), report(0, "voltage", "2")
	gone.Sub, fine.Sub = "2", "1"
	h.Handle(w.ctx, gone)
	h.Handle(w.ctx, fine)
	h.Handle(w.ctx, core.Event{ID: "x"})
	h.Close()
	require.Equal(t, "2", w.latest(w.meter)["voltage"])
	require.Equal(t, []string{"2"}, w.series(w.meter, "voltage"))
}
