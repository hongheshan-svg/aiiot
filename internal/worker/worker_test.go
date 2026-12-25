package worker

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

func TestSweepsExpiredCommands(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		tenant, device := seed(t, s)
		ctx := tenancy.WithTenant(t.Context(), tenant)
		c := s.Client(ctx).PendingCommand
		old := c.Create().SetDeviceID(device).SetService("reboot").SetExpiresAt(time.Now().Add(-time.Second)).SaveX(ctx)
		live := c.Create().SetDeviceID(device).SetService("reboot").SetExpiresAt(time.Now().Add(time.Hour)).SaveX(ctx)

		r := &role{log: slog.New(slog.NewTextHandler(io.Discard, nil)), store: s, interval: time.Hour}
		require.NoError(t, r.Start(t.Context()))
		require.Eventually(t, func() bool { return c.GetX(ctx, old.ID).Status == pendingcommand.StatusExpired },
			10*time.Second, 10*time.Millisecond)
		require.Equal(t, pendingcommand.StatusPending, c.GetX(ctx, live.ID).Status)
		stop, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		require.NoError(t, r.Stop(stop))
	})
}

// seed makes a tenant with one device.
func seed(t *testing.T, s *store.Store) (tenant, device uuid.UUID) {
	all := tenancy.Bypass(t.Context(), tenancy.Background)
	tenant = s.Client(all).Tenant.Create().SetName("T").SetSlug("t-" + uuid.NewString()).SaveX(all).ID
	ctx := tenancy.WithTenant(t.Context(), tenant)
	c := s.Client(ctx)
	p := c.Product.Create().SetKey("p-" + uuid.NewString()).SetName("P").SetCategory("generic").SetProtocol("dtu").SaveX(ctx)
	return tenant, c.Device.Create().SetProductID(p.ID).SetDeviceKey("d1").SaveX(ctx).ID
}
