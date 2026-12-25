package adminapi

// The figures of the overview. They are about devices and alarms only, which
// every kind of hardware has; all of them are counted by the database.

import (
	"context"
	"net/http"
	"slices"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
)

const (
	// addedWithin is how long a device counts as new.
	addedWithin = 7 * 24 * time.Hour
	// maxOverviewProducts bounds the products listed; the figures of all of
	// them count in the totals and the categories.
	maxOverviewProducts = 100
)

type deviceFigures struct {
	Total     int `json:"total"`
	Activated int `json:"activated"`
	Online    int `json:"online"`
	Added     int `json:"added_last_7_days"`
}

type alarmCounts struct {
	Info     int `json:"info"`
	Warning  int `json:"warning"`
	Critical int `json:"critical"`
}

type figures struct {
	Devices deviceFigures `json:"devices"`
	Alarms  alarmCounts   `json:"active_alarms"`
}

func (f *figures) add(o figures) {
	f.Devices.Total += o.Devices.Total
	f.Devices.Activated += o.Devices.Activated
	f.Devices.Online += o.Devices.Online
	f.Devices.Added += o.Devices.Added
	f.Alarms.Info += o.Alarms.Info
	f.Alarms.Warning += o.Alarms.Warning
	f.Alarms.Critical += o.Alarms.Critical
}

type categoryFigures struct {
	Category string `json:"category"`
	figures
}

type productFigures struct {
	ProductID uuid.UUID `json:"product_id"`
	Name      string    `json:"name"`
	Category  string    `json:"category"`
	figures
}

type overviewBody struct {
	figures
	Categories []categoryFigures `json:"categories"`
	Products   []productFigures  `json:"products"`
	// ProductsTotal counts all products, of which Products holds the first.
	ProductsTotal int `json:"products_total"`
}

func overview(ctx context.Context, d *Deps, now time.Time) (overviewBody, error) {
	out := overviewBody{Categories: []categoryFigures{}, Products: []productFigures{}}
	c := d.Infra.Store.Client(ctx)
	// Of every product only what the sums need: there are few beside the
	// devices.
	var products []struct {
		ID       uuid.UUID `json:"id"`
		Category string    `json:"category"`
	}
	err := c.Product.Query().Select(entproduct.FieldID, entproduct.FieldCategory).Scan(ctx, &products)
	if err != nil {
		return out, err
	}
	out.ProductsTotal = len(products)
	listed, err := c.Product.Query().Order(entproduct.ByName(), entproduct.ByID()).Limit(maxOverviewProducts).All(ctx)
	if err != nil {
		return out, err
	}
	byProduct := map[uuid.UUID]*figures{}
	for _, p := range products {
		byProduct[p.ID] = &figures{}
	}
	of := func(id uuid.UUID) *figures {
		if f := byProduct[id]; f != nil {
			return f
		}
		return &figures{} // a product added since the list was read
	}
	for _, q := range []struct {
		where []predicate.Device
		set   func(*figures, int)
	}{
		{nil, func(f *figures, n int) { f.Devices.Total = n }},
		{[]predicate.Device{entdevice.ActivatedAtNotNil()}, func(f *figures, n int) { f.Devices.Activated = n }},
		{[]predicate.Device{entdevice.Online(true)}, func(f *figures, n int) { f.Devices.Online = n }},
		{[]predicate.Device{entdevice.CreatedAtGTE(now.Add(-addedWithin))}, func(f *figures, n int) { f.Devices.Added = n }},
	} {
		var rows []struct {
			ProductID uuid.UUID `json:"product_id"`
			Count     int       `json:"count"`
		}
		err := c.Device.Query().Where(q.where...).GroupBy(entdevice.FieldProductID).Aggregate(ent.Count()).Scan(ctx, &rows)
		if err != nil {
			return out, err
		}
		for _, r := range rows {
			q.set(of(r.ProductID), r.Count)
		}
	}
	// Alarms are counted by the product of their device, which takes a join.
	var alarms []struct {
		Severity  string    `json:"severity"`
		ProductID uuid.UUID `json:"product_id"`
		Count     int       `json:"count"`
	}
	err = c.Alarm.Query().Where(alarm.Active(true)).GroupBy(alarm.FieldSeverity).
		Aggregate(func(s *sql.Selector) string {
			devices := sql.Table(entdevice.Table)
			s.Join(devices).On(s.C(alarm.FieldDeviceID), devices.C(entdevice.FieldID))
			s.GroupBy(devices.C(entdevice.FieldProductID))
			return sql.As(devices.C(entdevice.FieldProductID), "product_id")
		}, ent.Count()).Scan(ctx, &alarms)
	if err != nil {
		return out, err
	}
	for _, r := range alarms {
		f := of(r.ProductID)
		switch alarm.Severity(r.Severity) {
		case alarm.SeverityInfo:
			f.Alarms.Info = r.Count
		case alarm.SeverityWarning:
			f.Alarms.Warning = r.Count
		case alarm.SeverityCritical:
			f.Alarms.Critical = r.Count
		}
	}
	categories := map[string]*figures{}
	for _, p := range products {
		f := *byProduct[p.ID]
		if categories[p.Category] == nil {
			categories[p.Category] = &figures{}
		}
		categories[p.Category].add(f)
		out.add(f)
	}
	for _, p := range listed {
		out.Products = append(out.Products, productFigures{ProductID: p.ID, Name: p.Name, Category: p.Category,
			figures: *of(p.ID)})
	}
	names := make([]string, 0, len(categories))
	for name := range categories {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		out.Categories = append(out.Categories, categoryFigures{Category: name, figures: *categories[name]})
	}
	return out, nil
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodGet, "/overview", iam.DeviceRead, func(c *Call) (rest.Response, error) {
			out, err := overview(c.Context(), d, time.Now().UTC())
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})
	})
}
