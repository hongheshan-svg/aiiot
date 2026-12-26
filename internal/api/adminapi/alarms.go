package adminapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarmrule"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/push"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

type alarmBody struct {
	ID           uuid.UUID  `json:"id"`
	RuleID       *uuid.UUID `json:"rule_id"`
	DeviceID     uuid.UUID  `json:"device_id"`
	DeviceName   string     `json:"device_name"`
	DeviceKey    string     `json:"device_key"`
	ProductID    uuid.UUID  `json:"product_id"`
	Category     string     `json:"category"`
	Property     string     `json:"property"`
	PropertyName string     `json:"property_name"`
	Unit         string     `json:"unit"`
	Severity     string     `json:"severity"`
	Active       bool       `json:"active"`
	// Value is what raised it.
	Value          float64    `json:"value"`
	Count          int        `json:"count"`
	FirstAt        time.Time  `json:"first_at"`
	LastAt         time.Time  `json:"last_at"`
	ClearedAt      *time.Time `json:"cleared_at"`
	AcknowledgedAt *time.Time `json:"acknowledged_at"`
	AcknowledgedBy string     `json:"acknowledged_by"`
	// Push says to how many people the alarm was pushed, never to whom.
	Push push.Counts `json:"push"`
}

// categoryList splits the category filter; nil means none.
func categoryList(v string) []string {
	if v == "" {
		return nil
	}
	return strings.Split(v, ",")
}

type alarmList struct {
	rest.List[alarmBody]
	Total int `json:"total"`
}

// alarmViews renders alarms, reading their devices and products in one go.
func alarmViews(ctx context.Context, d *Deps, rows []*ent.Alarm) ([]alarmBody, error) {
	ids := make([]uuid.UUID, len(rows))
	for i, a := range rows {
		ids[i] = a.DeviceID
	}
	found, err := d.Infra.Store.Client(ctx).Device.Query().Where(entdevice.IDIn(ids...)).WithProduct().All(ctx)
	if err != nil {
		return nil, err
	}
	devices := map[uuid.UUID]*ent.Device{}
	models := map[uuid.UUID]core.ThingModel{}
	for _, dev := range found {
		devices[dev.ID] = dev
		if _, ok := models[dev.ProductID]; !ok {
			if models[dev.ProductID], err = modelOf(dev.Edges.Product); err != nil {
				return nil, err
			}
		}
	}
	alarms := make([]uuid.UUID, len(rows))
	for i, a := range rows {
		alarms[i] = a.ID
	}
	pushed, err := push.Status(ctx, d.Infra.Store, alarms)
	if err != nil {
		return nil, err
	}
	out := make([]alarmBody, len(rows))
	for i, a := range rows {
		b := alarmBody{ID: a.ID, RuleID: a.RuleID, DeviceID: a.DeviceID, Property: a.Property, Severity: string(a.Severity),
			Active: a.Active, Value: a.Value, Count: a.Count, FirstAt: a.FirstAt.UTC(), LastAt: a.LastAt.UTC(),
			ClearedAt: utc(a.ClearedAt), AcknowledgedAt: utc(a.AcknowledgedAt), AcknowledgedBy: a.AcknowledgedBy, Push: pushed[a.ID]}
		if dev := devices[a.DeviceID]; dev != nil {
			b.DeviceName, b.DeviceKey = dev.Name, dev.DeviceKey
			b.ProductID, b.Category = dev.ProductID, dev.Edges.Product.Category
			if p, ok := models[dev.ProductID].Property(a.Property); ok {
				b.PropertyName, b.Unit = p.Name, p.Unit
			}
		}
		out[i] = b
	}
	return out, nil
}

type ruleBody struct {
	ID             uuid.UUID  `json:"id"`
	ProductID      uuid.UUID  `json:"product_id"`
	DeviceID       *uuid.UUID `json:"device_id"`
	Property       string     `json:"property"`
	Comparison     string     `json:"comparison"`
	Threshold      float64    `json:"threshold"`
	ClearThreshold float64    `json:"clear_threshold"`
	Severity       string     `json:"severity"`
	Enabled        bool       `json:"enabled"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func ruleView(r *ent.AlarmRule) ruleBody {
	return ruleBody{ID: r.ID, ProductID: r.ProductID, DeviceID: r.DeviceID, Property: r.Property,
		Comparison: telemetry.Sign(r.Comparison), Threshold: r.Threshold, ClearThreshold: r.ClearThreshold,
		Severity: string(r.Severity), Enabled: r.Enabled, CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
}

type newRule struct {
	ProductID      *string  `json:"product_id"`
	DeviceID       *string  `json:"device_id"`
	Property       *string  `json:"property"`
	Comparison     *string  `json:"comparison"`
	Threshold      *float64 `json:"threshold"`
	ClearThreshold *float64 `json:"clear_threshold"`
	Severity       *string  `json:"severity"`
	Enabled        *bool    `json:"enabled"`

	product uuid.UUID
	device  *uuid.UUID
}

func (b *newRule) Validate(f *rest.Fields) {
	if f.Required("product_id", b.ProductID) {
		if id := bodyID(f, "product_id", b.ProductID); id != nil {
			b.product = *id
		} else if *b.ProductID == "" {
			f.Add("product_id", iam.Required)
		}
	}
	b.device = bodyID(f, "device_id", b.DeviceID)
	f.Required("property", b.Property)
	f.Required("comparison", b.Comparison)
	if b.Threshold == nil {
		f.Add("threshold", iam.Required)
	}
}

type ruleUpdate struct {
	Comparison     *string  `json:"comparison"`
	Threshold      *float64 `json:"threshold"`
	ClearThreshold *float64 `json:"clear_threshold"`
	Severity       *string  `json:"severity"`
	Enabled        *bool    `json:"enabled"`
}

func (b *ruleUpdate) Validate(*rest.Fields) {}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodGet, "/alarms", iam.AlarmRead, func(c *Call) (rest.Response, error) {
			var filter telemetry.AlarmFilter
			err := parameters(func(f *rest.Fields) {
				filter.Active, filter.Acknowledged = queryBool(c, f, "active"), queryBool(c, f, "acknowledged")
				filter.Severity = queryOne(c, f, "severity", severities...)
				filter.Device, filter.Product = queryID(c, f, "device_id"), queryID(c, f, "product_id")
				filter.Categories = categoryList(queryText(c, f, "category"))
			})
			if err != nil {
				return rest.Response{}, err
			}
			page, err := c.Page("alarms", c.Query("active"), c.Query("acknowledged"), c.Query("severity"),
				c.Query("device_id"), c.Query("product_id"), c.Query("category"))
			if err != nil {
				return rest.Response{}, err
			}
			total, err := telemetry.CountAlarms(c.Context(), d.Infra.Store, filter)
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := telemetry.FindAlarms(c.Context(), d.Infra.Store, filter, page.After, page.Fetch())
			if err != nil {
				return rest.Response{}, err
			}
			views, err := alarmViews(c.Context(), d, rows)
			if err != nil {
				return rest.Response{}, err
			}
			list, err := rest.Paginate(page, views, func(b alarmBody) uuid.UUID { return b.ID },
				func(b alarmBody) alarmBody { return b })
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(alarmList{List: list, Total: total})
		})

		rt.Tenant(http.MethodPost, "/alarms/{alarm_id}/acknowledge", iam.AlarmManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("alarm_id", alarmNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var row *ent.Alarm
			err = change(c, d, "alarm.acknowledge", "alarm", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
				if row, err = telemetry.Acknowledge(ctx, d.Infra.Store, id, c.Account.Username); err != nil {
					return uuid.Nil, nil, rest.Visible(err, alarmNotFound)
				}
				return id, nil, nil
			})
			if err != nil {
				return rest.Response{}, err
			}
			views, err := alarmViews(c.Context(), d, []*ent.Alarm{row})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(views[0])
		})

		rt.Tenant(http.MethodGet, "/alarm-rules", iam.AlarmRead, func(c *Call) (rest.Response, error) {
			var product, dev uuid.UUID
			var categories []string
			err := parameters(func(f *rest.Fields) {
				product, dev = queryID(c, f, "product_id"), queryID(c, f, "device_id")
				categories = categoryList(queryText(c, f, "category"))
			})
			if err != nil {
				return rest.Response{}, err
			}
			page, err := c.Page("alarm-rules", c.Query("product_id"), c.Query("device_id"), c.Query("category"))
			if err != nil {
				return rest.Response{}, err
			}
			q := d.Infra.Store.Client(c.Context()).AlarmRule.Query().Where(alarmrule.IDGT(page.After)).
				Order(ent.Asc(alarmrule.FieldID)).Limit(page.Fetch())
			if product != uuid.Nil {
				q.Where(alarmrule.ProductID(product))
			}
			if dev != uuid.Nil {
				q.Where(alarmrule.DeviceID(dev))
			}
			if categories != nil {
				q.Where(alarmrule.HasProductWith(entproduct.CategoryIn(categories...)))
			}
			rows, err := q.All(c.Context())
			if err != nil {
				return rest.Response{}, err
			}
			list, err := rest.Paginate(page, rows, func(r *ent.AlarmRule) uuid.UUID { return r.ID }, ruleView)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})

		rt.Tenant(http.MethodPost, "/alarm-rules", iam.AlarmManage, func(c *Call) (rest.Response, error) {
			var in newRule
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.Account.ID.String(), func() (rest.Response, error) {
				var row *ent.AlarmRule
				err := change(c, d, "alarm_rule.create", "alarm_rule", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
					client := d.Infra.Store.Client(ctx)
					ok, err := client.Product.Query().Where(entproduct.ID(in.product)).Exist(ctx)
					if err == nil && !ok {
						err = rest.Field("product_id", iam.NotAllowed)
					}
					if err != nil {
						return uuid.Nil, nil, err
					}
					if in.device != nil {
						if ok, err = client.Device.Query().Where(entdevice.ID(*in.device)).Exist(ctx); err == nil && !ok {
							err = rest.Field("device_id", iam.NotAllowed)
						}
						if err != nil {
							return uuid.Nil, nil, err
						}
					}
					row, err = telemetry.CreateRule(ctx, d.Infra.Store, telemetry.Rule{ProductID: in.product, DeviceID: in.device,
						Property: *in.Property, Comparison: *in.Comparison, Threshold: *in.Threshold,
						ClearThreshold: in.ClearThreshold, Severity: value(in.Severity), Disabled: in.Enabled != nil && !*in.Enabled})
					if err != nil {
						return uuid.Nil, nil, err
					}
					return row.ID, map[string]any{"rule": ruleView(row)}, nil
				})
				if err != nil {
					return rest.Response{}, err
				}
				return rest.Created(ruleView(row))
			})
		})

		rt.Tenant(http.MethodPatch, "/alarm-rules/{rule_id}", iam.AlarmManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("rule_id", ruleNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in ruleUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.EmptyObject() {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			var row *ent.AlarmRule
			err = change(c, d, "alarm_rule.update", "alarm_rule", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
				row, err = telemetry.UpdateRule(ctx, d.Infra.Store, id, telemetry.RuleChange{Comparison: in.Comparison,
					Threshold: in.Threshold, ClearThreshold: in.ClearThreshold, Severity: in.Severity, Enabled: in.Enabled})
				if err != nil {
					return uuid.Nil, nil, rest.Visible(err, ruleNotFound)
				}
				return id, map[string]any{"rule": ruleView(row)}, nil
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(ruleView(row))
		})

		rt.Tenant(http.MethodDelete, "/alarm-rules/{rule_id}", iam.AlarmManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("rule_id", ruleNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			// Not in change: the deletion repeats its transaction when an alarm
			// is raised in the middle of it.
			err = telemetry.DeleteRule(c.Context(), d.Infra.Store, id, func(ctx context.Context) error {
				return d.IAM.Audit(ctx, event(c, "alarm_rule.delete", "alarm_rule", id, nil))
			})
			err = refuse(rest.Visible(err, ruleNotFound))
			if err != nil {
				return rest.Response{}, err
			}
			return rest.NoContent()
		})
	})
}
