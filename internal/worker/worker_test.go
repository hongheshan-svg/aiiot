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
