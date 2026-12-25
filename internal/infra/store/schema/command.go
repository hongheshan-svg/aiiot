package schema

import (
	"encoding/json"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// PendingCommand is a service call for a device that was not there to take it.
// It waits until the device connects or expires_at passes.
type PendingCommand struct{ ent.Schema }

func (PendingCommand) Mixin() []ent.Mixin { return scoped() }

func (PendingCommand) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.String("service").NotEmpty().Immutable().Comment("Id of a service of the thing model."),
		field.JSON("arguments", json.RawMessage{}).Default(json.RawMessage(`{}`)),
		field.Enum("status").Values("pending", "delivered", "succeeded", "failed", "expired", "cancelled").Default("pending"),
		field.JSON("result", json.RawMessage{}).Optional(),
		field.Text("error").Default(""),
		field.Time("expires_at"),
		field.Time("delivered_at").Optional().Nillable(),
		field.Time("finished_at").Optional().Nillable(),
		field.String("created_by").Default("").Immutable().Comment("Who asked, as free text."),
	}
}

func (PendingCommand) Edges() []ent.Edge {
	return []ent.Edge{edge.To("device", Device.Type).Field("device_id").Unique().Required().Immutable().Annotations(cascade)}
}

func (PendingCommand) Indexes() []ent.Index {
	return []ent.Index{index.Fields("device_id", "status")}
}
