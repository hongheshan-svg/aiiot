package worker

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/app"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb/storetsdb"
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

func TestRemovesOldSamples(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		tenant, device := seed(t, s)
		other, otherDevice := seed(t, s)
		db := storetsdb.New(s)
		write := func(tenant, device uuid.UUID) {
			v := 1.0
			series := tsdb.Series{Device: device, Property: "v"}
			require.NoError(t, db.Write(tenancy.WithTenant(t.Context(), tenant), []tsdb.Sample{
				{Series: series, At: time.Now().Add(-48 * time.Hour), Value: &v},
				{Series: series, At: time.Now(), Value: &v},
			}))
		}
		write(tenant, device)
		write(other, otherDevice)
		left := func(tenant, device uuid.UUID) int {
			got, err := db.Read(tenancy.WithTenant(t.Context(), tenant), tsdb.Series{Device: device, Property: "v"},
				tsdb.Range{}, tsdb.OldestFirst, 10)
			require.NoError(t, err)
			return len(got)
		}

		logs := &syncBuffer{}
		log := slog.New(slog.NewTextHandler(logs, nil))
		start := func(retention time.Duration) (*role, prometheus.Gatherer, func()) {
			metrics := prometheus.NewRegistry()
			c, err := New(app.Host{Metrics: metrics, Infra: &infra.Infra{Log: log, Store: s, TSDB: db,
				Config: &config.Config{TSDB: config.TSDB{Retention: retention}}}})
			require.NoError(t, err)
			r := c.(*role)
			r.every = 10 * time.Millisecond
			require.NoError(t, r.Start(t.Context()))
			return r, metrics, func() {
				stop, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				require.NoError(t, r.Stop(stop))
			}
		}

		// Without a retention nothing goes.
		_, _, stop := start(0)
		time.Sleep(50 * time.Millisecond)
		stop()
		require.Equal(t, 2, left(tenant, device))

		_, metrics, stop := start(24 * time.Hour)
		require.Eventually(t, func() bool { return left(tenant, device) == 1 && left(other, otherDevice) == 1 },
			10*time.Second, 10*time.Millisecond)
		time.Sleep(50 * time.Millisecond) // a few more rounds with nothing to do
		stop()
		families, err := metrics.Gather()
		require.NoError(t, err)
		require.Len(t, families, 1)
		require.Equal(t, "aiiot_telemetry_samples_expired_total", families[0].GetName())
		require.Equal(t, 2.0, families[0].GetMetric()[0].GetCounter().GetValue())
		require.Equal(t, 1, strings.Count(logs.String(), "removed old samples"), "only when something was removed")
	})
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// A node that dies leaves its devices marked online: nothing releases them.
func TestMarksDevicesOfADeadNodeOffline(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		tenant, stale := seed(t, s)
		ctx := tenancy.WithTenant(t.Context(), tenant)
		c := s.Client(ctx).Device
		c.UpdateOneID(stale).SetOnline(true).SetConnectionID("dead").SetLinkEncrypted(true).
			SetLastSeenAt(time.Now().Add(-15 * time.Minute)).ExecX(ctx)
		product := c.GetX(ctx, stale).ProductID
		fresh := c.Create().SetProductID(product).SetDeviceKey("d2").SetOnline(true).SetConnectionID("alive").
			SetLastSeenAt(time.Now()).SaveX(ctx).ID
		otherTenant, other := seed(t, s)
		octx := tenancy.WithTenant(t.Context(), otherTenant)
		s.Client(octx).Device.UpdateOneID(other).SetOnline(true).SetConnectionID("dead").
			SetLastSeenAt(time.Now().Add(-time.Hour)).ExecX(octx)

		r, err := New(app.Host{Infra: &infra.Infra{Log: slog.New(slog.DiscardHandler), Store: s,
			Config: &config.Config{Gateway: config.Gateway{PresenceInterval: 200 * time.Millisecond}}}})
		require.NoError(t, err)
		require.NoError(t, r.Start(t.Context()))
		// The node of the other device goes on renewing it.
		renew := func() { c.UpdateOneID(fresh).SetLastSeenAt(time.Now()).ExecX(ctx) }
		require.Eventually(t, func() bool { renew(); return !c.GetX(ctx, stale).Online }, 10*time.Second, 10*time.Millisecond)
		d := c.GetX(ctx, stale)
		require.Nil(t, d.ConnectionID, "so that a live session takes it back when it renews")
		require.False(t, d.LinkEncrypted)
		require.True(t, c.GetX(ctx, fresh).Online)
		require.Eventually(t, func() bool { renew(); return !s.Client(octx).Device.GetX(octx, other).Online },
			10*time.Second, 10*time.Millisecond, "every tenant")
		stop, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		require.NoError(t, r.Stop(stop))
	})
}

// The clock of a sweeper only says what to suspect: however far it is ahead, a
// device that is being renewed stays online.
func TestAClockAheadMarksNoHealthyDeviceOffline(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		tenant, healthy := seed(t, s)
		ctx := tenancy.WithTenant(t.Context(), tenant)
		c := s.Client(ctx).Device
		start := time.Now()
		c.UpdateOneID(healthy).SetOnline(true).SetConnectionID("alive").SetLastSeenAt(start).ExecX(ctx)
		dead := c.Create().SetProductID(c.GetX(ctx, healthy).ProductID).SetDeviceKey("d2").SetOnline(true).
			SetConnectionID("dead").SetLastSeenAt(start).SaveX(ctx).ID

		var sweeper device.PresenceSweeper
		total := 0
		for i := range 10 {
			passed := time.Duration(i) * time.Minute
			c.UpdateOneID(healthy).SetLastSeenAt(start.Add(passed)).ExecX(ctx)
			n, err := sweeper.Sweep(ctx, s, start.Add(time.Hour+passed), 3*time.Minute)
			require.NoError(t, err)
			total += n
			if passed < 4*time.Minute {
				require.Zero(t, total, "one look is not enough")
			}
		}
		require.Equal(t, 1, total)
		require.True(t, c.GetX(ctx, healthy).Online)
		require.False(t, c.GetX(ctx, dead).Online)
	})
}
