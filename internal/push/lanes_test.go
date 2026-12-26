package push

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	channel "github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushdelivery"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushevent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// hanging answers only when it is given up on.
type hanging struct{}

func (hanging) Send(ctx context.Context, _ channel.Message) channel.Result {
	<-ctx.Done()
	return channel.Result{Status: channel.Retry}
}

// One user whose channel hangs and one tenant with 10,000 waiting alarms hold
// up no critical alarm of another tenant.
func TestACriticalAlarmWaitsForNobody(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		busy, other := newWorld(t, s), newWorld(t, s)
		// The clock runs.
		start := time.Now()
		now := func() time.Time { return noon.Add(time.Since(start)) }
		svc := busy.svc
		svc.now = now
		svc.senders = func(_ context.Context, name string) (channel.Sender, error) {
			if name == channel.JPush {
				return hanging{}, nil
			}
			return busy.out, nil
		}

		stuck := busy.user("stuck")
		cellar := busy.newDevice("Cellar", nil)
		busy.bind(stuck, cellar, devicebinding.RoleOwner)
		_, err := svc.Register(busy.ctx, stuck.ID, busy.session(stuck), Phone{InstallationID: "install-stuck",
			Platform: "android", Channel: channel.JPush, Token: "stuck", Locale: "en", Timezone: "UTC"})
		require.NoError(t, err)
		busy.raise(cellar, "fire", alarm.SeverityCritical)

		c := s.Client(busy.ctx)
		for from := 0; from < 10_000; from += 500 {
			var alarms []*ent.AlarmCreate
			for i := range 500 {
				alarms = append(alarms, c.Alarm.Create().SetDeviceID(busy.device.ID).SetProperty(fmt.Sprint("p", from+i)).
					SetSeverity(alarm.SeverityInfo).SetFirstAt(noon).SetRaisedAt(noon).SetLastAt(noon).SetValue(1))
			}
			var events []*ent.PushEventCreate
			for _, a := range c.Alarm.CreateBulk(alarms...).SaveX(busy.ctx) {
				events = append(events, c.PushEvent.Create().SetAlarmID(a.ID).SetStage(pushevent.StageFirst).SetDueAt(noon))
			}
			c.PushEvent.CreateBulk(events...).SaveX(busy.ctx)
		}

		// As the worker does it.
		ctx, cancel := context.WithCancel(context.Background())
		var loops sync.WaitGroup
		for every, pass := range map[time.Duration]func(context.Context) *Pass{time.Second: svc.Urgent, 5 * time.Second: svc.Rest} {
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
		defer func() { cancel(); loops.Wait(); svc.Wait() }()
		time.Sleep(3 * time.Second)

		other.now = now()
		raised := time.Now()
		urgent := other.raise(other.device, "fire", alarm.SeverityCritical)
		var took time.Duration
		require.Eventually(t, func() bool {
			for _, m := range busy.out.take() {
				if m.Data["alarm_id"] == urgent.ID.String() {
					took = time.Since(raised)
					return true
				}
			}
			return false
		}, 8*time.Second, 50*time.Millisecond)
		t.Log("the critical alarm took", took.Round(10*time.Millisecond))
		require.Positive(t, c.PushEvent.Query().Where(pushevent.Pending(true)).CountX(busy.ctx)+
			c.PushDelivery.Query().Where(pushdelivery.StatusEQ(pushdelivery.StatusPending)).CountX(busy.ctx),
			"the rest was still going on")
	})
}

// A critical alarm is tried for as long as it is worth sending, every few
// minutes at most.
func TestACriticalAlarmIsTriedUntilItIsOver(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	later := channel.Result{Status: channel.Retry, RetryAfter: 15 * time.Minute}
	for range 20 {
		w.out.next["owner-token"] = append(w.out.next["owner-token"], later)
	}
	// Not the repeat, which would take the place of the first.
	w.svc.cfg.RepeatAfter = 100 * time.Hour
	a := w.raise(w.device, "a", alarm.SeverityCritical)
	require.Empty(t, w.soon())
	for range 20 - 1 {
		require.Empty(t, w.pass(criticalPause))
	}
	require.Equal(t, []string{"owner-token"}, tokens(w.pass(criticalPause)))
	require.Equal(t, Counts{Sent: 1}, w.counts(a))
}

// Errors of the database give no event up, however many there are.
func TestAnEventIsNotGivenUpForErrors(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	broken := true
	w.s.Client(w.ctx).PushDelivery.Use(func(next ent.Mutator) ent.Mutator {
		return ent.MutateFunc(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
			if broken {
				return nil, errors.New("database gone")
			}
			return next.Mutate(ctx, m)
		})
	})
	w.raise(w.device, "a", alarm.SeverityCritical)
	for range 2 * w.svc.cfg.MaxAttempts {
		err := w.svc.Dispatch(context.Background())
		require.True(t, err == nil || strings.Contains(err.Error(), "database gone"), "%v", err)
		w.now = w.now.Add(criticalPause)
	}
	broken = false
	require.Len(t, w.soon(), 1)
}
