package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// Wake words belong to the voice capability, like the settings in voice.go.

// WakeWord is a phrase that the toys of a product answer to.
type WakeWord struct{ ent.Schema }

func (WakeWord) Mixin() []ent.Mixin { return scoped() }

func (WakeWord) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("product_id", uuid.UUID{}).Immutable(),
		field.String("text").NotEmpty().Immutable(),
		field.String("language").Validate(locale).Immutable(),
		field.Enum("status").Values("active", "retired").Default("active"),
	}
}

func (WakeWord) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("product", Product.Type).Field("product_id").Unique().Required().Immutable().Annotations(cascade),
	}
}

func (WakeWord) Indexes() []ent.Index {
	return []ent.Index{index.Fields("product_id", "text", "language").Unique()}
}

// WakeModel is one version of a model that detects a wake word, kept in the
// object store.
type WakeModel struct{ ent.Schema }

func (WakeModel) Mixin() []ent.Mixin { return scoped() }

func (WakeModel) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("wake_word_id", uuid.UUID{}).Immutable(),
		field.String("version").NotEmpty().Immutable(),
		field.String("engine").NotEmpty().Immutable(),
		field.String("chip").NotEmpty().Immutable().Comment("The chip it is built for, such as esp32s3."),
		field.String("notes").Default(""),
		field.Enum("state").Values("draft", "released", "withdrawn").Default("draft"),
		field.String("blob_key").Default("").Comment("Empty until the file has been uploaded."),
		field.Int64("size").Default(0).NonNegative(),
		field.String("sha256").Default(""),
	}
}

func (WakeModel) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("wake_word", WakeWord.Type).Field("wake_word_id").Unique().Required().Immutable().Annotations(cascade),
	}
}

func (WakeModel) Indexes() []ent.Index {
	return []ent.Index{index.Fields("wake_word_id", "version", "chip").Unique()}
}

// WakeStat counts what became of wake-ups. It holds no audio and no text.
type WakeStat struct{ ent.Schema }

func (WakeStat) Mixin() []ent.Mixin { return scoped() }

func (WakeStat) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("product_id", uuid.UUID{}).Immutable(),
		field.String("day").Validate(isDay).Immutable().Comment("Calendar day of the tenant."),
		// What the product and the device were set to; the firmware does not
		// report what it runs.
		field.String("model_version").Default("").Immutable(),
		field.String("firmware_version").Default("").Immutable(),
		field.String("sensitivity").Default("").Immutable(),
		field.Int64("wakes").Default(0).NonNegative(),
		field.Int64("followed_speech").Default(0).NonNegative(),
		field.Int64("followed_silence").Default(0).NonNegative(),
		field.Int64("check_accepted").Default(0).NonNegative(),
		field.Int64("check_rejected").Default(0).NonNegative(),
		field.Int64("check_failed").Default(0).NonNegative(),
	}
}

func (WakeStat) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("product", Product.Type).Field("product_id").Unique().Required().Immutable().Annotations(cascade),
	}
}

func (WakeStat) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("product_id", "day", "model_version", "firmware_version", "sensitivity").Unique(),
	}
}

// WakeConsent is an owner agreeing that the wake words of one device are
// recorded for training. A revoked one is kept as the record of it.
type WakeConsent struct{ ent.Schema }

func (WakeConsent) Mixin() []ent.Mixin { return scoped() }

func (WakeConsent) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.UUID("user_id", uuid.UUID{}).Immutable(),
		field.String("version").NotEmpty().Immutable().Comment("Of the text that was agreed to."),
		field.Time("granted_at").Immutable(),
		field.Time("revoked_at").Optional().Nillable(),
	}
}

func (WakeConsent) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("device", Device.Type).Field("device_id").Unique().Required().Immutable().Annotations(cascade),
		edge.To("user", EndUser.Type).Field("user_id").Unique().Required().Immutable().Annotations(restrict),
	}
}

func (WakeConsent) Indexes() []ent.Index {
	return []ent.Index{
		uniqueWhere("wake_consent_active", "revoked_at IS NULL", "device_id"),
		index.Fields("device_id"),
		index.Fields("user_id"),
	}
}

// WakeCheckConsent is an owner agreeing that the audio of the wake words of one
// device goes to one speech provider for the second check. The platform does
// not keep it, and agreeing to recordings (WakeConsent) is another matter.
type WakeCheckConsent struct{ ent.Schema }

func (WakeCheckConsent) Mixin() []ent.Mixin { return scoped() }

func (WakeCheckConsent) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.UUID("user_id", uuid.UUID{}).Immutable(),
		field.String("provider").NotEmpty().Immutable().Comment("That the owner was told the audio goes to."),
		field.String("version").NotEmpty().Immutable().Comment("Of the text that was agreed to."),
		field.Time("granted_at").Immutable(),
		field.Time("revoked_at").Optional().Nillable(),
	}
}

func (WakeCheckConsent) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("device", Device.Type).Field("device_id").Unique().Required().Immutable().Annotations(cascade),
		edge.To("user", EndUser.Type).Field("user_id").Unique().Required().Immutable().Annotations(restrict),
	}
}

func (WakeCheckConsent) Indexes() []ent.Index {
	return []ent.Index{
		uniqueWhere("wake_check_consent_active", "revoked_at IS NULL", "device_id"),
		index.Fields("device_id"),
		index.Fields("user_id"),
	}
}

// WakeSample is one recording of a wake word. It names no account: the
// consent, which it was made under, does.
type WakeSample struct{ ent.Schema }

func (WakeSample) Mixin() []ent.Mixin { return scoped() }

func (WakeSample) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.UUID("consent_id", uuid.UUID{}).Immutable().Comment("The one it was made under."),
		field.UUID("covered_by_id", uuid.UUID{}).Optional().Nillable().
			Comment("A later consent that the owner asked to cover it too."),
		field.String("blob_key").NotEmpty().Immutable().Comment("The sealed WAV file."),
		field.Int64("size").NonNegative().Immutable(),
		field.Int64("duration_ms").NonNegative().Immutable(),
		field.String("language").Default("").Immutable(),
		field.String("model_version").Default("").Immutable(),
		field.String("sensitivity").Default("").Immutable(),
		field.Time("expires_at").Immutable(),
	}
}

func (WakeSample) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("device", Device.Type).Field("device_id").Unique().Required().Immutable().Annotations(cascade),
		edge.To("consent", WakeConsent.Type).Field("consent_id").Unique().Required().Immutable().Annotations(cascade),
		edge.To("covered_by", WakeConsent.Type).Field("covered_by_id").Unique().Annotations(cascade),
	}
}

func (WakeSample) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("device_id"),
		index.Fields("consent_id"),
		index.Fields("covered_by_id"),
		index.Fields("expires_at"),
	}
}
