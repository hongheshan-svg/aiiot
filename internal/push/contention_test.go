package push

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushdelivery"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// Six workers on PostgreSQL, with two users who watch the same devices: nothing
// is lost, sent twice or deadlocked.
func TestContendingWorkers(t *testing.T) {
	s := storetest.NewPostgres(t)
	w := newWorld(t, s)
	var failed sync.Map
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 6 {
		worker, err := New(s, Options{Config: w.svc.cfg, Devices: w.svc.devices, Now: w.svc.now, Senders: w.svc.senders})
		require.NoError(t, err)
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				if err := worker.Dispatch(context.Background()); err != nil {
					failed.Store(err.Error(), true)
				}
				time.Sleep(5 * time.Millisecond)
			}
		})
	}
	const n = 60
	for i := range n {
		d := w.newDevice(fmt.Sprint("d", i), nil)
		a, b := w.owner, w.other
		if i%2 == 1 {
			a, b = b, a
		}
		w.bind(a, d, devicebinding.RoleOwner)
		w.bind(b, d, devicebinding.RoleMember)
		w.raise(d, "a", alarm.SeverityCritical)
	}
	for _, d := range []time.Duration{time.Minute, 20 * time.Minute, 10 * time.Minute} {
		for range 30 {
			w.mu.Lock()
			w.now = w.now.Add(d / 30)
			w.mu.Unlock()
			time.Sleep(100 * time.Millisecond)
		}
	}
	close(stop)
	wg.Wait()
	w.pass(5 * time.Minute)
	seen := map[string]int{}
	for _, m := range w.out.take() {
		seen[m.token+" "+m.Data["kind"]+" "+m.Data["alarm_id"]]++
	}
	for what, times := range seen {
		require.Equal(t, 1, times, what)
	}
	failed.Range(func(k, _ any) bool {
		require.False(t, strings.Contains(k.(string), "deadlock"), k)
		t.Log(k)
		return true
	})
	require.Equal(t, n*3, w.s.Client(w.ctx).PushDelivery.Query().Where(pushdelivery.StatusEQ(pushdelivery.StatusSent)).CountX(w.ctx))
}
