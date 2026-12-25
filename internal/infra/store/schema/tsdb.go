package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// The tables below belong to the built-in driver of package tsdb. They have
// integer ids and no timestamps of their own, to stay narrow. A time series
// store is separate from the relational one by design, so nothing here refers
// to the table of devices: a device's data is removed through the driver.

// narrowTenant is tenantScoped without its index on (tenant_id, id), for a
// table with very many rows that nothing refers to or pages through by id.
type narrowTenant struct{ tenantScoped }

func (narrowTenant) Indexes() []ent.Index { return nil }

// TelemetrySeries names a series once, so that its samples need only a small
// number to say which they belong to.
type TelemetrySeries struct{ ent.Schema }

func (TelemetrySeries) Mixin() []ent.Mixin { return []ent.Mixin{tenantScoped{}} }

func (TelemetrySeries) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.String("property").NotEmpty().Immutable(),
	}
}

func (TelemetrySeries) Indexes() []ent.Index {
	return []ent.Index{index.Fields(tenantColumn, "device_id", "property").Unique()}
}

// TelemetrySample is one value of a series, with its time as milliseconds since
// the Unix epoch.
type TelemetrySample struct{ ent.Schema }

func (TelemetrySample) Mixin() []ent.Mixin { return []ent.Mixin{narrowTenant{}} }

func (TelemetrySample) Fields() []ent.Field {
	return []ent.Field{
		field.Int("series_id").Immutable(),
		field.Int64("at_ms").Immutable(),
		field.Int64("received_ms").Immutable().Default(0).Comment("When the server received it."),
		field.Float("value").Optional().Nillable().Immutable(),
		field.Text("text").Optional().Nillable().Immutable().
			Comment("The value of a string or enum property."),
		field.String("quality").Default("").Immutable().Comment(`"" is good.`),
	}
}

func (TelemetrySample) Edges() []ent.Edge {
	return []ent.Edge{edge.To("series", TelemetrySeries.Type).Field("series_id").Unique().Required().Immutable().Annotations(restrict)}
}

func (TelemetrySample) Indexes() []ent.Index {
	return []ent.Index{index.Fields("series_id", "at_ms").Unique()}
}
