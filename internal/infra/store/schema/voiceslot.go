package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// VoiceSlot is a place for one voice in the account of a speech vendor: a
// speaker id that was bought there and entered by an administrator, or, for a
// vendor that needs none, the id the platform made up for a voice. There is one
// row for a speaker id of a vendor, whichever set-up lists it, so that two
// voices can never have it at once. A bought slot is never removed, only marked,
// so that what is known of it is not forgotten when it is entered again. It
// holds nothing about the person. A slot of the platform's account has no
// tenant.
type VoiceSlot struct{ ent.Schema }

func (VoiceSlot) Mixin() []ent.Mixin { return platform() }

func (VoiceSlot) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("credential_id", uuid.UUID{}).
			Comment("The set-up that lists it, or listed it last. Not a foreign key: the set-up may go first."),
		field.String("provider").NotEmpty().Immutable(),
		field.String("speaker_id").NotEmpty().Immutable(),
		field.Enum("state").Values("free", "held", "releasing").Default("free").
			Comment("releasing: the voice is gone, and the vendor still has to delete its own."),
		field.UUID("voice_id", uuid.UUID{}).Optional().Nillable(),
		field.Bool("listed").Default(true).
			Comment("Bought and entered by an administrator; others go once they are released."),
		field.Bool("removed").Default(false).Comment("Taken off the list: it is not claimed."),
		field.Bool("unusable").Default(false).
			Comment("The vendor still has a deleted voice in it: it is never spoken with again."),
		field.Bool("trained").Default(false).Comment("A recording was handed to the vendor for the voice in it."),
		field.Int("trainings_left").Default(-1).Comment("As the vendor last said; -1 if it does not."),
		field.Int("overwrite_before").Optional().Nillable().
			Comment("Set before the deleted voice is overwritten: how often the slot could then be trained."),
		field.Time("release_at").Optional().Nillable().Comment("When releasing is tried next."),
		field.Time("free_after").Optional().Nillable().Comment("A released slot is not claimed before."),
		field.Int("attempts").Default(0).NonNegative(),
	}
}

func (VoiceSlot) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("provider", "speaker_id").Unique(),
		index.Fields("credential_id"),
		index.Fields("state", "release_at"),
		index.Fields("voice_id"),
	}
}
