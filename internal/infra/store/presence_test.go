package store_test

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	entdialect "entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatsession"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// The compare-and-set documented on schema.Device.
func TestPresence(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		f := newFixture(t, s)
		c := s.Client(f.ctx)
		connect := func(conn string) {
			c.Device.UpdateOneID(f.device.ID).SetOnline(true).SetConnectionID(conn).SetLastSeenAt(time.Now()).ExecX(f.ctx)
		}
		disconnect := func(conn string) int {
			return c.Device.Update().Where(device.ID(f.device.ID), device.ConnectionID(conn)).
				SetOnline(false).ClearConnectionID().SaveX(f.ctx)
		}
		online := func() int { return c.Device.Query().Where(device.Online(true)).CountX(f.ctx) }
		connect("old")
		connect("new")
		require.Zero(t, disconnect("old"), "late event")
		require.Equal(t, 1, online())
		require.Equal(t, 1, disconnect("new"))
		require.Zero(t, online())
	})
}

// Lists and counts must use the indexes made for them. AIIOT_TEST_DEVICES sets
// the number of devices, for a run at the size of a real platform.
func TestQueryPlans(t *testing.T) {
	devices := 20_000
	if v := os.Getenv("AIIOT_TEST_DEVICES"); v != "" {
		var err error
		devices, err = strconv.Atoi(v)
		require.NoError(t, err)
	}
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		// Three quarters of the devices belong to one tenant with two products,
		// and one in ten is online.
		big, small := newFixture(t, s), newFixture(t, s)
		second := newProduct(s.Client(big.ctx)).SaveX(big.ctx)
		const batch = 1000
		seen := time.Now()
		want := map[uuid.UUID]int{} // online by product
		for n := 0; n < devices; n += batch {
			f, p := big, big.product.ID
			switch n / batch % 4 {
			case 1:
				p = second.ID
			case 2:
				f, p = small, small.product.ID
			}
			c := s.Client(f.ctx)
			bulk := make([]*ent.DeviceCreate, batch)
			for i := range bulk {
				bulk[i] = c.Device.Create().SetProductID(p).SetDeviceKey(fmt.Sprint(n + i)).SetStatus("active").
					SetOnline(i%10 == 0).SetLastSeenAt(seen.Add(-time.Duration(n+i) * time.Millisecond))
			}
			want[p] += batch / 10
			c.Device.CreateBulk(bulk...).ExecX(f.ctx)
		}
		raw := store.Raw(s)
		if raw.Dialect() == entdialect.Postgres { // autovacuum's work, done now
			require.NoError(t, raw.Exec(t.Context(), "VACUUM ANALYZE", []any{}, nil))
		}

		c, last := store.Recorder(s)
		ctx, free := big.ctx, bypass(t)
		cursor := c.Device.Query().Order(device.ByID()).Offset(devices / 4).FirstIDX(ctx)
		cases := []struct {
			name, index string
			run         func() int
			want        int
		}{
			{"count online in tenant", "device_online_tenant", func() int {
				return c.Device.Query().Where(device.Online(true)).CountX(ctx)
			}, want[big.product.ID] + want[second.ID]},
			{"count online in product", "device_online_product", func() int {
				return c.Device.Query().Where(device.ProductID(second.ID), device.Online(true)).CountX(ctx)
			}, want[second.ID]},
			{"page online in tenant", "device_online_tenant", func() int {
				return len(c.Device.Query().Where(device.Online(true), device.IDGT(cursor)).Order(device.ByID()).Limit(20).AllX(ctx))
			}, 20},
			{"page online in product", "device_online_product", func() int {
				return len(c.Device.Query().Where(device.ProductID(second.ID), device.Online(true)).Order(device.ByID()).Limit(20).AllX(ctx))
			}, 20},
			{"page all in tenant", "device_tenant_id_id", func() int {
				return len(c.Device.Query().Where(device.IDGT(cursor)).Order(device.ByID()).Limit(20).AllX(ctx))
			}, 20},
			{"sweep stale", "device_online_last_seen", func() int {
				return len(c.Device.Query().Where(device.Online(true), device.LastSeenAtLT(seen.Add(-time.Duration(devices-200)*time.Millisecond))).Limit(500).AllX(free))
			}, 19},
			{"device by key", "device_product_id_device_key", func() int {
				return c.Device.Query().Where(device.ProductID(second.ID), device.DeviceKey("1001")).CountX(ctx)
			}, 1},
			{"my devices", "devicebinding_user_id_device_id", func() int {
				q := c.DeviceBinding.Query().Where(devicebinding.UserID(big.user.ID)).Order(devicebinding.ByDeviceID()).Limit(20)
				n := len(q.Clone().WithDevice().AllX(ctx))
				q.AllX(ctx) // explain the first of the two statements
				return n
			}, 1},
			{"sessions of device", "chatsession_tenant_id_device_id_id", func() int {
				return len(c.ChatSession.Query().Where(chatsession.DeviceID(big.device.ID)).Order(ent.Desc(chatsession.FieldID)).Limit(20).AllX(ctx))
			}, 1},
		}
		for _, tc := range cases {
			start := time.Now()
			require.Equal(t, tc.want, tc.run(), tc.name)
			took := time.Since(start)
			plan := explain(t, raw, *last)
			t.Logf("%-24s %8s", tc.name, took.Round(10*time.Microsecond))
			if raw.Dialect() == entdialect.Postgres {
				switch tc.name {
				case "my devices", "sessions of device":
					continue // a table of two rows is always read in full
				case "page online in tenant", "page all in tenant":
					// For a tenant with most of the devices, walking the primary
					// key is as good. It must not read or sort everything.
					require.Contains(t, plan, "Index Scan", tc.name)
					require.NotContains(t, plan, "Sort", tc.name)
					continue
				}
			}
			require.Contains(t, plan, tc.index, "%s: %s", tc.name, plan)
		}
	})
}

func explain(t *testing.T, drv entdialect.Driver, st store.Statement) string {
	t.Helper()
	q := "EXPLAIN " + st.SQL
	if drv.Dialect() == entdialect.SQLite {
		q = "EXPLAIN QUERY PLAN " + st.SQL
	}
	var rows entsql.Rows
	require.NoError(t, drv.Query(context.Background(), q, st.Args, &rows))
	defer rows.Close()
	cols, err := rows.Columns()
	require.NoError(t, err)
	var plan strings.Builder
	for rows.Next() {
		vals := make([]any, len(cols))
		for i := range vals {
			vals[i] = new(any)
		}
		require.NoError(t, rows.Scan(vals...))
		fmt.Fprintln(&plan, *vals[len(vals)-1].(*any))
	}
	require.NoError(t, rows.Err())
	return plan.String()
}
