package telemetry

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

func (w *world) rule() {
	w.t.Helper()
	clear := 70.0
	_, err := telemetry.CreateRule(w.ctx, w.store, telemetry.Rule{ProductID: w.product.ID, Property: "temperature",
		Comparison: ">", Threshold: 80, ClearThreshold: &clear})
	require.NoError(w.t, err)
}

func TestAlarmsOfASession(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	w.rule()
	c := w.capability(Options{})
	w.send(c, report(time.Second, "temperature", "90"), report(2*time.Second, "temperature", "60"),
		report(3*time.Second, "temperature", "95"))
	require.Equal(t, 2.0, count(t, c.metrics.alarms.WithLabelValues(raised)))
	require.Equal(t, 1.0, count(t, c.metrics.alarms.WithLabelValues(cleared)))
}

// Two sessions of one device, as while a connection is being replaced.
func TestRacingSessions(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		w.rule()
		c := w.capability(Options{FlushInterval: time.Millisecond, BatchSize: 1})
		const rounds = 30
		var wg sync.WaitGroup
		for session := range 2 {
			h := w.attach(c, w.session())
			wg.Go(func() {
				for i := range rounds {
					h.Handle(w.ctx, report(time.Duration(2*i+session)*time.Second, "temperature", strconv.Itoa(90+session)))
					time.Sleep(time.Millisecond)
				}
				h.Close()
			})
		}
		wg.Wait()
		list, err := telemetry.Alarms(w.ctx, s, false, uuid.Nil, 10)
		require.NoError(t, err)
		require.Len(t, list, 1)
		a := s.Client(w.ctx).Alarm.Query().OnlyX(w.ctx)
		require.Equal(t, base.Add((2*rounds-1)*time.Second), a.LastAt.UTC())
		require.Equal(t, "91", w.latest(w.device)["temperature"])
		require.Zero(t, w.dropped(c, dropStore))
	})
}
