package appapi

// The history of one property of a device.

import (
	"net/http"
	"strconv"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

// The bounds of a history query.
const (
	defaultPoints = 500
	maxPoints     = 2000
	maxBuckets    = 2000
	// maxSummarised is the most samples that one answer in intervals covers.
	maxSummarised = 100_000
	maxRange      = 366 * 24 * time.Hour
	defaultRange  = 24 * time.Hour
	maxWidth      = 31 * 24 * 60 * 60 // seconds
)

type pointBody struct {
	At      time.Time `json:"at"`
	Value   any       `json:"value"`
	Quality string    `json:"quality"`
}

type bucketBody struct {
	Start time.Time `json:"start"`
	Count int       `json:"count"`
	Bad   int       `json:"bad"`
	Min   *float64  `json:"min"`
	Max   *float64  `json:"max"`
	Avg   *float64  `json:"avg"`
	First *float64  `json:"first"`
	Last  *float64  `json:"last"`
}

type historyBody struct {
	Property string    `json:"property"`
	From     time.Time `json:"from"`
	To       time.Time `json:"to"`
	// Width is zero for points.
	Width   int          `json:"width_seconds"`
	Points  []pointBody  `json:"points"`
	Buckets []bucketBody `json:"buckets"`
	// Truncated: the range holds older samples than those answered with, or
	// summarised.
	Truncated bool `json:"truncated"`
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.User(http.MethodGet, "/devices/{device_id}/history", func(c *UserCall) (rest.Response, error) {
			a, err := d.access(c)
			if err != nil {
				return rest.Response{}, err
			}
			property, from, to, width, limit, err := historyQuery(c)
			if err != nil {
				return rest.Response{}, err
			}
			visible, err := d.svc.control.Properties(c.Context(), a.Device)
			if err != nil {
				return rest.Response{}, err
			}
			model := core.ThingModel{Properties: visible}
			p, ok := model.Property(property)
			switch {
			case !ok:
				return rest.Response{}, rest.Field("property", "unknown")
			case p.Type == core.TypeJSON:
				return rest.Response{}, rest.Field("property", iam.NotAllowed)
			}
			out := historyBody{Property: property, From: from, To: to, Width: width, Points: []pointBody{}, Buckets: []bucketBody{}}
			// What the server got before the access began is not the caller's,
			// whatever time the device gave it.
			series := tsdb.Series{Device: a.Device.ID, Property: property}
			r := tsdb.Range{From: from, To: to, Received: a.Since}
			if width > 0 {
				each := time.Duration(width) * time.Second
				if r, out.Truncated, err = telemetry.Bound(c.Context(), d.TSDB, series, r, each, maxSummarised); err != nil {
					return rest.Response{}, err
				}
				out.From = r.From
				intervals, err := telemetry.Summary(c.Context(), d.TSDB, series, r, each)
				if err != nil {
					return rest.Response{}, err
				}
				for _, b := range intervals {
					out.Buckets = append(out.Buckets, bucketBody{Start: b.Start.UTC(), Count: b.Count, Bad: b.Bad,
						Min: b.Min, Max: b.Max, Avg: b.Avg, First: b.First, Last: b.Last})
				}
				return rest.OK(out)
			}
			// One more than asked for shows whether there are older ones.
			points, err := telemetry.History(c.Context(), d.TSDB, series, r, limit+1)
			if err != nil {
				return rest.Response{}, err
			}
			if len(points) > limit {
				points, out.Truncated = points[1:], true
			}
			for _, pt := range points {
				out.Points = append(out.Points, pointBody{At: pt.At.UTC(), Value: pt.Value, Quality: quality(pt.Quality)})
			}
			return rest.OK(out)
		})
	})
}

// historyQuery reads and bounds the parameters of a history query.
func historyQuery(c *UserCall) (property string, from, to time.Time, width, limit int, err error) {
	var f rest.Fields
	at := func(name string, fallback time.Time) time.Time {
		v := c.Query(name)
		if v == "" {
			return fallback
		}
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			f.Add(name, iam.InvalidFormat)
			return fallback
		}
		return t.UTC()
	}
	count := func(name string, fallback, highest int) int {
		v := c.Query(name)
		if v == "" {
			return fallback
		}
		n, err := strconv.Atoi(v)
		switch {
		case err != nil:
			f.Add(name, iam.InvalidFormat)
		case n < 1 || n > highest:
			f.Add(name, "out_of_range")
		default:
			return n
		}
		return fallback
	}
	if property = c.Query("property"); property == "" {
		f.Add("property", iam.Required)
	}
	to = at("to", time.Now().UTC().Truncate(time.Millisecond))
	from = at("from", to.Add(-defaultRange))
	width, limit = count("width", 0, maxWidth), count("limit", defaultPoints, maxPoints)
	switch span := to.Sub(from); {
	case span <= 0 || span > maxRange:
		f.Add("from", "out_of_range")
	case width > 0 && span/(time.Duration(width)*time.Second) >= maxBuckets:
		f.Add("width", "out_of_range")
	}
	if list := f.List(); len(list) > 0 {
		err = rest.Refused(list...)
	}
	return property, from, to, width, limit, err
}
