package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// The tables below belong to the pushing of alarms to phones, see docs/push.md.

func userEdge() ent.Edge {
	return edge.To("user", EndUser.Type).Field("user_id").Unique().Required().Immutable().Annotations(cascade)
}

func alarmEdge() ent.Edge {
	return edge.To("alarm", Alarm.Type).Field("alarm_id").Unique().Required().Immutable().Annotations(cascade)
}

// PushPhone is one installation of the app that takes notifications.
type PushPhone struct{ ent.Schema }

func (PushPhone) Mixin() []ent.Mixin { return scoped() }

func (PushPhone) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("user_id", uuid.UUID{}).Immutable(),
		field.String("installation_id").NotEmpty().Immutable(),
		field.Enum("platform").Values("ios", "android"),
		field.Enum("channel").Values("apns", "fcm", "jpush"),
		field.String("token").Sensitive().NotEmpty().Comment("A secret: never logged, never returned."),
		field.String("token_hash").NotEmpty(),
		field.String("locale").Validate(locale),
		field.String("timezone").Validate(timeZone),
		field.UUID("session_id", uuid.UUID{}).Comment("The sign-in that registered it: the phone lives as long."),
		field.Time("last_seen_at"),
	}
}

func (PushPhone) Edges() []ent.Edge { return []ent.Edge{userEdge()} }

func (PushPhone) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields(tenantColumn, "installation_id").Unique(),
		index.Fields(tenantColumn, "channel", "token_hash").Unique(),
		index.Fields("user_id"),
		index.Fields("session_id"),
	}
}

// PushPreference is what a user wants; without a row the defaults hold.
type PushPreference struct{ ent.Schema }

func (PushPreference) Mixin() []ent.Mixin { return scoped() }

func (PushPreference) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("user_id", uuid.UUID{}).Immutable(),
		field.Bool("enabled").Default(true),
		field.Enum("min_severity").Values("info", "warning", "critical").Default("info"),
		field.Bool("quiet_enabled").Default(true),
		field.String("quiet_start").Default("22:00"),
		field.String("quiet_end").Default("08:00"),
		field.String("timezone").Default("").Validate(optional(timeZone)).
			Comment("Empty: that of the phone seen last."),
	}
}

func (PushPreference) Edges() []ent.Edge { return []ent.Edge{userEdge()} }

func (PushPreference) Indexes() []ent.Index { return []ent.Index{index.Fields("user_id").Unique()} }

// PushMute silences one device for one user, as long as the access during which
// it was set lasts.
type PushMute struct{ ent.Schema }

func (PushMute) Mixin() []ent.Mixin { return scoped() }

func (PushMute) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("user_id", uuid.UUID{}).Immutable(),
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.Time("muted_at"),
	}
}

func (PushMute) Edges() []ent.Edge {
	return []ent.Edge{userEdge(),
		edge.To("device", Device.Type).Field("device_id").Unique().Required().Immutable().Annotations(cascade)}
}

func (PushMute) Indexes() []ent.Index {
	return []ent.Index{index.Fields("user_id", "device_id").Unique(), index.Fields("device_id")}
}

// PushEvent is the outbox: written in the transaction that raises an alarm, or
// that resolves a critical one, and worked off by a worker, which finds who is
// to be told.
type PushEvent struct{ ent.Schema }

func (PushEvent) Mixin() []ent.Mixin { return scoped() }

func (PushEvent) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("alarm_id", uuid.UUID{}).Immutable(),
		field.Enum("stage").Values("first", "repeat").Immutable(),
		field.Bool("pending").Default(true),
		field.Time("due_at"),
		field.Int("attempts").Default(0).NonNegative(),
		field.UUID("claim", uuid.UUID{}).Optional().Nillable(),
		field.Time("claimed_until").Optional().Nillable(),
	}
}

func (PushEvent) Edges() []ent.Edge { return []ent.Edge{alarmEdge()} }

func (PushEvent) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("alarm_id", "stage").Unique(),
		indexWhere("push_event_due", "pending", "due_at"),
	}
}

// PushQueue holds, for a user with something to send, when to look, and the
// lease of the worker that does: one user is served by one worker at a time.
type PushQueue struct{ ent.Schema }

func (PushQueue) Mixin() []ent.Mixin { return scoped() }

func (PushQueue) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("user_id", uuid.UUID{}).Immutable(),
		field.Time("due_at").Optional().Nillable(),
		field.UUID("claim", uuid.UUID{}).Optional().Nillable(),
		field.Time("claimed_until").Optional().Nillable(),
	}
}

func (PushQueue) Edges() []ent.Edge { return []ent.Edge{userEdge()} }

func (PushQueue) Indexes() []ent.Index {
	return []ent.Index{index.Fields("user_id").Unique(), index.Fields("due_at")}
}

// PushDelivery is what one person is to be told of one alarm at one stage.
type PushDelivery struct{ ent.Schema }

func (PushDelivery) Mixin() []ent.Mixin { return scoped() }

func (PushDelivery) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("alarm_id", uuid.UUID{}).Immutable(),
		field.UUID("user_id", uuid.UUID{}).Immutable(),
		field.Enum("stage").Values("first", "repeat").Immutable(),
		field.String("repeat_key").NotEmpty().Immutable().Comment("Rule, device and property."),
		field.Enum("status").Values("pending", "sent", "failed", "skipped").Default("pending"),
		field.Enum("held").Values("none", "quiet", "cap").Default("none").
			Comment("Why it waits: held ones are summed up into one push."),
		field.Time("due_at").Default(time.Now),
		field.Int("attempts").Default(0).NonNegative(),
		field.UUID("batch", uuid.UUID{}).Optional().Nillable().Comment("The push it went, or is going, with."),
		field.Time("sent_at").Optional().Nillable().Comment("When the first phone took it."),
		field.Strings("done_phones").Default([]string{}).Comment("Phones that took it, not to be sent again."),
		field.String("reason").Default("").Comment("Why it was skipped or failed."),
	}
}

func (PushDelivery) Edges() []ent.Edge { return []ent.Edge{alarmEdge(), userEdge()} }

func (PushDelivery) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("alarm_id", "user_id", "stage").Unique(),
		index.Fields("user_id", "status"),
		index.Fields("user_id", "sent_at"),
		index.Fields("status", "updated_at"),
	}
}
