package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// DeviceGroup owns devices without an app user: a project, a site and so on, in
// a tree inside the tenant. A group is moved only through package device, which
// keeps the tree free of cycles. A group with devices or child groups cannot be deleted.
type DeviceGroup struct{ ent.Schema }

func (DeviceGroup) Mixin() []ent.Mixin { return scoped() }

func (DeviceGroup) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("parent_id", uuid.UUID{}).Optional().Nillable().
			Comment("Null for a group at the top."),
		field.String("name").NotEmpty(),
		field.String("kind").Default("").Comment("Free text, such as project or site."),
	}
}

func (DeviceGroup) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("children", DeviceGroup.Type).Immutable().Annotations(restrict).
			From("parent").Field("parent_id").Unique(),
	}
}

func (DeviceGroup) Indexes() []ent.Index {
	return []ent.Index{index.Fields("parent_id")}
}

func (DeviceGroup) Annotations() []schema.Annotation {
	return []schema.Annotation{checks(map[string]string{
		"device_groups_not_own_parent": "parent_id IS NULL OR parent_id <> id",
	})}
}
