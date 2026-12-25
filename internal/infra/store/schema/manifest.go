package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
)

// DeviceManifest is what a device says it can do, as of its last connection.
// It belongs to the device and not to its product, because it differs by board
// and firmware. A device that has never said has no row.
type DeviceManifest struct{ ent.Schema }

func (DeviceManifest) Mixin() []ent.Mixin { return scoped() }

func (DeviceManifest) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.JSON("services", []core.ServiceSpec{}).Default([]core.ServiceSpec{}).
			Comment("The services the device offers, in the form of the thing model."),
		field.Time("discovered_at").Default(now).
			Comment("When the device last gave the complete list, also an unchanged one."),
	}
}

func (DeviceManifest) Edges() []ent.Edge {
	return []ent.Edge{edge.To("device", Device.Type).Field("device_id").Unique().Required().Immutable().Annotations(cascade)}
}

func (DeviceManifest) Indexes() []ent.Index {
	return []ent.Index{index.Fields("device_id").Unique()}
}
