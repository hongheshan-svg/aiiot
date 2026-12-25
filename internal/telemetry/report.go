package telemetry

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
)

// maxClockAhead is how far in the future a device's time may be.
const maxClockAhead = 10 * time.Minute

// Model returns the thing model of a product.
func Model(ctx context.Context, s *store.Store, product uuid.UUID) (core.ThingModel, error) {
	p, err := s.Client(ctx).Product.Get(ctx, product)
	if err != nil {
		return core.ThingModel{}, fmt.Errorf("telemetry: thing model: %w", err)
	}
	return core.ParseThingModel(p.ThingModel)
}

// Current is a value that may be the latest of its property, for Record.
type Current struct {
	property string
	at       time.Time
	quality  core.Quality
	value    value
}

// Normalized is what there is to keep of a report.
type Normalized struct {
	// Samples go into the time series store.
	Samples []tsdb.Sample
	// Current goes to Record; it has nothing of backfilled or failed readings.
	Current []Current
	// Values that are not kept: of properties the thing model does not have, of
	// the wrong type, and buffered ones from a time that has not come.
	Undeclared, Invalid, Future int
	// ClockAdjusted: a live report came from the future and has the time of its
	// arrival instead.
	ClockAdjusted bool
}

// Normalize checks a report of a device against the thing model of its product.
// received is when it arrived.
func Normalize(model core.ThingModel, device uuid.UUID, in core.PropertyReport, received time.Time) Normalized {
	var out Normalized
	at := in.At
	switch {
	case at.IsZero():
		at = received
	case at.After(received.Add(maxClockAhead)):
		// It would stay the latest value until that time comes.
		if in.Backfill {
			out.Future = len(in.Values) + len(in.Quality)
			return out
		}
		out.ClockAdjusted = true
		at = received
	}
	at = time.UnixMilli(at.UnixMilli()).UTC()

	ids := slices.Collect(maps.Keys(in.Values))
	for id, q := range in.Quality {
		if _, ok := in.Values[id]; !ok && q == core.QualityBad {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		p, ok := model.Property(id)
		if !ok {
			out.Undeclared++
			continue
		}
		s := tsdb.Sample{Series: tsdb.Series{Device: device, Property: id}, At: at}
		q := in.Quality[id]
		if q == core.QualityBad {
			// No value, but the gap in the series gets a reason.
			if p.Type != core.TypeJSON {
				s.Quality = q
				out.Samples = append(out.Samples, s)
			}
			continue
		}
		if q != "" {
			q = core.QualityUncertain // whatever else a device may claim
		}
		v, ok := coerce(p.Type, in.Values[id])
		if !ok {
			out.Invalid++
			continue
		}
		if v.number != nil || v.text != nil {
			s.Value, s.Text, s.Quality = v.number, v.text, q
			out.Samples = append(out.Samples, s)
		}
		if !in.Backfill {
			out.Current = append(out.Current, Current{id, at, q, v})
		}
	}
	return out
}
