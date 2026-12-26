package push

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// Sixteen workers that clash over the same two users: no critical alarm is late.
func TestSixteenWorkersKeepNoCriticalAlarmWaiting(t *testing.T) {
	s := storetest.NewPostgres(t)
	w := newWorld(t, s)
	start := time.Now()
	now := func() time.Time { return noon.Add(time.Since(start)) }
	ctx, cancel := context.WithCancel(context.Background())
	var loops sync.WaitGroup
	var workers []*Service
	for range 16 {
		worker, err := New(s, Options{Config: w.svc.cfg, Devices: w.svc.devices, Now: now, Senders: w.svc.senders})
		require.NoError(t, err)
		workers = append(workers, worker)
	}
	defer func() {
		cancel()
		loops.Wait()
		for _, worker := range workers {
			worker.Wait()
		}
	}()

	const n = 100
	for i := range n {
		d := w.newDevice(fmt.Sprint("d", i), nil)
		a, b := w.owner, w.other
		if i%2 == 1 {
			a, b = b, a
		}
		w.bind(a, d, devicebinding.RoleOwner)
		w.bind(b, d, devicebinding.RoleMember)
		w.now = now()
		w.raise(d, "a", alarm.SeverityCritical)
	}
	raised := time.Now()
	for _, worker := range workers {
		for every, pass := range map[time.Duration]func(context.Context) *Pass{time.Second: worker.Urgent, 5 * time.Second: worker.Rest} {
			loops.Go(func() {
				tick := time.NewTicker(every)
				defer tick.Stop()
				for {
					pass(ctx)
					select {
					case <-ctx.Done():
						return
					case <-tick.C:
					}
				}
			})
		}
	}
	seen := map[string]bool{}
	require.Eventually(t, func() bool {
		for _, m := range w.out.take() {
			require.False(t, seen[m.Data["alarm_id"]], "sent twice")
			seen[m.Data["alarm_id"]] = true
		}
		return len(seen) == n
	}, 10*time.Second, 50*time.Millisecond, "a critical alarm is late")
	t.Log("the last of", n, "took", time.Since(raised).Round(10*time.Millisecond))
}
