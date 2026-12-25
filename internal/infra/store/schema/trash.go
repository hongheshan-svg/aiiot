package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// BlobDeletion is an object that is still to be removed from the object store.
// It is written in the transaction that removes the rows naming the object, so
// that no file is forgotten, and goes once the object has.
type BlobDeletion struct{ ent.Schema }

func (BlobDeletion) Mixin() []ent.Mixin { return scoped() }

func (BlobDeletion) Fields() []ent.Field {
	return []ent.Field{field.String("blob_key").NotEmpty().Immutable()}
}

func (BlobDeletion) Indexes() []ent.Index {
	return []ent.Index{index.Fields("updated_at"), index.Fields(tenantColumn, "blob_key")}
}
