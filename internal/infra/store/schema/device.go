package schema

import (
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/category"
)

// Product is a model of hardware.
type Product struct{ ent.Schema }

func (Product) Mixin() []ent.Mixin { return scoped() }

func (Product) Fields() []ent.Field {
	return []ent.Field{
		field.String("key").Unique().Immutable().NotEmpty().
			Comment("Globally unique and fixed: it is part of the OTA address burnt into devices."),
		field.String("name").NotEmpty(),
		field.String("category").Validate(categoryName).
			Comment("Name of a product category. Whoever creates products checks that it is registered."),
		field.String("protocol").Validate(protocolName).
			Comment("Name of a protocol adapter. Whoever creates products checks that it is registered."),
		field.Strings("capabilities").Default([]string{}),
		field.JSON("thing_model", json.RawMessage{}).Default(json.RawMessage(`{"properties":[],"events":[],"services":[]}`)),
		field.Strings("board_types").Default([]string{}),
		field.String("provisioning").Default(category.ProvisioningActivationCode).Validate(provisioning).
			Comment("How the devices of the product come into being."),
		protocolConfig(),
		field.Bool("is_default").Default(false).
			Comment("Receives devices that call in on a tenant's domain without a product key."),
		field.Enum("status").Values("active", "disabled").Default("active"),
		field.Bool("require_proof").Default(false).
			Comment("Activate a device only after it has proven to hold the key of its serial number."),
		field.Bool("allow_plaintext_control").Default(false).
			Comment("Allow writes and service calls over a connection that is not encrypted."),
		field.JSON("presentation", map[string]PropertyHint{}).Default(map[string]PropertyHint{}).
			Comment("How the console shows properties of the thing model, by property id. It does not describe the hardware."),
		field.JSON("display", category.Display{}).Default(category.Display{}).
			Comment("How the app shows the product."),
	}
}

func (Product) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("devices", Device.Type).Immutable().Annotations(restrict),
		edge.To("firmwares", Firmware.Type).Immutable().Annotations(restrict),
	}
}

func (Product) Indexes() []ent.Index {
	return []ent.Index{
		uniqueWhere("product_one_default", "is_default", tenantColumn),
	}
}

// Hooks checks protocol_config.
func (Product) Hooks() []ent.Hook { return []ent.Hook{checkProtocolConfig} }

// PropertyHint is how the console shows one property.
type PropertyHint struct {
	// List makes the property a column of the device list.
	List bool `json:"list,omitempty"`
	// Key marks a key figure, shown at the head of the device page.
	Key bool `json:"key,omitempty"`
	// Widget is "number", "gauge", "switch", "state" or empty.
	Widget string `json:"widget,omitempty"`
}

// Device is one piece of hardware.
//
// Presence is a compare-and-set on connection_id, so that a late disconnect
// from an old connection cannot mark a device offline that has already come
// back elsewhere:
//
//	connect:    set online, connection_id = new, last_seen_at
//	disconnect: clear online and connection_id where connection_id = mine
//	sweep:      the same where online and last_seen_at < limit
//
// A device may sit behind a gateway, which is a device itself: parent_id names
// it and address is where the device is on it. There is one level only. The
// database checks that parent and address go together, that the address is
// unique on the gateway and that a gateway with devices cannot be deleted;
// package device keeps the tree flat.
//
// last_seen_at is indexed for online devices; refresh it every few minutes, not
// on every packet.
type Device struct{ ent.Schema }

func (Device) Mixin() []ent.Mixin { return scoped() }

func (Device) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("product_id", uuid.UUID{}),
		field.String("device_key").NotEmpty(),
		field.String("client_id").Default(""),
		field.String("serial_number").Default(""),
		field.String("name").Default(""),
		field.Enum("status").Values("inactive", "active", "disabled").Default("inactive"),
		field.Bool("online").Default(false),
		field.String("connection_id").Optional().Nillable().
			Comment("Identifies the connection that set online."),
		field.Bool("link_encrypted").Default(false).
			Comment("Whether the connection that set online is encrypted; meaningful only while online."),
		field.Time("last_seen_at").Optional().Nillable(),
		field.String("firmware_version").Default(""),
		field.JSON("component_versions", map[string]string{}).Optional().
			Comment("Versions of the other parts of the firmware, by component, as last reported."),
		field.String("board_type").Default(""),
		field.String("ip").Default(""),
		field.Time("activated_at").Optional().Nillable(),
		field.UUID("group_id", uuid.UUID{}).Optional().Nillable().
			Comment("The DeviceGroup that holds the device, such as a project or a site."),
		field.UUID("parent_id", uuid.UUID{}).Optional().Nillable().
			Comment("The gateway the device sits behind."),
		field.String("address").Default("").Validate(maxBytes(128)).
			Comment("Where the device is on its gateway; empty exactly when it has none."),
		field.Time("parent_since").Optional().Nillable().
			Comment("When it came behind its present gateway."),
		field.JSON("carried", map[string]time.Time{}).Optional().
			Comment("By user id, since when those had access who kept it through the last move."),
		field.Time("held_since").Optional().Nillable().
			Comment("When the present holding began: nothing recorded before is the holder's."),
		protocolConfig(),
		field.String("language").Default("").Validate(optional(locale)).
			Comment("What the firmware reported at its last check-in."),
		field.Int64("credential_epoch").Default(0).NonNegative().
			Comment("Generation of the device's tokens; raising it revokes those issued before."),
		field.JSON("metadata", map[string]any{}).Default(map[string]any{}),
	}
}

func (Device) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("product", Product.Type).Ref("devices").Field("product_id").Unique().Required(),
		edge.To("group", DeviceGroup.Type).Field("group_id").Unique().Annotations(restrict),
		edge.To("children", Device.Type).Immutable().Annotations(restrict).
			From("parent").Field("parent_id").Unique(),
		edge.To("bindings", DeviceBinding.Type).Immutable().Annotations(cascade),
		edge.To("shadow", DeviceShadow.Type).Unique().Immutable().Annotations(cascade),
	}
}

func (Device) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("product_id", "device_key").Unique(),
		index.Fields(tenantColumn, "product_id", "id"),
		// How many devices run each version.
		index.Fields(tenantColumn, "product_id", "board_type", "firmware_version"),
		index.Fields("group_id"),
		uniqueWhere("device_parent_address", "parent_id IS NOT NULL", "parent_id", "address"),
		// Partial, so that they only hold online devices and the offline ones
		// cost nothing.
		indexWhere("device_online_tenant", "online", tenantColumn, "id"),
		indexWhere("device_online_product", "online", tenantColumn, "product_id", "id"),
		indexWhere("device_online_last_seen", "online", "last_seen_at"),
	}
}

func (Device) Annotations() []schema.Annotation {
	return []schema.Annotation{checks(map[string]string{
		"devices_parent_address": "((parent_id IS NULL) = (address = ''))",
		"devices_not_own_parent": "parent_id IS NULL OR parent_id <> id",
	})}
}

// Hooks checks protocol_config.
func (Device) Hooks() []ent.Hook { return []ent.Hook{checkProtocolConfig} }

// DeviceBinding links an app user to a device. To list a user's devices, page
// through the bindings by device_id and load their devices with WithDevice.
// Filtering devices with HasBindingsWith makes SQLite walk the whole tenant.
type DeviceBinding struct{ ent.Schema }

func (DeviceBinding) Mixin() []ent.Mixin { return scoped() }

func (DeviceBinding) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.UUID("user_id", uuid.UUID{}).Immutable(),
		field.Enum("role").Values("owner", "member"),
	}
}

func (DeviceBinding) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("device", Device.Type).Ref("bindings").Field("device_id").Unique().Required().Immutable(),
		edge.From("user", EndUser.Type).Ref("bindings").Field("user_id").Unique().Required().Immutable(),
	}
}

func (DeviceBinding) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "device_id").Unique(),
		index.Fields("device_id"),
		uniqueWhere("devicebinding_one_owner", "role = 'owner'", "device_id"),
	}
}

// ActivationCode binds an inactive device to the user who types the code. Codes
// are short, so they are unique only among the unused ones of a tenant, and a
// device has at most one unused code. Issue a code by deleting the device's
// unused one and any expired unused row with the same code, then inserting.
type ActivationCode struct{ ent.Schema }

func (ActivationCode) Mixin() []ent.Mixin { return scoped() }

func (ActivationCode) Fields() []ent.Field {
	return []ent.Field{
		field.String("code").Immutable().Sensitive().Match(regexp.MustCompile(`^[0-9]{6}$`)),
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.String("challenge").Default("").Immutable().Sensitive(),
		field.Time("expires_at").Immutable(),
		field.Time("used_at").Optional().Nillable(),
		field.UUID("used_by", uuid.UUID{}).Optional().Nillable(),
	}
}

func (ActivationCode) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("device", Device.Type).Field("device_id").Unique().Required().Immutable().Annotations(cascade),
		edge.To("used_by_user", EndUser.Type).Field("used_by").Unique().Annotations(restrict),
	}
}

func (ActivationCode) Indexes() []ent.Index {
	return []ent.Index{
		uniqueWhere("activationcode_live_code", "used_at IS NULL", tenantColumn, "code"),
		uniqueWhere("activationcode_live_device", "used_at IS NULL", "device_id"),
		index.Fields("device_id"),
		index.Fields("used_by"),
		index.Fields("expires_at"),
	}
}

// ClaimCode lets an app user bind a device that an operator has entered
// beforehand. Only a hash of the code is kept. A device has at most one code
// that is neither used nor revoked.
type ClaimCode struct{ ent.Schema }

func (ClaimCode) Mixin() []ent.Mixin { return scoped() }

func (ClaimCode) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.String("code_hash").Immutable().Sensitive().Match(regexp.MustCompile(`^[0-9a-f]{64}$`)),
		field.Time("expires_at").Optional().Nillable().Immutable(),
		field.Time("used_at").Optional().Nillable(),
		field.UUID("used_by", uuid.UUID{}).Optional().Nillable(),
		field.Time("revoked_at").Optional().Nillable(),
	}
}

func (ClaimCode) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("device", Device.Type).Field("device_id").Unique().Required().Immutable().Annotations(cascade),
		edge.To("used_by_user", EndUser.Type).Field("used_by").Unique().Annotations(restrict),
	}
}

func (ClaimCode) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields(tenantColumn, "code_hash").Unique(),
		uniqueWhere("claimcode_live_device", "used_at IS NULL AND revoked_at IS NULL", "device_id"),
		index.Fields("device_id"),
		index.Fields("used_by"),
	}
}

// FailedChange is the last change of a property that was given up.
type FailedChange struct {
	// Command is the one that carried the value; its outcome says why.
	Command uuid.UUID `json:"command"`
	// Code is the reason once it is known.
	Code string    `json:"code,omitempty"`
	At   time.Time `json:"at"`
	// Was is the reported value at that time. The entry is over once the device
	// reports another.
	Was json.RawMessage `json:"was,omitempty"`
}

// DeviceShadow holds property values by property id. Update it with a
// compare-and-set on version.
type DeviceShadow struct{ ent.Schema }

func (DeviceShadow) Mixin() []ent.Mixin { return scoped() }

func (DeviceShadow) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.JSON("reported", map[string]json.RawMessage{}).Default(map[string]json.RawMessage{}),
		field.JSON("desired", map[string]json.RawMessage{}).Default(map[string]json.RawMessage{}),
		field.JSON("failed", map[string]FailedChange{}).Default(map[string]FailedChange{}).
			Comment("Why a desired value was withdrawn, by property id."),
		field.Int64("version").Default(0).NonNegative(),
	}
}

func (DeviceShadow) Edges() []ent.Edge {
	return []ent.Edge{edge.From("device", Device.Type).Ref("shadow").Field("device_id").Unique().Required().Immutable()}
}

// version accepts dotted integers, the only form the firmware can compare.
func version(s string) error {
	if !versionRE.MatchString(s) {
		return errors.New("must be dotted integers such as 2.6.1")
	}
	return nil
}

var versionRE = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)

// Firmware is an uploaded image. Its file and what identifies it never change;
// package firmware decides who is offered it.
type Firmware struct{ ent.Schema }

func (Firmware) Mixin() []ent.Mixin { return scoped() }

func (Firmware) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("product_id", uuid.UUID{}).Immutable(),
		field.String("version").Immutable().Validate(version),
		field.String("board_type").Default("").Immutable().Comment(`"" fits every board.`),
		field.String("component").Default("").Immutable().
			Comment(`The part the image is for, such as an application; "" is the main firmware.`),
		field.String("kind").Default("esp").Immutable().NotEmpty().Comment(`How the image was checked, such as "esp".`),
		field.String("chip").Default("").Immutable(),
		field.String("project_name").Default("").Immutable(),
		field.String("min_version").Default("").Immutable().Validate(optional(version)).
			Comment("Only devices that run at least this version are offered the image."),
		field.String("blob_key").NotEmpty().Immutable(),
		field.Int64("size").Positive().Immutable(),
		field.String("sha256").Immutable().Match(regexp.MustCompile(`^[0-9a-f]{64}$`)),
		field.JSON("release_notes", map[string]string{}).Default(map[string]string{}).
			Comment("By BCP 47 tag."),
		field.Enum("status").Values("draft", "released", "withdrawn").Default("draft"),
		field.Time("released_at").Optional().Nillable(),
	}
}

func (Firmware) Edges() []ent.Edge {
	return []ent.Edge{edge.From("product", Product.Type).Ref("firmwares").Field("product_id").Unique().Required().Immutable()}
}

func (Firmware) Indexes() []ent.Index {
	return []ent.Index{index.Fields("product_id", "component", "board_type", "version").Unique()}
}

// OTACampaign rolls a firmware out without asking the owners.
type OTACampaign struct{ ent.Schema }

func (OTACampaign) Mixin() []ent.Mixin { return scoped() }

func (OTACampaign) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("firmware_id", uuid.UUID{}).Immutable(),
		field.String("name").Default("").Validate(maxBytes(200)),
		field.Enum("target").Values("all", "percent", "devices"),
		field.Int("percent").Default(100).Range(0, 100),
		field.JSON("device_ids", []uuid.UUID{}).Default([]uuid.UUID{}).
			Comment("Only a request: ownership is checked when an OTARecord is created per device."),
		field.Bool("reinstall").Default(false).
			Comment("Also offers the version to devices that run it or a newer one."),
		field.Bool("restart").Default(false).
			Comment("Idle devices are told to restart and fetch it, within the window."),
		field.String("window_start").Default("").Comment(`"HH:MM"; "" with window_end: any time.`),
		field.String("window_end").Default(""),
		field.String("timezone").Default("").Comment(`Of the window; "" is the tenant's.`),
		field.Int("failure_percent").Default(20).Range(0, 100).
			Comment("The campaign pauses when more than this share of the devices it tried has failed."),
		field.Int("failure_minimum").Default(10).Positive().Comment("Devices tried before the share counts."),
		field.Enum("status").Values("draft", "running", "paused", "done").Default("draft"),
		field.String("pause_reason").Default(""),
		field.Time("started_at").Optional().Nillable(),
		field.Time("finished_at").Optional().Nillable(),
	}
}

func (OTACampaign) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("firmware", Firmware.Type).Field("firmware_id").Unique().Required().Immutable().Annotations(restrict),
		edge.To("records", OTARecord.Type).Annotations(restrict),
	}
}

func (OTACampaign) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("firmware_id"),
		index.Fields(tenantColumn, "status", "id"),
	}
}

// OTARecord is what one device has to do with one firmware.
type OTARecord struct{ ent.Schema }

func (OTARecord) Mixin() []ent.Mixin { return scoped() }

func (OTARecord) Fields() []ent.Field {
	return []ent.Field{
		field.UUID("device_id", uuid.UUID{}).Immutable(),
		field.UUID("firmware_id", uuid.UUID{}).Immutable(),
		field.String("component").Default("").Immutable(),
		field.UUID("campaign_id", uuid.UUID{}).Optional().Nillable(),
		field.Enum("source").Values("campaign", "owner", "operator").Comment("Who asked for the upgrade."),
		field.String("from_version").Default(""),
		field.String("to_version").NotEmpty().Immutable(),
		field.Enum("status").Values("pending", "offered", "downloading", "succeeded", "unverified", "failed", "cancelled").
			Default("pending"),
		field.Bool("open").Default(true).Comment("Set exactly while status is pending, offered or downloading."),
		field.Bool("force").Default(false).Comment("An explicit reinstallation or downgrade."),
		field.Int("attempts").Default(0).NonNegative().Comment("Offers made."),
		field.Int("failures").Default(0).NonNegative().Comment("Offers that came to nothing."),
		field.String("error").Default("").Comment("Code of the last failure or of the cancellation."),
		field.Time("requested_at").Default(now).Comment("When it was started, or started anew."),
		field.Time("offered_at").Optional().Nillable(),
		field.Time("fetched_at").Optional().Nillable().Comment("When the last byte of the image was sent."),
		// When the device was told to restart and fetch it, at most once for an
		// attempt, and whether it has not asked again since.
		field.Time("restarted_at").Optional().Nillable(),
		field.Bool("awaiting_restart").Default(false),
		field.Time("finished_at").Optional().Nillable(),
	}
}

func (OTARecord) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("campaign", OTACampaign.Type).Ref("records").Field("campaign_id").Unique(),
		edge.To("firmware", Firmware.Type).Field("firmware_id").Unique().Required().Immutable().Annotations(restrict),
		edge.To("device", Device.Type).Field("device_id").Unique().Required().Immutable().Annotations(cascade),
	}
}

func (OTARecord) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("device_id", "firmware_id").Unique(),
		uniqueWhere("ota_record_one_open", "open", "device_id", "component"),
		index.Fields("campaign_id", "status"),
		index.Fields("open", "status"),
		index.Fields(tenantColumn, "device_id", "id"),
	}
}
