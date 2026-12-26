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
		field.Int("voice_revision").Default(0).NonNegative().
			Comment("Counts the deletions of the voiceprint, so that an enrolment begun before one does not undo it."),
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

// Voiceprint is how a family member's voice is recognised: at most one each.
// The vectors are biometric data, sealed with the server's master key, and
// never leave the server. Recordings are not stored.
type Voiceprint struct{ ent.Schema }

func (Voiceprint) Mixin() []ent.Mixin { return scoped() }

func (Voiceprint) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("member_id", uuid.UUID{}).Immutable(),
		field.String("model").NotEmpty().Comment("That computed the vectors: others cannot be compared."),
		field.Bytes("enrolled").NotEmpty().Sensitive().Comment("From the recordings the member made."),
		field.Bytes("vector").NotEmpty().Sensitive().Comment("What is compared: the enrolled one, calibrated to the toy."),
		field.Bytes("observed").Optional().Sensitive().Comment("Mean of the utterances that calibrated it."),
		field.Int("sample_count").Default(0).NonNegative().Comment("How many utterances calibrated it."),
		field.Time("consented_at").Comment("When the consent was given."),
	}
}

func (Voiceprint) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("member", FamilyMember.Type).Field("member_id").Unique().Required().Immutable().Annotations(cascade),
	}
}

func (Voiceprint) Indexes() []ent.Index {
	return []ent.Index{index.Fields("member_id").Unique()}
}
