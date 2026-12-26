package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"
)

// Agent is the persona a device talks as. Before deleting one, clear it from
// VoiceDeviceSetting.agent_id, VoiceProductSetting.default_agent_id and
// ChatSession.agent_id in the same transaction.
type Agent struct{ ent.Schema }

func (Agent) Mixin() []ent.Mixin { return scoped() }

func (Agent) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("owner_user_id", uuid.UUID{}).Optional().Nillable().Immutable().
			Comment("Null for templates offered by the tenant."),
		field.String("name").NotEmpty(),
		field.String("avatar_url").Default(""),
		field.Text("description").Default(""),
		field.Text("persona_prompt").Default(""),
		field.Text("greeting").Default(""),
		field.Bool("wake_reply").Default(true).
			Comment("Whether a wake word is answered, with the greeting or else a short phrase."),
		field.Bool("instant_reply").Default(true).
			Comment("Whether the answer is started before the end of speech is certain."),
		field.String("language").Default("").Validate(optional(locale)).
			Comment("Language of the conversation; empty follows the device, then the tenant."),
		field.UUID("voice_id", uuid.UUID{}).Optional().Nillable(),
		field.UUID("llm_profile_id", uuid.UUID{}).Optional().Nillable().
			Comment("A ProviderCredential of kind llm; null means the tenant's default."),
		field.Bool("memory_enabled").Default(true),
		field.Bool("is_template").Default(false).Immutable(),
	}
}

func (Agent) Edges() []ent.Edge {
	return []ent.Edge{
		// Cascade: setting the owner to null would publish a private agent.
		edge.To("owner", EndUser.Type).Field("owner_user_id").Unique().Immutable().Annotations(cascade),
		edge.To("voice", Voice.Type).Field("voice_id").Unique().Annotations(restrict),
		edge.To("llm_profile", ProviderCredential.Type).Field("llm_profile_id").Unique().Annotations(restrict),
	}
}

func (Agent) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields(tenantColumn, "owner_user_id", "id"),
		index.Fields("voice_id"),
		index.Fields("llm_profile_id"),
	}
}

func (Agent) Annotations() []schema.Annotation {
	return []schema.Annotation{checks(map[string]string{
		"agents_template_or_owned": "is_template = (owner_user_id IS NULL)",
	})}
}

// Voice is a TTS voice: a preset one that a tenant offers, or one cloned for an
// app user, which only that user sees.
type Voice struct{ ent.Schema }

func (Voice) Mixin() []ent.Mixin { return scoped() }

func (Voice) Fields() []ent.Field {
	return []ent.Field{
		field.String("provider").NotEmpty(),
		field.String("provider_voice_id").NotEmpty(),
		field.String("name").NotEmpty(),
		field.Enum("gender").Values("female", "male", "child", "neutral").Default("neutral"),
		field.String("language").Validate(locale),
		field.String("sample_url").Default(""),
		field.Strings("tags").Default([]string{}),
		field.Bool("enabled").Default(true),
		field.Enum("kind").Values("preset", "cloned").Default("preset").Immutable(),
		field.UUID("owner_user_id", uuid.UUID{}).Optional().Nillable().Immutable().
			Comment("Whose cloned voice it is; null exactly for preset voices."),
		field.Enum("status").Values("training", "ready", "failed").Default("ready").
			Comment("Preset voices are always ready."),
		field.String("failure_code").Default("").Comment("Why a failed voice failed."),
		field.String("sample_key").Default("").Comment("Object key of the sample of a cloned voice."),
		field.Time("consented_at").Optional().Nillable(),
		// What follows is of cloned voices only.
		field.UUID("credential_id", uuid.UUID{}).Optional().Nillable().
			Comment("The set-up of the vendor that made the voice. Not a foreign key: the set-up may go first."),
		field.String("recording_key").Default("").Comment("Object key of the recording, while it is still needed."),
		field.String("request_key").Default("").Comment("Hash of the Idempotency-Key of the request that made it."),
		field.Time("submitted_at").Optional().Nillable().Comment("When the vendor accepted the recording."),
		field.Int("trainings_before").Optional().Nillable().
			Comment("Set before the recording is handed over: how often the slot could then be trained, -1 if unsaid."),
		field.JSON("filler_keys", map[string][]string{}).Optional().
			Comment("Object keys of the short fillers said in a cloned voice, by language of the catalogue."),
		field.Time("filler_due").Optional().Nillable().Comment("When missing fillers are tried again; null if none are."),
		field.Int("filler_tries").Default(0).NonNegative(),
		field.Time("lease_until").Optional().Nillable().Comment("Until when a worker has the voice to itself."),
	}
}

func (Voice) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("owner", EndUser.Type).Field("owner_user_id").Unique().Immutable().Annotations(cascade),
	}
}

func (Voice) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields(tenantColumn, "provider", "provider_voice_id").Unique(),
		index.Fields(tenantColumn, "owner_user_id", "id"),
		index.Fields("status", "lease_until"),
		index.Fields("filler_due"),
	}
}

func (Voice) Annotations() []schema.Annotation {
	return []schema.Annotation{checks(map[string]string{
		"voices_cloned_owned": "((kind = 'cloned') = (owner_user_id IS NOT NULL))",
	})}
}

// ProviderCredential is the set-up of an outside service: an account with a
// vendor or a server of one's own. A row without a tenant is the platform's
// default, which a tenant uses only if the platform allows it.
type ProviderCredential struct{ ent.Schema }

func (ProviderCredential) Mixin() []ent.Mixin { return platform() }

func (ProviderCredential) Fields() []ent.Field {
	return []ent.Field{
		field.Enum("kind").Values("asr", "llm", "tts", "vision", "speaker", "sms", "email", "push").Immutable(),
		field.String("provider").NotEmpty(),
		field.String("name").NotEmpty(),
		field.JSON("config", map[string]any{}).Default(map[string]any{}),
		field.Bytes("secret").Optional().Sensitive().Comment("Sealed by the caller; null when the vendor needs none."),
		field.Bool("enabled").Default(true),
		field.Bool("is_default").Default(false),
		field.Strings("languages").Default([]string{}).Validate(each(locale)).
			Comment("Languages this credential is the default for; empty means any."),
		field.Time("tested_at").Optional().Nillable().
			Comment("When the last connection test of the stored values ended; null if none."),
		field.String("test_reason").Default("").Comment("Why that test failed; empty if it passed."),
		field.Time("ok_since").Optional().Nillable().Comment("Since when tests have passed without a failure."),
	}
}

func (ProviderCredential) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields(tenantColumn, "kind", "name").Unique(),
		uniqueWhere("providercredential_one_default", "is_default", tenantColumn, "kind"),
		// The platform's rows have no tenant, which the indexes above ignore.
		uniqueWhere("providercredential_platform_name", "tenant_id IS NULL", "kind", "name"),
		uniqueWhere("providercredential_platform_default", "is_default AND tenant_id IS NULL", "kind"),
	}
}

// ChatSession is one conversation with a device.
type ChatSession struct{ ent.Schema }

func (ChatSession) Mixin() []ent.Mixin { return scoped() }

func (ChatSession) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.UUID("agent_id", uuid.UUID{}).Optional().Nillable(),
		field.UUID("user_id", uuid.UUID{}).Optional().Nillable().
			Comment("Owner of the device at the time; null when it had none."),
		field.Time("started_at").Default(now).Immutable(),
		field.Time("ended_at").Optional().Nillable(),
		field.Int("turn_count").Default(0).NonNegative(),
		field.Text("summary").Default("").Comment("Of what nobody in particular was surely heard to say."),
	}
}

func (ChatSession) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("device", Device.Type).Field("device_id").Unique().Required().Immutable().Annotations(cascade),
		edge.To("agent", Agent.Type).Field("agent_id").Unique().Annotations(restrict),
		edge.To("user", EndUser.Type).Field("user_id").Unique().Annotations(restrict),
		edge.To("messages", ChatMessage.Type).Immutable().Annotations(cascade),
	}
}

func (ChatSession) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields(tenantColumn, "device_id", "id"),
		index.Fields("agent_id"),
		index.Fields("user_id"),
	}
}

// ChatMemory is what a conversation's agent remembers about one member of the
// family, of what that member was surely heard to say in it or before. It is
// the member's only: nobody else is answered with it. What is about nobody in
// particular is ChatSession.summary.
type ChatMemory struct{ ent.Schema }

func (ChatMemory) Mixin() []ent.Mixin { return scoped() }

func (ChatMemory) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("session_id", uuid.UUID{}).Immutable(),
		field.UUID("member_id", uuid.UUID{}).Immutable(),
		field.Text("summary").Default(""),
	}
}

func (ChatMemory) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("session", ChatSession.Type).Field("session_id").Unique().Required().Immutable().Annotations(cascade),
		edge.To("member", FamilyMember.Type).Field("member_id").Unique().Required().Immutable().Annotations(cascade),
	}
}

func (ChatMemory) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("session_id", "member_id").Unique(),
		index.Fields("member_id"),
	}
}

// ChatMessage is one utterance. Ids order messages by time.
type ChatMessage struct{ ent.Schema }

func (ChatMessage) Mixin() []ent.Mixin { return scoped() }

func (ChatMessage) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("session_id", uuid.UUID{}).Immutable(),
		field.Enum("role").Values("user", "assistant", "tool").Immutable(),
		field.Text("text").Default(""),
		field.String("audio_key").Optional().Nillable(),
		// Who said it, if the voice was recognised. The member may be deleted
		// later: the id is then cleared, and the name stays.
		field.UUID("speaker_member_id", uuid.UUID{}).Optional().Nillable(),
		field.String("speaker_name").Default(""),
		field.Bool("speaker_sure").Default(false).
			Comment("The voice was recognised surely: what was said is then remembered as that member's only."),
		field.String("emotion").Default(""),
		field.String("tool_name").Default(""),
		field.JSON("latency_ms", map[string]int64{}).Optional().Comment("Milliseconds by pipeline stage."),
	}
}

func (ChatMessage) Edges() []ent.Edge {
	return []ent.Edge{edge.From("session", ChatSession.Type).Ref("messages").Field("session_id").Unique().Required().Immutable()}
}

func (ChatMessage) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields(tenantColumn, "session_id", "id"),
		indexWhere("chat_messages_speaker", "speaker_member_id IS NOT NULL", tenantColumn, "speaker_member_id"),
	}
}
