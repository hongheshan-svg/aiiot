package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// FamilyMember is a person of an app user's household: a profile under the
// account, not an account of its own.
type FamilyMember struct{ ent.Schema }

func (FamilyMember) Mixin() []ent.Mixin { return scoped() }

func (FamilyMember) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("owner_user_id", uuid.UUID{}).Immutable(),
		field.String("name").NotEmpty().Comment("What the toy calls the person."),
		field.Enum("role").Values("adult", "child"),
		field.String("avatar_url").Default(""),
	}
}

func (FamilyMember) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("owner", EndUser.Type).Field("owner_user_id").Unique().Required().Immutable().Annotations(cascade),
	}
}

func (FamilyMember) Indexes() []ent.Index {
	return []ent.Index{index.Fields(tenantColumn, "owner_user_id", "id")}
}
