package adminapi

import (
	"context"
	"encoding/json/jsontext"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/deviceshadow"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

const (
	defaultPoints = 500
	maxPoints     = 5000
	maxBuckets    = 2000
	maxRange      = 366 * 24 * time.Hour
	defaultRange  = 24 * time.Hour
	maxWidth      = 31 * 24 * 60 * 60 // seconds
)

type valueBody struct {
	Property string         `json:"property"`
	Value    jsontext.Value `json:"value"`
	At       time.Time      `json:"at"`
	Quality  string         `json:"quality"`
}

// quality names the good quality, which is stored as none.
func quality(q core.Quality) string {
	if q == "" {
		return "good"
	}
	return string(q)
}

func valueView(v telemetry.LatestValue) valueBody {
	return valueBody{Property: v.Property, Value: deviceJSON(v.Value), At: v.At.UTC(), Quality: quality(v.Quality)}
}

type latestBody struct {
	Items []valueBody `json:"items"`
	// Failed says, by property, why the last change from the app, or a command
	// that carried it, was given up.
	Failed map[string]failureBody `json:"failed,omitempty"`
}

type failureBody struct {
	Code string    `json:"code"`
	At   time.Time `json:"at"`
}

// failures are the failed changes of a device.
func failures(ctx context.Context, d *Deps, id uuid.UUID) (map[string]failureBody, error) {
	row, err := d.Infra.Store.Client(ctx).DeviceShadow.Query().Where(deviceshadow.DeviceID(id)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	failed, err := downlink.Failures(ctx, d.Infra.Store, row)
	out := map[string]failureBody{}
	for property, f := range failed {
		out[property] = failureBody{Code: f.Code, At: f.At}
	}
	return out, err
}

type pointBody struct {
	At      time.Time `json:"at"`
	Value   any       `json:"value"`
	Quality string    `json:"quality"`
}

type historyBody struct {
	Property string      `json:"property"`
	From     time.Time   `json:"from"`
	To       time.Time   `json:"to"`
	Points   []pointBody `json:"points"`
	// Truncated: the range holds older samples than these.
	Truncated bool `json:"truncated"`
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

type bucketsBody struct {
	Property string       `json:"property"`
	From     time.Time    `json:"from"`
	To       time.Time    `json:"to"`
	Width    int          `json:"width_seconds"`
	Buckets  []bucketBody `json:"buckets"`
}

// modelOf is the thing model of a product.
func modelOf(p *ent.Product) (core.ThingModel, error) { return core.ParseThingModel(p.ThingModel) }

// series reads which series and range a history operation asks for. more reads
// its further parameters.
func series(c *Call, d *Deps, more func(*rest.Fields)) (tsdb.Series, tsdb.Range, error) {
	id, err := c.PathID("device_id", deviceNotFound)
	if err != nil {
		return tsdb.Series{}, tsdb.Range{}, err
	}
	property := c.Query("property")
	var r tsdb.Range
	err = parameters(func(f *rest.Fields) {
		if property == "" {
			f.Add("property", iam.Required)
		}
		r.To = queryTime(c, f, "to", time.Now().UTC().Truncate(time.Millisecond))
		r.From = queryTime(c, f, "from", r.To.Add(-defaultRange))
		if span := r.To.Sub(r.From); span <= 0 || span > maxRange {
			f.Add("from", outOfRange)
		}
		more(f)
	})
	if err != nil {
		return tsdb.Series{}, r, err
	}
	dev, err := findDevice(c.Context(), d, id)
	if err != nil {
		return tsdb.Series{}, r, err
	}
	model, err := modelOf(dev.Edges.Product)
	if err != nil {
		return tsdb.Series{}, r, err
	}
	p, ok := model.Property(property)
	switch {
	case !ok:
		return tsdb.Series{}, r, rest.Field("property", unknownValue)
	case p.Type == core.TypeJSON:
		return tsdb.Series{}, r, rest.Field("property", iam.NotAllowed)
	}
	return tsdb.Series{Device: id, Property: property}, r, nil
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodGet, "/devices/{device_id}/data", iam.DeviceRead, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("device_id", deviceNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			if _, err := findDevice(c.Context(), d, id); err != nil {
				return rest.Response{}, err
			}
			latest, err := telemetry.Latest(c.Context(), d.Infra.Store, id)
			if err != nil {
				return rest.Response{}, err
			}
			out := latestBody{Items: []valueBody{}}
			if out.Failed, err = failures(c.Context(), d, id); err != nil {
				return rest.Response{}, err
			}
			for _, v := range latest {
				out.Items = append(out.Items, valueView(v))
			}
			return rest.OK(out)
		})

		rt.Tenant(http.MethodGet, "/devices/{device_id}/history", iam.DeviceRead, func(c *Call) (rest.Response, error) {
			limit := defaultPoints
			s, r, err := series(c, d, func(f *rest.Fields) { limit = queryInt(c, f, "limit", defaultPoints, 1, maxPoints) })
			if err != nil {
				return rest.Response{}, err
			}
			// One more than asked for shows whether there are older ones.
			points, err := telemetry.History(c.Context(), d.TSDB, s, r, limit+1)
			if err != nil {
				return rest.Response{}, err
			}
			out := historyBody{Property: s.Property, From: r.From, To: r.To, Points: []pointBody{}}
			if len(points) > limit {
				points, out.Truncated = points[1:], true
			}
			for _, p := range points {
				out.Points = append(out.Points, pointBody{At: p.At.UTC(), Value: p.Value, Quality: quality(p.Quality)})
			}
			return rest.OK(out)
		})

		rt.Tenant(http.MethodGet, "/devices/{device_id}/history/buckets", iam.DeviceRead, func(c *Call) (rest.Response, error) {
			var width int
			s, r, err := series(c, d, func(f *rest.Fields) {
				if c.Query("width") == "" {
					f.Add("width", iam.Required)
					return
				}
				width = queryInt(c, f, "width", 0, 1, maxWidth)
			})
			if err != nil {
				return rest.Response{}, err
			}
			w := time.Duration(width) * time.Second
			if r.To.Sub(r.From)/w >= maxBuckets {
				return rest.Response{}, rest.Field("width", outOfRange)
			}
			intervals, err := telemetry.Summary(c.Context(), d.TSDB, s, r, w)
			if err != nil {
				return rest.Response{}, err
			}
			out := bucketsBody{Property: s.Property, From: r.From, To: r.To, Width: width, Buckets: []bucketBody{}}
			for _, b := range intervals {
				out.Buckets = append(out.Buckets, bucketBody{Start: b.Start.UTC(), Count: b.Count, Bad: b.Bad,
					Min: b.Min, Max: b.Max, Avg: b.Avg, First: b.First, Last: b.Last})
			}
			return rest.OK(out)
		})
	})
}
