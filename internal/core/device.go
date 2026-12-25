// Package core is the platform's uniform device vocabulary: which device, of
// which product, and the messages that protocol adapters produce and consume.
// Nothing here knows a wire protocol, a transport or the database.
package core

import (
	"encoding/json"
	"log/slog"
	"slices"

	"github.com/google/uuid"
)

// DeviceRef identifies one device. The IDs are authoritative; the keys are what
// the device itself knows and are there for adapters and logs.
type DeviceRef struct {
	TenantID   uuid.UUID `json:"tenant_id"`
	ProductID  uuid.UUID `json:"product_id"`
	DeviceID   uuid.UUID `json:"device_id"`
	ProductKey string    `json:"product_key,omitempty"`
	// DeviceKey is unique within the product; for xiaozhi it is the MAC.
	DeviceKey string `json:"device_key,omitempty"`
	// ClientID identifies the installation of the firmware, not the hardware.
	ClientID string `json:"client_id,omitempty"`
	// Language is what the device last reported, as a BCP 47 tag from
	// ParseLanguage; empty means unknown. It is not part of the identity. It is
	// here so that a device token can carry it from the request that reports it
	// (the OTA check of xiaozhi) to the connection, which does not.
	Language string `json:"language,omitempty"`
	// Epoch is the generation of the credential the device presented. The
	// runtime refuses a connection without one, or with another than the
	// device's current one.
	Epoch CredentialEpoch `json:"epoch,omitzero"`
	// Via is the gateway whose session speaks for the device; zero for a device
	// that speaks for itself. What it reports is recorded only while it is
	// behind that gateway.
	Via uuid.UUID `json:"via,omitzero"`
}

// CredentialEpoch is the generation of a device's credential. The zero value
// means that none was presented, which differs from generation 0.
type CredentialEpoch struct {
	Number    int64 `json:"number"`
	Presented bool  `json:"presented"`
}

// Epoch returns the presented generation n.
func Epoch(n int64) CredentialEpoch { return CredentialEpoch{Number: n, Presented: true} }

// LogValue implements slog.LogValuer with the IDs only: the hardware address
// stays out of the logs.
func (d DeviceRef) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("tenant", d.TenantID.String()),
		slog.String("product", d.ProductID.String()),
		slog.String("id", d.DeviceID.String()),
	)
}

// Product is what a session needs to know about the product of its device. It
// is a snapshot taken when the device connected, shared by everything in the
// session: treat it as read-only.
type Product struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	Key      string
	Name     string
	Category string
	// Protocol is the name of the adapter that serves the product's devices.
	Protocol string
	// Capabilities are the names of the capabilities attached to a session, in
	// the order in which they see a message.
	Capabilities []string
	Model        ThingModel
	// ProtocolConfig is a JSON object that only the product's adapter
	// interprets, such as a register map.
	ProtocolConfig json.RawMessage
	// AllowPlaintextControl opts the product in to control over connections
	// that are not encrypted. The session runtime does not rely on this
	// snapshot: it reads the current value when it has to refuse.
	AllowPlaintextControl bool
}

// Has reports whether the product has the named capability.
func (p *Product) Has(capability string) bool { return slices.Contains(p.Capabilities, capability) }
