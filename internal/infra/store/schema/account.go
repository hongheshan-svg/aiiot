package schema

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// lower rejects values that differ only by case from what a lookup would use:
// both databases compare text case-sensitively.
func lower(s string) error {
	if s == "" || s != strings.ToLower(strings.TrimSpace(s)) {
		return errors.New("must be non-empty, lower-case and trimmed")
	}
	return nil
}

// Tenant is an OEM customer. A bound context sees its own tenant only and
// cannot change it: tenants are managed under a bypass.
type Tenant struct{ ent.Schema }

func (Tenant) Mixin() []ent.Mixin { return []ent.Mixin{base{}} }

func (Tenant) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").NotEmpty(),
		field.String("slug").Unique().Validate(lower),
		field.Enum("status").Values("active", "suspended").Default("active"),
		field.String("timezone").Default("Asia/Shanghai").Validate(timeZone).
			Comment("IANA name; usage is counted per calendar day in it."),
		field.String("default_locale").Default(defaultLocale).Validate(locale),
		field.Bool("platform_services").Default(false).
			Comment("The tenant may use the platform's services where it has none of its own."),
	}
}

func (Tenant) Interceptors() []ent.Interceptor { return []ent.Interceptor{filterBy("id")} }

func (Tenant) Hooks() []ent.Hook {
	return []ent.Hook{func(next ent.Mutator) ent.Mutator {
		return ent.MutateFunc(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
			scope, err := tenancy.FromContext(ctx)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", m.Op(), m.Type(), err)
			}
			if _, bypass := scope.Bypass(); !bypass {
				return nil, fmt.Errorf("%s %s: %w", m.Op(), m.Type(), tenancy.ErrCrossTenant)
			}
			return next.Mutate(ctx, m)
		})
	}}
}

// Brand is one OEM app configuration.
type Brand struct{ ent.Schema }

func (Brand) Mixin() []ent.Mixin { return scoped() }

func (Brand) Fields() []ent.Field {
	return []ent.Field{
		field.String("app_key").Unique().NotEmpty().Comment("Globally unique: it identifies the tenant before login."),
		field.String("name").NotEmpty(),
		field.String("logo_url").Default(""),
		field.String("primary_color").Default(""),
		field.String("secondary_color").Default(""),
		field.Enum("dark_mode").Values("system", "light", "dark").Default("system"),
		field.Text("activation_message").Default(""),
		field.String("support_url").Default(""),
		field.String("privacy_url").Default(""),
		field.String("terms_url").Default(""),
		field.String("custom_domain").Optional().Nillable().Unique().Validate(lower).
			Comment("Globally unique: requests are resolved to a tenant by host."),
		field.Strings("features").Default([]string{"custom_agents"}).
			Comment("Optional features that are on. custom_agents is on until the brand removes it."),
		field.String("default_locale").Default(defaultLocale).Validate(locale).
			Comment("Language of the single-valued texts above."),
		field.Strings("supported_locales").Default([]string{defaultLocale}).Validate(nonEmpty(locale)),
		field.JSON("localized", map[string]core.BrandText{}).Default(map[string]core.BrandText{}).
			Comment("Texts in other languages than default_locale, by locale."),
		field.Strings("phone_country_codes").Default([]string{"+86"}).Validate(each(callingCode)),
		field.Strings("login_methods").Default([]string{"sms", "email"}).Validate(nonEmpty(loginMethod)),
		field.JSON("regions", []core.Region{}).Default([]core.Region{}).
			Comment("Deployments the app can choose from."),
		field.String("terms_version").Default("").
			Comment("Version of the terms of service and privacy policy together; the app asks for consent again when it changes."),
		field.Int("voice_clone_limit").Default(3).NonNegative().
			Comment("Cloned voices one account may have in training or ready, while voice_clone is on."),
	}
}

// Hooks checks the locale keys of localized, which a JSON field cannot do with
// a validator.
func (Brand) Hooks() []ent.Hook {
	return []ent.Hook{func(next ent.Mutator) ent.Mutator {
		return ent.MutateFunc(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
			if v, ok := m.Field("localized"); ok {
				texts, ok := v.(map[string]core.BrandText)
				if !ok {
					return nil, fmt.Errorf("%s %s: localized is a %T", m.Op(), m.Type(), v)
				}
				for tag := range texts {
					if err := locale(tag); err != nil {
						return nil, fmt.Errorf("%s %s: localized: %w", m.Op(), m.Type(), err)
					}
				}
			}
			return next.Mutate(ctx, m)
		})
	}}
}

// grantable is the closed set of permissions that can be granted to one console
// account.
func grantable(s string) error {
	if s != "conversation.read" && s != "wake_recording.export" {
		return fmt.Errorf("%q cannot be granted", s)
	}
	return nil
}

// AdminUser is a console account. Platform administrators have no tenant.
type AdminUser struct{ ent.Schema }

func (AdminUser) Mixin() []ent.Mixin { return platform() }

func (AdminUser) Fields() []ent.Field {
	return []ent.Field{
		field.String("username").Unique().Validate(lower).
			Comment("Globally unique: the login form does not ask for a tenant."),
		field.String("email").Optional().Nillable().Unique().Validate(lower),
		field.String("password_hash").Sensitive().NotEmpty(),
		field.Enum("role").Values("platform_admin", "tenant_admin", "operator", "viewer"),
		field.Enum("status").Values("active", "disabled").Default("active"),
		field.String("locale").Default("").Validate(optional(locale)).
			Comment("Display language of the console."),
		field.Time("last_login_at").Optional().Nillable(),
		field.Strings("grants").Default([]string{}).Validate(each(grantable)).
			Comment("Permissions this account holds on its own, which no role includes."),
	}
}

func (AdminUser) Annotations() []schema.Annotation {
	return []schema.Annotation{checks(map[string]string{
		"admin_users_platform_role": "((role = 'platform_admin') = (tenant_id IS NULL))",
	})}
}

// EndUser is an app user.
type EndUser struct{ ent.Schema }

func (EndUser) Mixin() []ent.Mixin { return scoped() }

func (EndUser) Fields() []ent.Field {
	return []ent.Field{
		field.String("phone").Optional().Nillable().NotEmpty(),
		field.String("email").Optional().Nillable().Validate(lower),
		field.String("password_hash").Optional().Nillable().Sensitive().
			Comment("Null for users who only sign in with a code."),
		field.String("nickname").Default(""),
		field.String("avatar_url").Default(""),
		field.Enum("status").Values("active", "disabled", "deleted").Default("active").
			Comment("Deleting an account keeps the row and clears phone and email, which frees them for a new registration."),
		field.String("locale").Default("").Validate(optional(locale)).
			Comment("Language of the app, for text messages and mail."),
		field.String("country").Default("").Validate(optional(country)).
			Comment("ISO 3166-1 alpha-2 code chosen at registration."),
		field.Time("last_login_at").Optional().Nillable(),
		field.Time("disabled_at").Optional().Nillable().Comment("Set while the status is disabled."),
	}
}

func (EndUser) Edges() []ent.Edge {
	return []ent.Edge{edge.To("bindings", DeviceBinding.Type).Immutable().Annotations(cascade)}
}

func (EndUser) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields(tenantColumn, "phone").Unique(),
		index.Fields(tenantColumn, "email").Unique(),
	}
}

func (EndUser) Annotations() []schema.Annotation {
	return []schema.Annotation{checks(map[string]string{
		"end_users_reachable": "status = 'deleted' OR phone IS NOT NULL OR email IS NOT NULL",
	})}
}

// tokenFields are shared by the refresh tokens of app users and admins. A
// refresh marks the presented token used and creates its successor in the same
// family. A used token is accepted again for a short grace period, so that a
// client that lost the answer can retry; presenting it later means theft and
// revokes the family. Signing out revokes the family too.
func tokenFields() []ent.Field {
	return []ent.Field{
		field.String("token_hash").Unique().Immutable().NotEmpty().Sensitive(),
		field.UUID("family_id", uuid.UUID{}).Immutable(),
		field.Time("expires_at").Immutable(),
		field.Time("used_at").Optional().Nillable().Comment("First exchanged for a successor."),
		field.Time("revoked_at").Optional().Nillable(),
		field.String("ip").Default("").Immutable(),
		field.String("user_agent").Default("").Immutable(),
	}
}

func tokenIndexes(owner string) []ent.Index {
	return []ent.Index{
		index.Fields(owner),
		index.Fields("family_id"),
		index.Fields("expires_at"),
	}
}

// RefreshToken is a refresh token of an app user.
type RefreshToken struct{ ent.Schema }

func (RefreshToken) Mixin() []ent.Mixin { return scoped() }

func (RefreshToken) Fields() []ent.Field {
	return append(tokenFields(), field.UUID("user_id", uuid.UUID{}).Immutable())
}

func (RefreshToken) Edges() []ent.Edge {
	return []ent.Edge{edge.To("user", EndUser.Type).Field("user_id").Unique().Required().Immutable().Annotations(cascade)}
}

func (RefreshToken) Indexes() []ent.Index { return tokenIndexes("user_id") }

// AdminRefreshToken is a refresh token of a console account. Its tenant_id must
// equal the account's: null for platform administrators.
type AdminRefreshToken struct{ ent.Schema }

func (AdminRefreshToken) Mixin() []ent.Mixin { return platform() }

func (AdminRefreshToken) Fields() []ent.Field {
	return append(tokenFields(), field.UUID("admin_user_id", uuid.UUID{}).Immutable())
}

func (AdminRefreshToken) Edges() []ent.Edge {
	return []ent.Edge{edge.To("admin_user", AdminUser.Type).Field("admin_user_id").Unique().Required().Immutable().Annotations(cascade)}
}

func (AdminRefreshToken) Indexes() []ent.Index { return tokenIndexes("admin_user_id") }

// UsageRecord aggregates metered usage per device and calendar day.
type UsageRecord struct{ ent.Schema }

func (UsageRecord) Mixin() []ent.Mixin { return scoped() }

func (UsageRecord) Fields() []ent.Field {
	return []ent.Field{
		field.String("day").Immutable().Validate(isDay).
			Comment("YYYY-MM-DD: the calendar day in the time zone of the tenant."),
		field.UUID("device_id", uuid.UUID{}).Immutable().
			Comment("Not a foreign key: usage outlives the device."),
		field.Float("asr_seconds").Default(0).Min(0),
		field.Int64("tts_chars").Default(0).NonNegative(),
		field.Int64("llm_input_tokens").Default(0).NonNegative(),
		field.Int64("llm_output_tokens").Default(0).NonNegative(),
		field.Enum("source").Values("tenant", "platform").Default("tenant").Immutable().
			Comment("Whose service account was used, the tenant's own or the platform's."),
	}
}

func isDay(s string) error {
	_, err := time.Parse(time.DateOnly, s)
	return err
}

func (UsageRecord) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields(tenantColumn, "day", "device_id", "source").Unique(),
		index.Fields(tenantColumn, "device_id", "day"),
	}
}

// AuditLog is append-only: no field can be updated. Entries about the platform
// itself have no tenant.
type AuditLog struct{ ent.Schema }

func (AuditLog) Mixin() []ent.Mixin { return platform() }

func (AuditLog) Fields() []ent.Field {
	return []ent.Field{
		field.Enum("actor_type").Values("admin", "user", "system").Immutable(),
		field.String("actor_id").Default("").Immutable(),
		field.String("action").NotEmpty().Immutable(),
		field.String("target_type").Default("").Immutable(),
		field.String("target_id").Default("").Immutable(),
		field.JSON("detail", map[string]any{}).Optional().Immutable(),
		field.String("ip").Default("").Immutable(),
		field.Enum("outcome").Values("success", "failure").Default("success").Immutable(),
	}
}

func (AuditLog) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields(tenantColumn, "target_type", "target_id", "id"),
		index.Fields(tenantColumn, "action", "created_at"),
		index.Fields(tenantColumn, "actor_id", "created_at"),
	}
}
