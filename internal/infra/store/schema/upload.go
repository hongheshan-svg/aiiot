package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// ImageUpload is an image an app user has stored in the object store. The row
// exists so that images nobody refers to, and those of a deleted account, can
// be found and removed.
type ImageUpload struct{ ent.Schema }

func (ImageUpload) Mixin() []ent.Mixin { return scoped() }

func (ImageUpload) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("user_id", uuid.UUID{}).Immutable(),
		field.String("blob_key").NotEmpty().Immutable(),
	}
}

func (ImageUpload) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("user", EndUser.Type).Field("user_id").Unique().Required().Immutable().Annotations(cascade),
	}
}

func (ImageUpload) Indexes() []ent.Index {
	return []ent.Index{index.Fields("user_id")}
}
