package session_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// A command that nothing announced is delivered when the node looks for it, for
// the connected device and for one behind it.
func TestDeliverWaiting(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		n := w.node(limits())
		meter := w.child(w.device, "1")
		require.NoError(t, n.runtime.DeliverWaiting(t.Context()), "with no session")
		c := n.dial()
		n.online(c)
		commands := w.store.Client(w.ctx).PendingCommand
		for service, device := range map[string]*struct{ sub string }{"own": {""}, "behind": {"1"}} {
			id := w.device.ID
			if device.sub != "" {
				id = meter.ID
			}
			cmd := commands.Create().SetDeviceID(id).SetService(service).
				SetExpiresAt(time.Now().Add(time.Hour)).SaveX(w.ctx)
			require.NoError(t, n.runtime.DeliverWaiting(t.Context()))
			call, ok := n.recv(c).(core.ServiceCall)
			require.True(t, ok)
			require.Equal(t, service, call.Service)
			require.Equal(t, device.sub, call.Sub)
			require.NoError(t, c.Send(n.tctx(), core.ServiceReply{ID: call.ID, Sub: call.Sub}))
			n.eventually("succeeded", func() bool {
				return commands.GetX(w.ctx, cmd.ID).Status == pendingcommand.StatusSucceeded
			})
		}
	})
}
