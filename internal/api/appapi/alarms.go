package appapi

// Alarms of the caller's devices. The app words them from the codes and values.

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarmrule"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/product"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

const alarmNotFound = "alarm.not_found"

type alarmBody struct {
	ID           uuid.UUID `json:"id"`
	DeviceID     uuid.UUID `json:"device_id"`
	DeviceName   string    `json:"device_name"`
	Property     string    `json:"property"`
	PropertyName string    `json:"property_name"`
	Unit         *string   `json:"unit"`
	Severity     string    `json:"severity"`
	Active       bool      `json:"active"`
	// Value is what raised it.
	Value float64 `json:"value"`
	// Comparison and Threshold are those of the rule as it is now; null once
	// the rule has been deleted.
	Comparison     *string    `json:"comparison"`
	Threshold      *float64   `json:"threshold"`
	FirstAt        time.Time  `json:"first_at"`
	LastAt         time.Time  `json:"last_at"`
	ClearedAt      *time.Time `json:"cleared_at"`
	AcknowledgedAt *time.Time `json:"acknowledged_at"`
	// AcknowledgedBy is "user" or "operator"; who it was stays on the server.
	AcknowledgedBy *string `json:"acknowledged_by"`
}

// alarmGroups is how many groups of devices one query of alarms names at most:
// databases limit how long a condition may be.
const (
	alarmGroups  = 200
	alarmDevices = 2000
)

// visibleTo selects the alarms of devices that the caller has access to: those
// that the server was told of during the access, whatever time the device gave
// them. It returns conditions that are each queried by themselves and select
// disjoint alarms; none for no device.
func visibleTo(reach []device.Access) []predicate.Alarm {
	since := map[time.Time][]uuid.UUID{}
	var times []time.Time
	for _, a := range reach {
		t := a.Since.UTC()
		if _, ok := since[t]; !ok {
			times = append(times, t)
		}
		since[t] = append(since[t], a.Device.ID)
	}
	var out, parts []predicate.Alarm
	named := 0
	flush := func() {
		if len(parts) > 0 {
			out = append(out, alarm.Or(parts...))
		}
		parts, named = nil, 0
	}
	for _, t := range times {
		for ids := range slices.Chunk(since[t], alarmDevices) {
			if len(parts) == alarmGroups || named+len(ids) > alarmDevices {
				flush()
			}
			parts = append(parts, alarm.And(alarm.DeviceIDIn(ids...), alarm.RaisedAtGTE(t)))
			named += len(ids)
		}
	}
	flush()
	return out
}

// alarmViews renders alarms, reading their devices, products and rules in one
// go.
func (d *Deps) alarmViews(c *UserCall, rows []*ent.Alarm) ([]alarmBody, error) {
	ctx := c.Context()
	db := d.Infra.Store.Client(ctx)
	ids := make([]uuid.UUID, len(rows))
	var ruleIDs []uuid.UUID
	for i, a := range rows {
		ids[i] = a.DeviceID
		if a.RuleID != nil {
			ruleIDs = append(ruleIDs, *a.RuleID)
		}
	}
	found, err := db.Device.Query().Where(entdevice.IDIn(ids...)).WithProduct().All(ctx)
	if err != nil {
		return nil, err
	}
	devices := map[uuid.UUID]*ent.Device{}
	models := map[uuid.UUID]core.ThingModel{}
	for _, dev := range found {
		devices[dev.ID] = dev
		if _, ok := models[dev.ProductID]; !ok {
			if models[dev.ProductID], err = core.ParseThingModel(dev.Edges.Product.ThingModel); err != nil {
				return nil, err
			}
		}
	}
	rules := map[uuid.UUID]*ent.AlarmRule{}
	if len(ruleIDs) > 0 {
		list, err := db.AlarmRule.Query().Where(alarmrule.IDIn(ruleIDs...)).All(ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range list {
			rules[r.ID] = r
		}
	}
	out := make([]alarmBody, len(rows))
	for i, a := range rows {
		b := alarmBody{ID: a.ID, DeviceID: a.DeviceID, Property: a.Property, PropertyName: a.Property,
			Severity: string(a.Severity), Active: a.Active, Value: a.Value, FirstAt: a.FirstAt.UTC(), LastAt: a.LastAt.UTC(),
			ClearedAt: utc(a.ClearedAt), AcknowledgedAt: utc(a.AcknowledgedAt)}
		if a.AcknowledgedAt != nil {
			by := "operator"
			if strings.HasPrefix(a.AcknowledgedBy, device.AppActor) {
				by = "user"
			}
			b.AcknowledgedBy = &by
		}
		if dev := devices[a.DeviceID]; dev != nil {
			b.DeviceName = dev.Name
			if b.DeviceName == "" {
				b.DeviceName = dev.Edges.Product.Name
			}
			if p, ok := models[dev.ProductID].Property(a.Property); ok {
				b.PropertyName = product.LookOf(dev.Edges.Product, nil, nil, nil, c.reader()).Property(p).Name
				b.Unit = nullable(p.Unit)
			}
		}
		if a.RuleID != nil {
			if r := rules[*a.RuleID]; r != nil {
				sign, threshold := telemetry.Sign(r.Comparison), r.Threshold
				b.Comparison, b.Threshold = &sign, &threshold
			}
		}
		out[i] = b
	}
	return out, nil
}

// alarmPage lists the alarms of some of the caller's devices, newest first.
func (d *Deps) alarmPage(c *UserCall, list string, reach []device.Access, filters ...string) (rest.Response, error) {
	var active *bool
	if v := c.Query("active"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil || v != strconv.FormatBool(b) {
			return rest.Response{}, rest.Field("active", iam.InvalidFormat)
		}
		active = &b
	}
	p, err := c.Page(list, slices.Concat([]string{c.User.ID.String(), c.Query("active")}, filters)...)
	if err != nil {
		return rest.Response{}, err
	}
	var rows []*ent.Alarm
	for _, visible := range visibleTo(reach) {
		q := d.Infra.Store.Client(c.Context()).Alarm.Query().Where(visible).
			Order(alarm.ByID(sql.OrderDesc())).Limit(p.Fetch())
		if active != nil {
			q.Where(alarm.Active(*active))
		}
		if p.After != uuid.Nil {
			q.Where(alarm.IDLT(p.After))
		}
		found, err := q.All(c.Context())
		if err != nil {
			return rest.Response{}, err
		}
		// The newest of all that were found, however many queries it took.
		rows = append(rows, found...)
		slices.SortFunc(rows, func(a, b *ent.Alarm) int { return bytes.Compare(b.ID[:], a.ID[:]) })
		rows = rows[:min(len(rows), p.Fetch())]
	}
	views, err := d.alarmViews(c, rows)
	if err != nil {
		return rest.Response{}, err
	}
	out, err := rest.Paginate(p, views, func(b alarmBody) uuid.UUID { return b.ID }, func(b alarmBody) alarmBody { return b })
	if err != nil {
		return rest.Response{}, err
	}
	return rest.OK(out)
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.User(http.MethodGet, "/alarms", func(c *UserCall) (rest.Response, error) {
			reach, err := d.svc.devices.Reach(c.Context(), c.User.ID)
			if err != nil {
				return rest.Response{}, err
			}
			return d.alarmPage(c, "alarms", reach)
		})

		// A gateway's alarms are its own and those of what is behind it, as its
		// count is.
		rt.User(http.MethodGet, "/devices/{device_id}/alarms", func(c *UserCall) (rest.Response, error) {
			a, err := d.access(c)
			if err != nil {
				return rest.Response{}, err
			}
			behind, err := d.svc.devices.BehindGateway(c.Context(), c.User.ID, a, uuid.Nil, 0)
			if err != nil {
				return rest.Response{}, controlError(err)
			}
			return d.alarmPage(c, "device-alarms", append(behind, a), a.Device.ID.String())
		})

		rt.User(http.MethodPost, "/alarms/{alarm_id}/acknowledge", func(c *UserCall) (rest.Response, error) {
			id, err := c.PathID("alarm_id", alarmNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			db := d.Infra.Store.Client(c.Context())
			row, err := db.Alarm.Query().Where(alarm.ID(id)).Only(c.Context())
			if err != nil {
				return rest.Response{}, rest.Visible(err, alarmNotFound)
			}
			a, err := d.svc.devices.Access(c.Context(), c.User.ID, row.DeviceID)
			if err != nil {
				return rest.Response{}, notVisible(err)
			}
			visible, err := db.Alarm.Query().Where(alarm.ID(id), alarm.Or(visibleTo([]device.Access{a})...)).Exist(c.Context())
			if err != nil {
				return rest.Response{}, err
			}
			if !visible {
				return rest.Response{}, rest.E(http.StatusNotFound, alarmNotFound)
			}
			if err := requireOwner(a); err != nil {
				return rest.Response{}, err
			}
			err = d.svc.devices.WhileBound(c.Context(), c.User.ID, row.DeviceID, true, func(ctx context.Context) error {
				if row, err = telemetry.Acknowledge(ctx, d.Infra.Store, id, device.AppActor+c.User.ID.String()); err != nil {
					return err
				}
				return d.IAM.Audit(ctx, iam.Event{ActorType: iam.ActorUser, ActorID: c.User.ID, Action: "alarm.acknowledge",
					TargetType: "alarm", TargetID: id, IP: c.Client().IP()})
			})
			if err != nil {
				return rest.Response{}, notVisible(err)
			}
			views, err := d.alarmViews(c, []*ent.Alarm{row})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(views[0])
		})
	})
}

// notVisible words what says that the caller has no access as the alarm not
// being there.
func notVisible(err error) error {
	if errors.Is(err, device.ErrNotBound) {
		return rest.E(http.StatusNotFound, alarmNotFound)
	}
	return err
}
