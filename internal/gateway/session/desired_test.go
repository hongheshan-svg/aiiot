package session_test

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/deviceshadow"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

func raw(pairs ...string) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for i := 0; i < len(pairs); i += 2 {
		out[pairs[i]] = json.RawMessage(pairs[i+1])
	}
	return out
}

func (w *world) desire(reported, desired map[string]json.RawMessage) {
	db := w.store.Client(w.ctx).DeviceShadow
	db.Delete().Where(deviceshadow.DeviceID(w.device.ID)).ExecX(w.ctx)
	db.Create().SetDeviceID(w.device.ID).SetReported(reported).SetDesired(desired).SetVersion(1).ExecX(w.ctx)
}

func (w *world) shadow() *ent.DeviceShadow {
	return w.store.Client(w.ctx).DeviceShadow.Query().Where(deviceshadow.DeviceID(w.device.ID)).OnlyX(w.ctx)
}

// desired checks the desired values, whose JSON a database may have rewritten.
func (w *world) desired(want map[string]json.RawMessage) {
	w.t.Helper()
	got := w.shadow().Desired
	require.Len(w.t, got, len(want), "%s", got)
	for id, v := range want {
		require.JSONEq(w.t, string(v), string(got[id]), id)
	}
}

// What was to be set is not desired any more once the command has failed.
func TestFailedSetIsWithdrawn(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		n := w.node(limits())
		c := n.dial()
		n.online(c)
		fail := func(m core.Message) {
			t.Helper()
			require.NoError(t, c.Send(w.tctx(), core.ServiceReply{ID: m.(core.PropertySet).ID, Error: &core.ServiceError{Code: "stuck"}}))
		}

		w.desire(raw("a", "1"), raw("a", "2", "b", "3", "c", "4"))
		id := w.queue(w.device.ID, core.PropertySet{Values: raw("a", "2.0", "b", "9")})
		fail(n.recv(c))
		require.EqualValues(t, "failed", w.finished(id).Status)
		w.desired(raw("b", "3", "c", "4")) // b was changed since
		require.EqualValues(t, 2, w.shadow().Version)

		// A newer command still carries a.
		w.desire(nil, raw("a", "5", "b", "6"))
		id = w.queue(w.device.ID, core.PropertySet{Values: raw("a", "5", "b", "6")})
		first := n.recv(c)
		second := w.queue(w.device.ID, core.PropertySet{Values: raw("a", "5")})
		fail(first)
		require.EqualValues(t, "failed", w.finished(id).Status)
		w.desired(raw("a", "5"))
		fail(n.recv(c))
		w.finished(second)
		w.desired(nil)

		// Over this link nothing is sent, and nothing stays desired.
		w.allowPlaintext(false)
		w.desire(nil, raw("a", "5"))
		id = w.queue(w.device.ID, core.PropertySet{Values: raw("a", "5")})
		require.Equal(t, core.CodeLinkNotEncrypted, w.finished(id).ErrorCode)
		w.desired(nil)
		w.allowPlaintext(true)

		// A confirmed value is cleared in the end, so that it does not come back
		// when the device changes by itself; one not reported yet stays.
		w.desire(raw("a", "7"), raw("a", "7", "b", "8"))
		id = w.queue(w.device.ID, core.PropertySet{Values: raw("a", "7", "b", "8")})
		require.NoError(t, c.Send(w.tctx(), core.ServiceReply{ID: n.recv(c).(core.PropertySet).ID}))
		require.EqualValues(t, "succeeded", w.finished(id).Status)
		w.eventually("settled", func() bool { _, left := w.shadow().Desired["a"]; return !left })
		w.desired(raw("b", "8"))
	})
}

func TestExpiredSetIsWithdrawn(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		w.desire(nil, raw("a", "1", "b", "2", "c", "3"))
		expired := w.queue(w.device.ID, core.PropertySet{Values: raw("a", "1")})
		lost := w.queue(w.device.ID, core.PropertySet{Values: raw("b", "2")})
		w.queue(w.device.ID, core.PropertySet{Values: raw("c", "3")})
		w.command(expired).Update().SetExpiresAt(time.Now().Add(-time.Second)).ExecX(w.ctx)
		w.command(lost).Update().SetStatus("delivered").SetDeliveredAt(time.Now().Add(-time.Hour)).ExecX(w.ctx)
		n, err := downlink.SweepCommands(tenancy.Bypass(t.Context(), tenancy.Background), s)
		require.NoError(t, err)
		require.Equal(t, 2, n)
		w.desired(raw("c", "3"))

		// A session that finds one before the sweep does the same.
		w.desire(nil, raw("a", "1", "c", "3"))
		expired = w.queue(w.device.ID, core.PropertySet{Values: raw("a", "1")})
		w.command(expired).Update().SetExpiresAt(time.Now().Add(-time.Second)).ExecX(w.ctx)
		node := w.node(limits())
		c := node.dial()
		set := node.recv(c).(core.PropertySet)
		require.Contains(t, set.Values, "c")
		require.NoError(t, c.Send(w.tctx(), core.ServiceReply{ID: set.ID}))
		require.EqualValues(t, "expired", w.finished(expired).Status)
		w.desired(raw("c", "3"))
		require.NoError(t, downlink.Settle(w.ctx, s, uuid.New()), "a device without a shadow")
	})
}

// Nothing was sent, so the command waits again; but not for the next owner.
func TestNotReadyIsPutBack(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		var reset, ready atomic.Bool
		first := &gatewaytest.Capability{Called: "first", OnCall: func(context.Context, core.ServiceCall) (core.ServiceReply, bool, error) {
			if ready.Load() {
				return core.ServiceReply{}, true, nil
			}
			if reset.Load() {
				w.store.Client(w.ctx).Device.UpdateOneID(w.device.ID).AddCredentialEpoch(1).ExecX(w.ctx)
			}
			return core.ServiceReply{}, false, fmt.Errorf("%w: %w", core.ErrNotReady, context.DeadlineExceeded)
		}}
		id := w.queue(w.device.ID, call("a"))
		n := w.node(limits(), first)
		n.online(n.dial())
		w.eventually("waits again", func() bool {
			c := w.command(id)
			return c.Status == "pending" && c.UpdatedAt.After(c.CreatedAt) && c.DeliveredAt == nil
		})
		ready.Store(true)
		require.NoError(t, n.runtime.DeliverWaiting(t.Context()))
		require.EqualValues(t, "succeeded", w.finished(id).Status)

		ready.Store(false)
		reset.Store(true)
		id = w.queue(w.device.ID, call("a"))
		cmd := w.finished(id)
		require.EqualValues(t, "failed", cmd.Status)
		require.Equal(t, core.CodeNoReply, cmd.ErrorCode)
	})
}
