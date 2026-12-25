package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
	"time"
)

// The tables below belong to the telemetry capability.

// TelemetryState says when and how good the values are that the telemetry
// capability has put into DeviceShadow.reported, which holds the values
// themselves. Writers take turns with a compare-and-set on version.
type TelemetryState struct{ ent.Schema }

func (TelemetryState) Mixin() []ent.Mixin { return scoped() }

func (TelemetryState) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.JSON("properties", map[string]PropertyState{}),
		field.Int64("version").Default(0).NonNegative(),
	}
}

// PropertyState is the time and quality of a latest value.
type PropertyState struct {
	AtMs    int64  `json:"at_ms"`
	Quality string `json:"quality,omitempty"`
	// ReceivedMs is when the server received it. Whose the value is depends on
	// this, never on AtMs, which is the device's time.
	ReceivedMs int64 `json:"received_ms"`
}

func (TelemetryState) Edges() []ent.Edge {
	return []ent.Edge{edge.To("device", Device.Type).Field("device_id").Unique().Required().Immutable().Annotations(cascade)}
}

func (TelemetryState) Indexes() []ent.Index {
	return []ent.Index{index.Fields("device_id").Unique()}
}

// AlarmRule raises an alarm when a numeric property of the devices of a product,
// or of one of them, passes a threshold, and clears it when the value comes back
// past clear_threshold.
type AlarmRule struct{ ent.Schema }

func (AlarmRule) Mixin() []ent.Mixin { return scoped() }

func (AlarmRule) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("product_id", uuid.UUID{}).Immutable(),
		field.UUID("device_id", uuid.UUID{}).Optional().Nillable().Immutable().
			Comment("Narrows the rule to one device of the product."),
		field.String("property").NotEmpty().Immutable(),
		field.Enum("comparison").Values("gt", "gte", "lt", "lte"),
		field.Float("threshold"),
		field.Float("clear_threshold"),
		field.Enum("severity").Values("info", "warning", "critical").Default("warning"),
		field.Bool("enabled").Default(true),
	}
}

func (AlarmRule) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("product", Product.Type).Field("product_id").Unique().Required().Immutable().Annotations(cascade),
		edge.To("device", Device.Type).Field("device_id").Unique().Immutable().Annotations(cascade),
	}
}

func (AlarmRule) Indexes() []ent.Index {
	return []ent.Index{index.Fields("product_id"), index.Fields("device_id")}
}

// Alarm is one occurrence of a rule being broken, from its raising until it
// clears. Whether it is active and whether somebody has acknowledged it are
// independent. A rule, device and property have at most one active alarm.
type Alarm struct{ ent.Schema }

func (Alarm) Mixin() []ent.Mixin { return scoped() }

func (Alarm) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("rule_id", uuid.UUID{}).Optional().Nillable().
			Comment("Empty once the rule has been deleted."),
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.String("property").NotEmpty().Immutable(),
		field.Enum("severity").Values("info", "warning", "critical").Immutable(),
		field.Bool("active").Default(true),
		field.Time("first_at").Immutable().Comment("When it was raised, by the time of the value."),
		field.Time("raised_at").Immutable().Default(time.Now).
			Comment("When the server received the value that raised it: whose it is depends on this."),
		field.Time("last_at").Comment("The latest value that met the condition."),
		field.Int("count").Default(1).Positive().Comment("How many values met the condition."),
		field.Float("value").Immutable().Comment("The value that raised it."),
		field.Time("cleared_at").Optional().Nillable(),
		field.Time("acknowledged_at").Optional().Nillable(),
		field.String("acknowledged_by").Default(""),
	}
}

func (Alarm) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("rule", AlarmRule.Type).Field("rule_id").Unique().Annotations(restrict),
		edge.To("device", Device.Type).Field("device_id").Unique().Required().Immutable().Annotations(cascade),
	}
}

func (Alarm) Indexes() []ent.Index {
	return []ent.Index{
		uniqueWhere("alarm_one_active", "active", "rule_id", "device_id", "property"),
		index.Fields("rule_id"),
		index.Fields("device_id"),
		index.Fields(tenantColumn, "active", "id"),
		// For the device list's alarm filter and the counts of the group tree;
		// partial, so that alarms that are over cost nothing.
		indexWhere("alarm_active_device", "active", tenantColumn, "device_id"),
	}
}
