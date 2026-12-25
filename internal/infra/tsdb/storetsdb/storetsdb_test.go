package storetsdb_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb/storetsdb"
)

var base = time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)

func newDevice(t *testing.T, s *store.Store, ctx context.Context) uuid.UUID {
	t.Helper()
	c := s.Client(ctx)
	p := c.Product.Create().SetKey(uuid.NewString()).SetName("Meter").SetCategory("generic").SetProtocol("mqtt-thing").SaveX(ctx)
	return c.Device.Create().SetProductID(p.ID).SetDeviceKey("d").SaveX(ctx).ID
}

func sample(dev uuid.UUID, offset time.Duration, v float64) tsdb.Sample {
	return tsdb.Sample{Series: tsdb.Series{Device: dev, Property: "p"}, At: base.Add(offset), Value: &v}
}

func values(samples []tsdb.Sample) []float64 {
	out := []float64{}
	for _, s := range samples {
		out = append(out, *s.Value)
	}
	return out
}

func TestWriteAndRead(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		ctx := storetest.Tenant(t, s)
		db := storetsdb.New(s)
		dev := newDevice(t, s, ctx)
		series := tsdb.Series{Device: dev, Property: "p"}
		text := ""
		require.NoError(t, db.Write(ctx, []tsdb.Sample{
			sample(dev, time.Second, 1), sample(dev, 2*time.Second, 2), sample(dev, time.Second, 99),
			{Series: series, At: base.Add(3 * time.Second), Quality: core.QualityBad},
			{Series: tsdb.Series{Device: dev, Property: "s"}, At: base, Text: &text, Quality: core.QualityUncertain},
		}))
		// Sent again, with one new sample and one that differs below a millisecond.
		require.NoError(t, db.Write(ctx, []tsdb.Sample{
			sample(dev, time.Second, 50), sample(dev, 2*time.Second+time.Microsecond, 51), sample(dev, 4*time.Second, 4),
		}))

		got, err := db.Read(ctx, series, tsdb.Range{}, tsdb.OldestFirst, 100)
		require.NoError(t, err)
		require.Len(t, got, 4)
		require.Equal(t, 1.0, *got[0].Value, "the first one written stays")
		require.Equal(t, 2.0, *got[1].Value)
		require.Nil(t, got[2].Value)
		require.Nil(t, got[2].Text)
		require.Equal(t, core.QualityBad, got[2].Quality)
		require.Equal(t, base.Add(time.Second), got[0].At)

		got, err = db.Read(ctx, series, tsdb.Range{}, tsdb.NewestFirst, 1)
		require.NoError(t, err)
		require.Equal(t, []float64{4}, values(got))
		got, err = db.Read(ctx, series, tsdb.Range{From: base.Add(time.Second), To: base.Add(2 * time.Second)}, tsdb.OldestFirst, 10)
		require.NoError(t, err)
		require.Equal(t, []float64{1}, values(got), "from is included, to is not")
		got, err = db.Read(ctx, series, tsdb.Range{From: base.Add(time.Second + time.Microsecond), To: base.Add(2*time.Second + time.Microsecond)}, tsdb.OldestFirst, 10)
		require.NoError(t, err)
		require.Equal(t, []float64{2}, values(got), "bounds between milliseconds")

		got, err = db.Read(ctx, tsdb.Series{Device: dev, Property: "s"}, tsdb.Range{}, tsdb.OldestFirst, 10)
		require.NoError(t, err)
		require.NotNil(t, got[0].Text)
		require.Empty(t, *got[0].Text)
		require.Equal(t, core.QualityUncertain, got[0].Quality)

		_, err = db.Read(ctx, series, tsdb.Range{}, tsdb.OldestFirst, 0)
		require.ErrorIs(t, err, tsdb.ErrInvalidQuery)

	})
}

func TestDeleteDevice(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		a, b := storetest.Tenant(t, s), storetest.Tenant(t, s)
		db := storetsdb.New(s)
		gone, kept := newDevice(t, s, a), uuid.New()
		rows := []tsdb.Sample{}
		for i := range 2500 {
			rows = append(rows, sample(gone, time.Duration(i)*time.Second, 1))
		}
		other := sample(gone, 0, 2)
		other.Property = "q"
		rows = append(rows, other, sample(kept, 0, 3))
		require.NoError(t, db.Write(a, rows))

		// The store does not depend on the device: deleting it leaves the data.
		s.Client(a).Device.DeleteOneID(gone).ExecX(a)
		require.Equal(t, 2502, s.Client(a).TelemetrySample.Query().CountX(a))

		n, err := db.DeleteDevice(b, gone)
		require.NoError(t, err)
		require.Zero(t, n, "not the other tenant's to delete")
		_, err = db.DeleteDevice(t.Context(), gone)
		require.ErrorIs(t, err, tenancy.ErrNoScope)
		_, err = db.DeleteDevice(tenancy.Bypass(t.Context(), tenancy.Background), gone)
		require.ErrorIs(t, err, tenancy.ErrNoScope)

		n, err = db.DeleteDevice(a, gone)
		require.NoError(t, err)
		require.Equal(t, 2501, n)
		require.Equal(t, 1, s.Client(a).TelemetrySample.Query().CountX(a))
		require.Equal(t, 1, s.Client(a).TelemetrySeries.Query().CountX(a))
		n, err = db.DeleteDevice(a, gone)
		require.NoError(t, err)
		require.Zero(t, n)
		// And it can be written again.
		require.NoError(t, db.Write(a, rows[:1]))
		got, err := db.Read(a, rows[0].Series, tsdb.Range{}, tsdb.OldestFirst, 10)
		require.NoError(t, err)
		require.Len(t, got, 1)
	})
}

// A writer that does not know of the deletion keeps going.
func TestDeleteDeviceWhileWriting(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		ctx := storetest.Tenant(t, s)
		db := storetsdb.New(s)
		device := uuid.New()
		require.NoError(t, db.Write(ctx, []tsdb.Sample{sample(device, 0, 0)}))
		done := make(chan error)
		go func() {
			for i := range 100 {
				if err := db.Write(ctx, []tsdb.Sample{sample(device, time.Duration(i+1)*time.Second, 1)}); err != nil {
					done <- err
					return
				}
			}
			done <- nil
		}()
		_, err := db.DeleteDevice(ctx, device)
		require.NoError(t, err)
		require.NoError(t, <-done)
		_, err = db.DeleteDevice(ctx, device)
		require.NoError(t, err)
		require.Zero(t, s.Client(ctx).TelemetrySample.Query().CountX(ctx))
		require.Zero(t, s.Client(ctx).TelemetrySeries.Query().CountX(ctx))
	})
}

// Several writers meet series that none of them has seen.
func TestConcurrentNewSeries(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		ctx := storetest.Tenant(t, s)
		db := storetsdb.New(s)
		devices := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
		const writers = 8
		var wg sync.WaitGroup
		errs := make([]error, writers)
		start := make(chan struct{})
		for w := range writers {
			wg.Go(func() {
				var batch []tsdb.Sample
				for i := range 40 {
					x := sample(devices[(i+w)%len(devices)], time.Duration(w)*time.Second, float64(i))
					x.Property = fmt.Sprint("p", i)
					batch = append(batch, x)
				}
				<-start
				errs[w] = db.Write(ctx, batch)
			})
		}
		close(start)
		wg.Wait()
		for _, err := range errs {
			require.NoError(t, err)
		}
		series := s.Client(ctx).TelemetrySeries.Query().AllX(ctx)
		seen := map[tsdb.Series]bool{}
		for _, x := range series {
			seen[tsdb.Series{Device: x.DeviceID, Property: x.Property}] = true
		}
		require.Len(t, series, len(seen))
		require.Equal(t, writers*40, s.Client(ctx).TelemetrySample.Query().CountX(ctx))
	})
}

func TestConcurrentResend(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		ctx := storetest.Tenant(t, s)
		db := storetsdb.New(s)
		dev := newDevice(t, s, ctx)
		batch := make([]tsdb.Sample, 1200)
		for i := range batch {
			batch[i] = sample(dev, time.Duration(i)*time.Second, float64(i))
		}
		var wg sync.WaitGroup
		errs := make([]error, 6)
		for i := range errs {
			wg.Go(func() { errs[i] = db.Write(ctx, batch[i*50:]) })
		}
		wg.Wait()
		for _, err := range errs {
			require.NoError(t, err)
		}
		require.Equal(t, len(batch), s.Client(ctx).TelemetrySample.Query().CountX(ctx))
	})
}

func TestBuckets(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		ctx := storetest.Tenant(t, s)
		db := storetsdb.New(s)
		dev := newDevice(t, s, ctx)
		series := tsdb.Series{Device: dev, Property: "p"}
		require.NoError(t, db.Write(ctx, []tsdb.Sample{
			sample(dev, 0, 5), sample(dev, 59999*time.Millisecond, 1),
			sample(dev, time.Minute, 7), // the edge belongs to the later bucket
			{Series: series, At: base.Add(90 * time.Second), Quality: core.QualityBad},
			{Series: series, At: base.Add(3 * time.Minute), Quality: core.QualityBad},
			sample(dev, 5*time.Minute, 9), // at the end of the range
		}))
		got, err := db.Buckets(ctx, series, tsdb.Range{From: base, To: base.Add(5 * time.Minute)}, time.Minute)
		require.NoError(t, err)
		require.Equal(t, []tsdb.Bucket{
			{Start: base, Count: 2, Min: 1, Max: 5, Sum: 6, First: 5, Last: 1},
			{Start: base.Add(time.Minute), Count: 1, Bad: 1, Min: 7, Max: 7, Sum: 7, First: 7, Last: 7},
			{Start: base.Add(3 * time.Minute), Bad: 1},
		}, got)

		// A range that starts inside a bucket.
		got, err = db.Buckets(ctx, series, tsdb.Range{From: base.Add(30 * time.Second), To: base.Add(time.Minute)}, time.Minute)
		require.NoError(t, err)
		require.Equal(t, []tsdb.Bucket{{Start: base, Count: 1, Min: 1, Max: 1, Sum: 1, First: 1, Last: 1}}, got)

		for _, empty := range []tsdb.Range{{From: base.Add(time.Hour), To: base.Add(2 * time.Hour)}, {From: base, To: base}} {
			got, err = db.Buckets(ctx, series, empty, time.Minute)
			require.NoError(t, err)
			require.Empty(t, got)
		}
		for _, bad := range []struct {
			r     tsdb.Range
			width time.Duration
		}{
			{tsdb.Range{From: base}, time.Minute},
			{tsdb.Range{From: base.Add(time.Second), To: base}, time.Minute},
			{tsdb.Range{From: base, To: base.Add(time.Hour)}, 0},
			{tsdb.Range{From: base, To: base.Add(time.Hour)}, time.Millisecond},
		} {
			_, err = db.Buckets(ctx, series, bad.r, bad.width)
			require.ErrorIs(t, err, tsdb.ErrInvalidQuery, "%v %v", bad.r, bad.width)
		}

		// More rows than one page of the scan, in one bucket and across many.
		many := make([]tsdb.Sample, 12001)
		for i := range many {
			many[i] = sample(dev, time.Hour+time.Duration(i)*time.Millisecond, 1)
		}
		require.NoError(t, db.Write(ctx, many))
		got, err = db.Buckets(ctx, series, tsdb.Range{From: base.Add(time.Hour), To: base.Add(2 * time.Hour)}, time.Hour)
		require.NoError(t, err)
		require.Len(t, got, 1)
		require.Equal(t, len(many), got[0].Count)
	})
}

func TestRetentionAndTenants(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		a, b := storetest.Tenant(t, s), storetest.Tenant(t, s)
		db := storetsdb.New(s)
		da, dbb := newDevice(t, s, a), newDevice(t, s, b)
		fill := func(ctx context.Context, dev uuid.UUID) {
			rows := make([]tsdb.Sample, 2500)
			for i := range rows {
				rows[i] = sample(dev, time.Duration(i)*time.Second, 1)
			}
			require.NoError(t, db.Write(ctx, rows))
		}
		fill(a, da)
		fill(b, dbb)

		other := tsdb.Series{Device: dbb, Property: "p"}
		got, err := db.Read(a, other, tsdb.Range{}, tsdb.OldestFirst, 10)
		require.NoError(t, err)
		require.Empty(t, got, "another tenant's samples")
		buckets, err := db.Buckets(a, other, tsdb.Range{From: base, To: base.Add(time.Hour)}, time.Hour)
		require.NoError(t, err)
		require.Empty(t, buckets)
		require.NoError(t, db.Write(a, []tsdb.Sample{sample(dbb, -time.Hour, 1)}), "a series of its own")
		require.Equal(t, 2500, s.Client(b).TelemetrySample.Query().CountX(b))
		n, err := db.DeleteDevice(a, dbb)
		require.NoError(t, err)
		require.Equal(t, 1, n, "only a's own")

		for _, ctx := range []context.Context{t.Context(), tenancy.Bypass(t.Context(), tenancy.Background)} {
			require.ErrorIs(t, db.Write(ctx, []tsdb.Sample{sample(da, -time.Hour, 1)}), tenancy.ErrNoScope)
			_, err = db.Read(ctx, other, tsdb.Range{}, tsdb.OldestFirst, 1)
			require.ErrorIs(t, err, tenancy.ErrNoScope)
		}
		_, err = db.DeleteBefore(t.Context(), base)
		require.ErrorIs(t, err, tenancy.ErrNoScope)

		n, err = db.DeleteBefore(a, base.Add(2100*time.Second))
		require.NoError(t, err)
		require.Equal(t, 2100, n)
		require.Equal(t, 400, s.Client(a).TelemetrySample.Query().CountX(a))
		require.Equal(t, 2500, s.Client(b).TelemetrySample.Query().CountX(b))
		n, err = db.DeleteBefore(tenancy.Bypass(t.Context(), tenancy.Background), base.Add(1000*time.Second))
		require.NoError(t, err)
		require.Equal(t, 1000, n)
		n, err = db.DeleteBefore(a, base)
		require.NoError(t, err)
		require.Zero(t, n)
	})
}
