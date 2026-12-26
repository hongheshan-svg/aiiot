package schema

import (
	"encoding/json"

	"entgo.io/ent"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// PendingCommand is a service call, or a write of properties, for a device that
// may not be there to take it. It waits until the device connects or expires_at
// passes. Whoever delivers it first moves it from pending to delivered with a
// conditional update, so that it is sent at most once.
type PendingCommand struct{ ent.Schema }

func (PendingCommand) Mixin() []ent.Mixin { return scoped() }

func (PendingCommand) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.Enum("kind").Values("service", "property_set").Default("service").Immutable(),
		field.String("service").Default("").Immutable().
			Comment("Id of a service of the thing model; empty exactly for a property_set."),
		field.JSON("arguments", json.RawMessage{}).Default(json.RawMessage(`{}`)).
			Comment("The arguments of the service, or the values to set by property id."),
		field.Enum("status").Values("pending", "delivered", "succeeded", "failed", "expired", "cancelled").Default("pending"),
		field.JSON("result", json.RawMessage{}).Optional(),
		field.Text("error").Default(""),
		field.String("error_code").Default("").MaxLen(64).
			Comment("Why a failed command failed, as a code: the device's, its adapter's or the platform's."),
		field.Time("expires_at"),
		field.Time("delivered_at").Optional().Nillable(),
		field.Time("finished_at").Optional().Nillable(),
		field.String("created_by").Default("").Immutable().Comment("Who asked, as free text."),
		field.UUID("subject_id", uuid.UUID{}).Optional().Nillable().Immutable().
			Comment("What the command delivers, so that it can be taken back while it waits."),
	}
}

func (PendingCommand) Edges() []ent.Edge {
	return []ent.Edge{edge.To("device", Device.Type).Field("device_id").Unique().Required().Immutable().Annotations(cascade)}
}

func (PendingCommand) Indexes() []ent.Index {
	return []ent.Index{index.Fields("device_id", "status")}
}

func (PendingCommand) Annotations() []schema.Annotation {
	return []schema.Annotation{checks(map[string]string{
		"pending_commands_service": "((kind = 'service') = (service <> ''))",
	})}
}
