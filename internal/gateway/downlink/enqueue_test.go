package downlink_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// A command is stored by a process that has no message bus.
func TestEnqueueNeedsOnlyTheStore(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		ctx := storetest.Tenant(t, s)
		c := s.Client(ctx)
		p := c.Product.Create().SetKey("p-" + uuid.NewString()).SetName("P").SetCategory("generic").SetProtocol("x").SaveX(ctx)
		d := c.Device.Create().SetProductID(p.ID).SetDeviceKey("k").SaveX(ctx)

		id, err := downlink.Enqueue(ctx, s, d.ID, downlink.Command{Message: core.ServiceCall{Service: "reboot"}, TTL: time.Hour})
		require.NoError(t, err)
		require.Equal(t, pendingcommand.StatusPending, c.PendingCommand.GetX(ctx, id).Status)

		for _, bad := range []downlink.Command{
			{Message: core.ServiceCall{Service: "reboot"}},
			{Message: core.ServiceCall{}, TTL: time.Hour},
			{Message: core.PropertySet{}, TTL: time.Hour},
			{Message: core.ServiceCall{Sub: "1", Service: "x"}, TTL: time.Hour},
			{Message: core.Event{ID: "x"}, TTL: time.Hour},
		} {
			_, err := downlink.Enqueue(ctx, s, d.ID, bad)
			require.Error(t, err, "%#v", bad)
		}
		require.Equal(t, 1, c.PendingCommand.Query().CountX(ctx))
	})
}
