package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// VoiceSlot is a place for one voice in the account of a speech vendor: a
// speaker id that was bought there and entered by an administrator, or, for a
// vendor that needs none, the id the platform made up for a voice. It outlives
// its voice until the vendor has let go of it, and holds nothing about the
// person. A slot of the platform's account has no tenant.
type VoiceSlot struct{ ent.Schema }

func (VoiceSlot) Mixin() []ent.Mixin { return platform() }

func (VoiceSlot) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("credential_id", uuid.UUID{}).Immutable().
			Comment("The set-up of the vendor. Not a foreign key: the set-up may go first."),
		field.String("speaker_id").NotEmpty().Immutable(),
		field.Enum("state").Values("free", "held", "releasing").Default("free").
			Comment("releasing: the voice is gone, and the vendor still has to delete its own."),
		field.UUID("voice_id", uuid.UUID{}).Optional().Nillable(),
		field.Bool("listed").Default(true).
			Comment("Bought and entered by an administrator; others go once they are released."),
		field.Bool("retired").Default(false).Comment("No longer listed: it goes once it is released."),
		field.Int("trainings_left").Default(-1).Comment("As the vendor last said; -1 if it does not."),
		field.Time("release_at").Optional().Nillable().Comment("When releasing is tried next."),
		field.Time("free_after").Optional().Nillable().Comment("A released slot is not claimed before."),
		field.Int("attempts").Default(0).NonNegative(),
	}
}

func (VoiceSlot) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("credential_id", "speaker_id").Unique(),
		index.Fields("state", "release_at"),
		index.Fields("voice_id"),
	}
}
