// Package token issues and verifies device access tokens. A token is signed
// with a key derived from security.jwt_secret, which all nodes share, so any
// node accepts what another has issued, without a lookup.
//
// A token is a bearer credential: never log it. It proves who the device was
// when the token was issued. Whether it may still connect is decided from the
// database at every connection, so disabling a device does not have to wait for
// its tokens to expire.
//
// Tokens are long-lived, because the firmware fetches one only when it boots.
// To revoke them, for example when a toy changes hands, each carries the
// credential epoch of the device (Device.credential_epoch) at issue time, and
// the session runtime refuses any other than the current one. Raising the
// epoch is therefore part of unbinding a device. It does not end connections
// that are already open: whoever raises it has to close those.
package token

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
)

var (
	// ErrInvalid reports a token that is malformed, forged or for another use.
	ErrInvalid = errors.New("token: invalid")
	// ErrExpired reports a genuine token past its expiry.
	ErrExpired = errors.New("token: expired")
)

const (
	version = "d1."
	// maxLength is far above any genuine token.
	maxLength = 2048
)

// Signer issues and verifies tokens. It is safe for concurrent use.
type Signer struct {
	key []byte
	now func() time.Time
}

// NewSigner derives the signing key from the decoded security.jwt_secret.
func NewSigner(secret []byte) (*Signer, error) {
	if len(secret) < 32 {
		return nil, errors.New("token: the secret needs at least 32 bytes")
	}
	key, err := crypto.DeriveKey(secret, "aiiot/device-token/v1")
	if err != nil {
		return nil, fmt.Errorf("token: %w", err)
	}
	return &Signer{key: key, now: time.Now}, nil
}

type claims struct {
	Audience  string    `json:"aud"`
	Tenant    uuid.UUID `json:"tid"`
	Product   uuid.UUID `json:"pid"`
	Device    uuid.UUID `json:"did"`
	DeviceKey string    `json:"key,omitempty"`
	ClientID  string    `json:"cid,omitempty"`
	Language  string    `json:"lng,omitempty"`
	Epoch     *int64    `json:"epo,omitempty"`
	Expires   int64     `json:"exp"` // unix seconds
}

// Issue returns a token for d that is valid for ttl. audience is the name of
// the adapter; other adapters will not accept the token. The result contains
// only URL-safe characters and fits an Authorization header or MQTT password.
// d.Epoch must be set from the device's current credential_epoch.
func (s *Signer) Issue(audience string, d core.DeviceRef, ttl time.Duration) (string, error) {
	if audience == "" || ttl <= 0 || d.TenantID == uuid.Nil || d.ProductID == uuid.Nil || d.DeviceID == uuid.Nil {
		return "", errors.New("token: issue needs an audience, a positive ttl and tenant, product and device ids")
	}
	if !d.Epoch.Presented || d.Epoch.Number < 0 {
		return "", errors.New("token: issue needs the device's credential epoch")
	}
	b, err := json.Marshal(claims{
		Audience: audience, Tenant: d.TenantID, Product: d.ProductID, Device: d.DeviceID,
		DeviceKey: d.DeviceKey, ClientID: d.ClientID, Language: d.Language, Epoch: &d.Epoch.Number, Expires: s.now().Add(ttl).Unix(),
	})
	if err != nil {
		return "", fmt.Errorf("token: %w", err)
	}
	body := version + base64.RawURLEncoding.EncodeToString(b)
	t := body + "." + base64.RawURLEncoding.EncodeToString(s.mac(body))
	if len(t) > maxLength {
		return "", errors.New("token: device key or client id too long")
	}
	return t, nil
}

// Verify checks a token and returns the device it was issued for, without the
// product key. The caller compares DeviceKey and ClientID with what the device
// presents besides the token, if it presents them.
func (s *Signer) Verify(audience, t string) (core.DeviceRef, error) {
	dot := strings.LastIndexByte(t, '.')
	if len(t) > maxLength || !strings.HasPrefix(t, version) || dot < len(version) {
		return core.DeviceRef{}, ErrInvalid
	}
	body := t[:dot]
	// Strict decoding: a token has exactly one valid spelling.
	enc := base64.RawURLEncoding.Strict()
	mac, err := enc.DecodeString(t[dot+1:])
	if err != nil || !hmac.Equal(mac, s.mac(body)) {
		return core.DeviceRef{}, ErrInvalid
	}
	raw, err := enc.DecodeString(body[len(version):])
	if err != nil {
		return core.DeviceRef{}, ErrInvalid
	}
	var c claims
	if json.Unmarshal(raw, &c) != nil || c.Audience != audience {
		return core.DeviceRef{}, ErrInvalid
	}
	if s.now().Unix() >= c.Expires {
		return core.DeviceRef{}, ErrExpired
	}
	d := core.DeviceRef{TenantID: c.Tenant, ProductID: c.Product, DeviceID: c.Device, DeviceKey: c.DeviceKey, ClientID: c.ClientID, Language: c.Language}
	if c.Epoch != nil {
		d.Epoch = core.Epoch(*c.Epoch)
	}
	return d, nil
}

func (s *Signer) mac(body string) []byte {
	h := hmac.New(sha256.New, s.key)
	h.Write([]byte(body))
	return h.Sum(nil)
}
