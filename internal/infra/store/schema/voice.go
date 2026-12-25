package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// The settings below belong to the voice capability. They are tables of their
// own, so that products and devices of other kinds carry none of them.

// VoiceProductSetting is what the voice capability knows about a product: at
// most one row each.
type VoiceProductSetting struct{ ent.Schema }

func (VoiceProductSetting) Mixin() []ent.Mixin { return scoped() }

func (VoiceProductSetting) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("product_id", uuid.UUID{}).Immutable(),
		field.UUID("default_agent_id", uuid.UUID{}).Optional().Nillable().
			Comment("Character of the devices that have none of their own."),
	}
}

func (VoiceProductSetting) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("product", Product.Type).Field("product_id").Unique().Required().Immutable().Annotations(cascade),
		edge.To("default_agent", Agent.Type).Field("default_agent_id").Unique().Annotations(restrict),
	}
}

func (VoiceProductSetting) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("product_id").Unique(),
		index.Fields("default_agent_id"),
	}
}

// VoiceDeviceSetting is what the voice capability knows about a device: at most
// one row each.
type VoiceDeviceSetting struct{ ent.Schema }

func (VoiceDeviceSetting) Mixin() []ent.Mixin { return scoped() }

func (VoiceDeviceSetting) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.UUID("agent_id", uuid.UUID{}).Optional().Nillable().
			Comment("Null means the product's default agent."),
	}
}

func (VoiceDeviceSetting) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("device", Device.Type).Field("device_id").Unique().Required().Immutable().Annotations(cascade),
		edge.To("agent", Agent.Type).Field("agent_id").Unique().Annotations(restrict),
	}
}

func (VoiceDeviceSetting) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("device_id").Unique(),
		index.Fields("agent_id"),
	}
}
