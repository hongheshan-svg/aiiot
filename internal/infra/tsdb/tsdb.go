// Package tsdb is the time series contract: what devices measured, over time.
// It is separate from the relational store so that a dedicated time series
// database can take its place.
//
// The tenant comes from the context, as with the store: bind it with
// tenancy.WithTenant. Writing and reading without a bound tenant fail, so a
// driver never mixes the series of two tenants.
//
// Times are stored in UTC with millisecond precision. A series is one property
// of one device.
package tsdb

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
)

// MaxBuckets bounds how many buckets one query may span, and MaxRead how many
// samples one Read returns.
const (
	MaxBuckets = 10000
	MaxRead    = 10000
)

// ErrInvalidQuery reports a query that no driver accepts.
var ErrInvalidQuery = errors.New("tsdb: invalid query")

// Series names one series.
type Series struct {
	Device   uuid.UUID
	Property string
}

// Sample is a value of a series at one time. Value and Text are both nil when
// there is no value, as for a reading that failed.
type Sample struct {
	Series
	At time.Time
	// Received is when the server got it; zero when written is now.
	Received time.Time
	Value    *float64
	Text     *string
	// Quality is empty for a good value.
	Quality core.Quality
}

// Range is the half-open interval [From, To). A zero end is unbounded.
type Range struct {
	From, To time.Time
	// Received, unless zero, leaves out what the server got before it.
	Received time.Time
}

// Order says which end of a range Read starts at.
type Order int

// The orders.
const (
	OldestFirst Order = iota
	NewestFirst
)

// Bucket summarises the samples of one interval.
type Bucket struct {
	// Start is the start of the interval, a multiple of the width counted from
	// the Unix epoch. The first bucket of a range may start before it, but only
	// holds samples inside the range.
	Start time.Time
	// Count is the number of numeric values; Min, Max, Sum, First and Last
	// describe them and are zero when it is zero. Bad counts the samples of bad
	// quality, so that a failed reading differs from no reading.
	Count, Bad int
	Min, Max   float64
	Sum        float64
	First      float64
	Last       float64
}

// Store is implemented by every driver and is safe for concurrent use.
type Store interface {
	// Write stores samples. A sample whose series and time are already stored is
	// ignored: the first one written stays, so sending data again is harmless.
	// The store does not know which devices exist. Write is not atomic over the
	// batch, and must not be called inside a transaction of the relational store.
	Write(ctx context.Context, samples []Sample) error
	// Read returns at most limit samples of a series in a range; limit is
	// between 1 and MaxRead.
	Read(ctx context.Context, s Series, r Range, order Order, limit int) ([]Sample, error)
	// Buckets summarises a range, both ends of which must be set, in intervals
	// of width, at least a millisecond. Empty buckets are left out. The range
	// may span at most MaxBuckets of them.
	Buckets(ctx context.Context, s Series, r Range, width time.Duration) ([]Bucket, error)
	// DeleteBefore removes the samples older than t, in small batches so that it
	// does not hold up writers, and returns how many it removed, also on error.
	// With a bound tenant it removes that tenant's; under a tenancy bypass,
	// everybody's.
	DeleteBefore(ctx context.Context, t time.Time) (int, error)
	// DeleteDevice removes all data of one device of the bound tenant, in small
	// batches, and returns how many samples it removed, also on error. Nothing
	// removes it otherwise: whoever deletes a device has to call this, which
	// nothing does yet, since devices cannot be deleted so far.
	DeleteDevice(ctx context.Context, device uuid.UUID) (int, error)
	// Ping checks that the store is usable.
	Ping(ctx context.Context) error
	// Close releases the store.
	Close() error
}

// Env is what drivers get besides their config. Store is the relational store,
// for drivers that keep their data in it; they do not close it.
type Env struct {
	driver.Env
	Store *store.Store
}

// Factory opens a Store.
type Factory func(ctx context.Context, cfg config.TSDB, env Env) (Store, error)

type source struct {
	cfg config.TSDB
	db  *store.Store
}

var registry = driver.NewRegistry[source, Store]("tsdb")

// Register makes a driver available to Open. It panics on a duplicate name.
func Register(name string, f Factory) {
	registry.Register(name, func(ctx context.Context, s source, env driver.Env) (Store, error) {
		return f(ctx, s.cfg, Env{Env: env, Store: s.db})
	})
}

// Open opens the driver named by cfg.Driver.
func Open(ctx context.Context, cfg config.TSDB, env Env) (Store, error) {
	return registry.Open(ctx, cfg.Driver, source{cfg, env.Store}, env.Env)
}

// Check validates a bucket query, for drivers.
func (r Range) Check(width time.Duration) error {
	if r.From.IsZero() || r.To.IsZero() || r.From.After(r.To) {
		return errors.Join(ErrInvalidQuery, errors.New("tsdb: a bucket query needs both ends of the range, in order"))
	}
	if width < time.Millisecond || width%time.Millisecond != 0 {
		return errors.Join(ErrInvalidQuery, errors.New("tsdb: the width must be a whole number of milliseconds"))
	}
	if r.To.Sub(r.From)/width >= MaxBuckets {
		return errors.Join(ErrInvalidQuery, errors.New("tsdb: the range spans too many buckets; widen them"))
	}
	return nil
}
