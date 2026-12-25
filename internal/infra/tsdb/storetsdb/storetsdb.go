// Package storetsdb is the built-in time series driver: it keeps the samples in
// the project's own database through ent, in a narrow table that refers to a
// table of series. Importing it registers "store".
package storetsdb

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/telemetrysample"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/telemetryseries"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
)

const (
	// writeChunk is how many rows one insert holds, well below the limit of
	// parameters of either database.
	writeChunk = 500
	// deleteChunk is how many rows one delete removes.
	deleteChunk = 1000
	// scanPage is how many rows a bucket query reads at a time.
	scanPage = 5000
	// seriesPage is how many series retention works on at a time.
	seriesPage = 500
	// createAttempts is how often series are created in one statement while
	// others create the same.
	createAttempts = 5
)

func init() {
	tsdb.Register(config.TSDBStore, func(_ context.Context, _ config.TSDB, env tsdb.Env) (tsdb.Store, error) {
		if env.Store == nil {
			return nil, errors.New("needs the relational store")
		}
		return New(env.Store), nil
	})
}

// Driver implements tsdb.Store on a store.Store.
type Driver struct{ s *store.Store }

var _ tsdb.Store = (*Driver)(nil)

// New returns the driver over an open store, which it does not close.
func New(s *store.Store) *Driver { return &Driver{s: s} }

// Ping implements tsdb.Store.
func (d *Driver) Ping(ctx context.Context) error { return d.s.Ping(ctx) }

// Close implements tsdb.Store.
func (d *Driver) Close() error { return nil }

func tenantBound(ctx context.Context) error {
	scope, err := tenancy.FromContext(ctx)
	if err != nil {
		return fmt.Errorf("tsdb: %w", err)
	}
	if _, ok := scope.Tenant(); !ok {
		return fmt.Errorf("tsdb: no tenant is bound: %w", tenancy.ErrNoScope)
	}
	return nil
}

// key identifies a stored sample.
type key struct {
	series int
	at     int64
}

type row struct {
	series int
	tsdb.Sample
}

func keyOf(r row) key { return key{r.series, r.At.UnixMilli()} }

// Write implements tsdb.Store.
func (d *Driver) Write(ctx context.Context, samples []tsdb.Sample) error {
	if err := tenantBound(ctx); err != nil {
		return err
	}
	var err error
	// Once more if a series is removed while its samples are being written.
	for range 2 {
		if err = d.writeSamples(ctx, samples); !store.IsBadReference(err) {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("tsdb: write: %w", err)
	}
	return nil
}

func (d *Driver) writeSamples(ctx context.Context, samples []tsdb.Sample) error {
	for chunk := range slices.Chunk(samples, writeChunk) {
		ids, err := d.ensureSeries(ctx, chunk)
		if err != nil {
			return err
		}
		seen := make(map[key]bool, len(chunk))
		rows := make([]row, 0, len(chunk))
		for _, s := range chunk {
			r := row{ids[s.Series], s}
			if k := keyOf(r); !seen[k] {
				seen[k] = true
				rows = append(rows, r)
			}
		}
		slices.SortFunc(rows, func(a, b row) int {
			return cmp.Or(cmp.Compare(a.series, b.series), a.At.Compare(b.At))
		})
		if err := d.write(ctx, rows); err != nil {
			return err
		}
	}
	return nil
}

// findSeries returns the ids of those of the wanted series that exist.
func (d *Driver) findSeries(ctx context.Context, wanted []tsdb.Series) (map[tsdb.Series]int, error) {
	devices, properties := map[uuid.UUID]bool{}, map[string]bool{}
	for _, s := range wanted {
		devices[s.Device], properties[s.Property] = true, true
	}
	found, err := d.s.Client(ctx).TelemetrySeries.Query().Where(
		telemetryseries.DeviceIDIn(slices.Collect(maps.Keys(devices))...),
		telemetryseries.PropertyIn(slices.Collect(maps.Keys(properties))...),
	).All(ctx)
	if err != nil {
		return nil, err
	}
	ids := make(map[tsdb.Series]int, len(found))
	for _, f := range found {
		ids[tsdb.Series{Device: f.DeviceID, Property: f.Property}] = f.ID
	}
	return ids, nil
}

// ensureSeries returns the ids of the series of the samples, creating those
// that are new. Somebody else may be creating the same ones: the unique index
// lets one of the two win, and the other looks again.
func (d *Driver) ensureSeries(ctx context.Context, samples []tsdb.Sample) (map[tsdb.Series]int, error) {
	distinct := map[tsdb.Series]bool{}
	for _, s := range samples {
		distinct[s.Series] = true
	}
	wanted := slices.Collect(maps.Keys(distinct))
	for attempt := 0; ; attempt++ {
		ids, err := d.findSeries(ctx, wanted)
		if err != nil {
			return nil, err
		}
		var missing []tsdb.Series
		for _, s := range wanted {
			if _, ok := ids[s]; !ok {
				missing = append(missing, s)
			}
		}
		if len(missing) == 0 {
			return ids, nil
		}
		// Writers that insert in one order wait for each other; in different
		// orders PostgreSQL would find them deadlocked.
		slices.SortFunc(missing, func(a, b tsdb.Series) int {
			return cmp.Or(bytes.Compare(a.Device[:], b.Device[:]), cmp.Compare(a.Property, b.Property))
		})
		// In the end one at a time, so that others cannot keep the batch out.
		if attempt >= createAttempts {
			missing = missing[:1]
		}
		if attempt >= createAttempts+len(wanted) {
			return nil, errors.New("could not create the series")
		}
		c := d.s.Client(ctx)
		err = c.TelemetrySeries.MapCreateBulk(missing, func(b *ent.TelemetrySeriesCreate, i int) {
			b.SetDeviceID(missing[i].Device).SetProperty(missing[i].Property)
		}).Exec(ctx)
		if err != nil && !store.IsDuplicate(err) {
			return nil, err
		}
	}
}

// write inserts rows with distinct keys. Sending data again is rare, so it
// inserts first and looks for what is there only when the database refuses.
func (d *Driver) write(ctx context.Context, rows []row) error {
	for range 3 {
		if len(rows) == 0 {
			return nil
		}
		err := d.insert(ctx, rows)
		if !store.IsDuplicate(err) {
			return err
		}
		if rows, err = d.missing(ctx, rows); err != nil {
			return err
		}
	}
	// Others are writing the same samples: take them one at a time.
	for _, r := range rows {
		if err := d.insert(ctx, []row{r}); err != nil && !store.IsDuplicate(err) {
			return err
		}
	}
	return nil
}

func (d *Driver) insert(ctx context.Context, rows []row) error {
	c := d.s.Client(ctx)
	return c.TelemetrySample.MapCreateBulk(rows, func(b *ent.TelemetrySampleCreate, i int) {
		r := rows[i]
		received := r.Received
		if received.IsZero() {
			received = time.Now()
		}
		b.SetSeriesID(r.series).SetAtMs(r.At.UnixMilli()).SetReceivedMs(received.UnixMilli()).
			SetNillableValue(r.Value).SetNillableText(r.Text).SetQuality(string(r.Quality))
	}).Exec(ctx)
}

// missing returns the rows that are not stored yet.
func (d *Driver) missing(ctx context.Context, rows []row) ([]row, error) {
	series, times := map[int]bool{}, map[int64]bool{}
	for _, r := range rows {
		series[r.series], times[r.At.UnixMilli()] = true, true
	}
	found, err := d.s.Client(ctx).TelemetrySample.Query().Where(
		telemetrysample.SeriesIDIn(slices.Collect(maps.Keys(series))...),
		telemetrysample.AtMsIn(slices.Collect(maps.Keys(times))...),
	).All(ctx)
	if err != nil {
		return nil, err
	}
	stored := make(map[key]bool, len(found))
	for _, f := range found {
		stored[key{f.SeriesID, f.AtMs}] = true
	}
	return slices.DeleteFunc(slices.Clone(rows), func(r row) bool { return stored[keyOf(r)] }), nil
}

// seriesID returns the id of a series, if anything was ever written to it.
func (d *Driver) seriesID(ctx context.Context, s tsdb.Series) (int, bool, error) {
	ids, err := d.findSeries(ctx, []tsdb.Series{s})
	id, ok := ids[s]
	return id, ok, err
}

func (d *Driver) query(ctx context.Context, series int, r tsdb.Range) *ent.TelemetrySampleQuery {
	q := d.s.Client(ctx).TelemetrySample.Query().Where(telemetrysample.SeriesID(series))
	// Rounded up, so that a bound between two milliseconds keeps its meaning.
	if !r.From.IsZero() {
		q.Where(telemetrysample.AtMsGTE(ceilMs(r.From)))
	}
	if !r.To.IsZero() {
		q.Where(telemetrysample.AtMsLT(ceilMs(r.To)))
	}
	// Rounded up as well, against the truncated stamp: in doubt it is left out.
	if !r.Received.IsZero() {
		q.Where(telemetrysample.ReceivedMsGTE(ceilMs(r.Received)))
	}
	return q
}

func ceilMs(t time.Time) int64 {
	ms := t.UnixMilli()
	if time.UnixMilli(ms).Before(t) {
		ms++
	}
	return ms
}

// Read implements tsdb.Store.
func (d *Driver) Read(ctx context.Context, s tsdb.Series, r tsdb.Range, order tsdb.Order, limit int) ([]tsdb.Sample, error) {
	if err := tenantBound(ctx); err != nil {
		return nil, err
	}
	if limit < 1 || limit > tsdb.MaxRead {
		return nil, fmt.Errorf("%w: limit %d is not between 1 and %d", tsdb.ErrInvalidQuery, limit, tsdb.MaxRead)
	}
	by := ent.Asc(telemetrysample.FieldAtMs)
	if order == tsdb.NewestFirst {
		by = ent.Desc(telemetrysample.FieldAtMs)
	}
	id, ok, err := d.seriesID(ctx, s)
	if err != nil {
		return nil, fmt.Errorf("tsdb: read: %w", err)
	}
	if !ok {
		return []tsdb.Sample{}, nil
	}
	rows, err := d.query(ctx, id, r).Order(by).Limit(limit).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("tsdb: read: %w", err)
	}
	out := make([]tsdb.Sample, len(rows))
	for i, row := range rows {
		out[i] = tsdb.Sample{Series: s, At: time.UnixMilli(row.AtMs).UTC(), Value: row.Value, Text: row.Text,
			Quality: core.Quality(row.Quality)}
	}
	return out, nil
}

// Buckets implements tsdb.Store. The database only delivers the rows; the
// summaries are computed here.
func (d *Driver) Buckets(ctx context.Context, s tsdb.Series, r tsdb.Range, width time.Duration) ([]tsdb.Bucket, error) {
	if err := tenantBound(ctx); err != nil {
		return nil, err
	}
	if err := r.Check(width); err != nil {
		return nil, err
	}
	w := width.Milliseconds()
	var out []tsdb.Bucket
	current := int64(0)
	id, ok, err := d.seriesID(ctx, s)
	if err != nil {
		return nil, fmt.Errorf("tsdb: buckets: %w", err)
	}
	if !ok {
		return out, nil
	}
	for {
		rows, err := d.query(ctx, id, r).Order(ent.Asc(telemetrysample.FieldAtMs)).Limit(scanPage).All(ctx)
		if err != nil {
			return nil, fmt.Errorf("tsdb: buckets: %w", err)
		}
		for _, row := range rows {
			start := row.AtMs - ((row.AtMs%w)+w)%w
			if len(out) == 0 || start != current {
				current = start
				out = append(out, tsdb.Bucket{Start: time.UnixMilli(start).UTC()})
			}
			add(&out[len(out)-1], row)
		}
		if len(rows) < scanPage {
			return out, nil
		}
		// Times are unique within a series, so the next page starts after the last.
		r.From = time.UnixMilli(rows[len(rows)-1].AtMs + 1)
	}
}

func add(b *tsdb.Bucket, row *ent.TelemetrySample) {
	if core.Quality(row.Quality) == core.QualityBad {
		b.Bad++
	}
	if row.Value == nil {
		return
	}
	v := *row.Value
	if b.Count == 0 {
		b.Min, b.Max, b.First = v, v, v
	}
	b.Count++
	b.Min, b.Max, b.Sum, b.Last = min(b.Min, v), max(b.Max, v), b.Sum+v, v
}

// DeleteBefore implements tsdb.Store. It goes through the series a page at a
// time, so that the index on (series, time) finds what is old. The series stay,
// also when they are empty.
func (d *Driver) DeleteBefore(ctx context.Context, t time.Time) (int, error) {
	total, after := 0, 0
	for {
		series, err := d.s.Client(ctx).TelemetrySeries.Query().Where(telemetryseries.IDGT(after)).
			Order(ent.Asc(telemetryseries.FieldID)).Limit(seriesPage).IDs(ctx)
		if err != nil {
			return total, fmt.Errorf("tsdb: delete: %w", err)
		}
		if len(series) == 0 {
			return total, nil
		}
		n, err := d.deleteSamples(ctx, telemetrysample.SeriesIDIn(series...), telemetrysample.AtMsLT(ceilMs(t)))
		total += n
		if err != nil {
			return total, fmt.Errorf("tsdb: delete: %w", err)
		}
		after = series[len(series)-1]
	}
}

// DeleteDevice implements tsdb.Store.
func (d *Driver) DeleteDevice(ctx context.Context, device uuid.UUID) (int, error) {
	if err := tenantBound(ctx); err != nil {
		return 0, err
	}
	total := 0
	for {
		series, err := d.s.Client(ctx).TelemetrySeries.Query().Where(telemetryseries.DeviceID(device)).
			Limit(seriesPage).IDs(ctx)
		if err != nil {
			return total, fmt.Errorf("tsdb: delete device: %w", err)
		}
		if len(series) == 0 {
			return total, nil
		}
		n, err := d.deleteSamples(ctx, telemetrysample.SeriesIDIn(series...))
		total += n
		if err != nil {
			return total, fmt.Errorf("tsdb: delete device: %w", err)
		}
		// A writer may have added samples since: then go round again.
		_, err = d.s.Client(ctx).TelemetrySeries.Delete().Where(telemetryseries.IDIn(series...)).Exec(ctx)
		if err != nil && !store.IsBadReference(err) {
			return total, fmt.Errorf("tsdb: delete device: %w", err)
		}
		if err := ctx.Err(); err != nil {
			return total, fmt.Errorf("tsdb: delete device: %w", err)
		}
	}
}

// deleteSamples removes the matching samples, deleteChunk at a time.
func (d *Driver) deleteSamples(ctx context.Context, where ...predicate.TelemetrySample) (int, error) {
	total := 0
	for {
		c := d.s.Client(ctx)
		ids, err := c.TelemetrySample.Query().Where(where...).Limit(deleteChunk).IDs(ctx)
		if err != nil {
			return total, err
		}
		if len(ids) > 0 {
			n, err := c.TelemetrySample.Delete().Where(telemetrysample.IDIn(ids...)).Exec(ctx)
			total += n
			if err != nil {
				return total, err
			}
		}
		if len(ids) < deleteChunk {
			return total, nil
		}
	}
}
