package session_test

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

func (w *world) command(id uuid.UUID) *ent.PendingCommand {
	return w.store.Client(w.ctx).PendingCommand.GetX(w.ctx, id)
}

func (w *world) queue(device uuid.UUID, m core.Message) uuid.UUID {
	w.t.Helper()
	id, err := w.client().Queue(w.tctx(), device, downlink.Command{Message: m, TTL: time.Hour, CreatedBy: "test"})
	require.NoError(w.t, err)
	return id
}

func (w *world) finished(id uuid.UUID) *ent.PendingCommand {
	w.t.Helper()
	w.eventually("finished", func() bool { return w.command(id).FinishedAt != nil })
	return w.command(id)
}

func call(service string) core.ServiceCall { return core.ServiceCall{Service: service} }

func TestQueuedCommands(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		meter := w.child(w.device, "1")
		n := w.node(limits(), echo("first"))
		first := w.queue(w.device.ID, core.ServiceCall{Service: "a", Arguments: json.RawMessage(`{"n":1}`)})
		second := w.queue(meter.ID, core.PropertySet{Values: values(5)})
		late := w.queue(w.device.ID, call("late"))
		third := w.queue(w.device.ID, call("fail"))
		w.command(late).Update().SetExpiresAt(time.Now().Add(-time.Second)).ExecX(w.ctx)
		cancelled := w.queue(w.device.ID, call("cancelled"))
		w.command(cancelled).Update().SetStatus("cancelled").ExecX(w.ctx)
		require.EqualValues(t, "pending", w.command(first).Status)
		require.Equal(t, "test", w.command(first).CreatedBy)

		// One at a time, oldest first, while the device's own traffic goes on.
		c := n.dial()
		receive := func() core.Message {
			t.Helper()
			return n.recv(c)
		}
		m := receive().(core.ServiceCall)
		require.Equal(t, "a", m.Service)
		require.JSONEq(t, `{"n":1}`, string(m.Arguments))
		require.EqualValues(t, "delivered", w.command(first).Status)
		require.NotNil(t, w.command(first).DeliveredAt)
		require.NoError(t, c.Send(w.tctx(), core.Event{ID: "own"}))
		require.Equal(t, "first:own", receive().(core.Transcript).Text, "the next command waits, the device does not")
		require.EqualValues(t, "pending", w.command(second).Status)
		require.NoError(t, c.Send(w.tctx(), core.ServiceReply{ID: m.ID, Result: json.RawMessage(`{"ok":true}`)}))

		set := receive().(core.PropertySet)
		require.Equal(t, core.PropertySet{ID: set.ID, Sub: "1", Values: values(5)}, set)
		require.NoError(t, c.Send(w.tctx(), core.ServiceReply{ID: set.ID}))

		m = receive().(core.ServiceCall)
		require.Equal(t, "fail", m.Service)
		require.NoError(t, c.Send(w.tctx(), core.ServiceReply{ID: m.ID, Error: &core.ServiceError{Code: "E1", Message: "stuck\x00"}}))

		row := w.finished(third)
		require.EqualValues(t, "failed", row.Status)
		require.Equal(t, "E1: stuck", row.Error)
		row = w.command(first)
		require.EqualValues(t, "succeeded", row.Status)
		require.JSONEq(t, `{"ok":true}`, string(row.Result))
		require.EqualValues(t, "succeeded", w.command(second).Status)
		require.EqualValues(t, "expired", w.command(late).Status)
		require.NotNil(t, w.command(late).FinishedAt)
		require.EqualValues(t, "cancelled", w.command(cancelled).Status)

		// A connected device gets a command at once, also one behind it.
		id := w.queue(meter.ID, call("now"))
		m = receive().(core.ServiceCall)
		require.Equal(t, []string{"now", "1"}, []string{m.Service, m.Sub})
		// A result that PostgreSQL cannot store does not leave it without an end.
		require.NoError(t, c.Send(w.tctx(), core.ServiceReply{ID: m.ID, Result: json.RawMessage(`"\u0000"`)}))
		require.EqualValues(t, "succeeded", w.finished(id).Status)
	})
}

func TestQueueRefuses(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	client := w.client()
	for _, cmd := range []downlink.Command{
		{Message: call("a")}, // no time to live
		{Message: call(""), TTL: time.Hour},
		{Message: core.PropertySet{}, TTL: time.Hour},
		{Message: core.ServiceCall{Sub: "1", Service: "a"}, TTL: time.Hour},
		{Message: core.Emotion{}, TTL: time.Hour},
		{TTL: time.Hour},
	} {
		_, err := client.Queue(w.tctx(), w.device.ID, cmd)
		require.Error(t, err, "%+v", cmd)
	}
	_, err := client.Queue(w.tctx(), uuid.New(), downlink.Command{Message: call("a"), TTL: time.Hour})
	require.Error(t, err, "no such device")
	_, err = downlink.NewClient(w.bus).Queue(w.tctx(), w.device.ID, downlink.Command{Message: call("a"), TTL: time.Hour})
	require.Error(t, err, "no store")
	require.Zero(t, w.store.Client(w.ctx).PendingCommand.Query().CountX(w.ctx))
}

// Between the claim and the reply, the outcome is unknown: the command fails and
// is never sent again.
func TestConnectionLostBeforeReply(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		n := w.node(limits())
		id, waiting := w.queue(w.device.ID, call("write")), w.queue(w.device.ID, call("next"))
		c := n.dial()
		require.Equal(t, "write", n.recv(c).(core.ServiceCall).Service)
		require.NoError(t, c.WS.CloseNow())
		row := w.finished(id)
		require.EqualValues(t, "failed", row.Status)
		require.Equal(t, downlink.ReasonLost, row.Error)

		c = n.dial()
		require.Equal(t, "next", n.recv(c).(core.ServiceCall).Service, "only what had not been claimed")
		require.EqualValues(t, "delivered", w.command(waiting).Status)
	})
}

// A shutdown waits until the outcome is recorded.
func TestDrainRecordsTheOutcome(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	n := w.node(limits())
	id := w.queue(w.device.ID, call("write"))
	c := n.dial()
	n.recv(c)
	go func() {
		for {
			if _, err := c.Recv(w.ctx); err != nil {
				return
			}
		}
	}()
	require.NoError(t, n.runtime.Drain(w.tctx()))
	require.EqualValues(t, "failed", w.command(id).Status)
}

func TestUnsupportedAndPanickingCommands(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	n := w.node(limits(), &gatewaytest.Capability{Called: "first",
		OnCall: func(_ context.Context, call core.ServiceCall) (core.ServiceReply, bool, error) {
			switch call.Service {
			case "unsupported":
				return core.ServiceReply{}, false, core.ErrUnsupported
			case "panic":
				panic("kaboom")
			}
			return core.ServiceReply{}, true, nil
		}})
	unsupported, fine, panics := w.queue(w.device.ID, call("unsupported")), w.queue(w.device.ID, call("fine")), w.queue(w.device.ID, call("panic"))
	n.dial()
	require.EqualValues(t, "failed", w.finished(unsupported).Status)
	require.EqualValues(t, "succeeded", w.finished(fine).Status)
	require.EqualValues(t, "failed", w.finished(panics).Status)
}

// Two nodes and a device that keeps reconnecting: every command arrives at most
// once, and every one gets an end.
func TestCommandsAreClaimedOnce(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		nodes := []*node{w.node(limits()), w.node(limits())}
		const commands = 40
		ids := make([]uuid.UUID, commands)
		for i := range ids {
			ids[i] = store.NewID()
			w.store.Client(w.ctx).PendingCommand.Create().SetID(ids[i]).SetDeviceID(w.device.ID).
				SetService(fmt.Sprint(i)).SetExpiresAt(time.Now().Add(time.Hour)).ExecX(w.ctx)
		}
		var mu sync.Mutex
		times := map[string]int{}
		var wg sync.WaitGroup
		for i := range 6 {
			n := nodes[i%2]
			tok := n.token(w.device)
			wg.Go(func() {
				c, _, err := gatewaytest.Dial(w.ctx, n.url, tok)
				if err != nil {
					return // replaced before the hello was over
				}
				for {
					m, err := c.Recv(w.ctx)
					if err != nil {
						return
					}
					if m, ok := m.(core.ServiceCall); ok {
						mu.Lock()
						times[m.Service]++
						mu.Unlock()
						_ = c.Send(w.ctx, core.ServiceReply{ID: m.ID})
					}
				}
			})
			time.Sleep(10 * time.Millisecond)
		}
		db := s.Client(w.ctx).PendingCommand
		w.eventually("all have an end", func() bool {
			return db.Query().Where(pendingcommand.FinishedAtIsNil()).CountX(w.ctx) == 0
		})
		mu.Lock()
		defer mu.Unlock()
		succeeded := 0
		for i, id := range ids {
			require.LessOrEqual(t, times[fmt.Sprint(i)], 1)
			if row := w.command(id); row.Status == pendingcommand.StatusSucceeded {
				succeeded++
				require.Equal(t, 1, times[fmt.Sprint(i)])
			} else {
				require.Equal(t, downlink.ReasonLost, row.Error)
			}
		}
		require.Positive(t, succeeded)
	})
}

// A session that is no longer the current one, and may be dead, takes nothing.
func TestReplacedSessionClaimsNothing(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	sessions := make(chan capability.Session, 1)
	n := w.node(limits(), &gatewaytest.Capability{Called: "first", OnAttach: func(_ context.Context, s capability.Session) error {
		sessions <- s
		return nil
	}})
	c := n.dial()
	n.online(c)
	w.store.Client(w.ctx).Device.UpdateOneID(w.device.ID).SetConnectionID("newer").ExecX(w.ctx)
	id := w.queue(w.device.ID, call("write"))
	// The nudge has been answered; a round trip later it has been acted upon.
	require.NoError(t, w.client().Send(w.tctx(), w.device.ID, core.Emotion{Name: "x"}))
	require.Equal(t, core.Emotion{Name: "x"}, n.recv(c))
	time.Sleep(50 * time.Millisecond)
	require.EqualValues(t, "pending", w.command(id).Status)
}

func TestSweepCommands(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		db := s.Client(w.ctx).PendingCommand
		create := func(status string, expires, delivered time.Duration) uuid.UUID {
			c := db.Create().SetDeviceID(w.device.ID).SetService("s").SetExpiresAt(time.Now().Add(expires)).
				SetStatus(pendingcommand.Status(status))
			if delivered != 0 {
				c.SetDeliveredAt(time.Now().Add(delivered))
			}
			return c.SaveX(w.ctx).ID
		}
		old, fresh := create("pending", -time.Second, 0), create("pending", time.Hour, 0)
		dead, running := create("delivered", -time.Hour, -time.Hour), create("delivered", -time.Second, -time.Second)
		done := create("succeeded", -time.Hour, -time.Hour)
		n, err := downlink.SweepCommands(tenancy.Bypass(t.Context(), tenancy.Background), s)
		require.NoError(t, err)
		require.Equal(t, 2, n)
		for id, want := range map[uuid.UUID]string{old: "expired", fresh: "pending", dead: "failed", running: "delivered", done: "succeeded"} {
			require.EqualValues(t, want, w.command(id).Status)
		}
		require.Equal(t, downlink.ReasonLost, w.command(dead).Error)
	})
}
