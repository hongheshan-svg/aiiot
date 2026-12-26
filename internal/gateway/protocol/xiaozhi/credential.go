package xiaozhi

// The password of a device's MQTT connection, which a check-in issues. It is
// short, because it is stored by the device and some modems limit its length,
// and it works for nothing else than the broker.
//
// Its expiry is not the end of it: see authenticateMQTT.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
)

const (
	credentialVersion = 1
	credentialPurpose = "aiiot/mqtt-credential/v1"
	credentialMAC     = 16
	credentialFixed   = 2 + 4*16 + 6 + 8 + 8 + 1

	credentialMCP byte = 1 // the device declared MCP at its check-in
)

var (
	errCredential = errors.New("xiaozhi: invalid MQTT credential")
	errExpired    = errors.New("xiaozhi: MQTT credential has expired")
)

// issueCredential signs what a device is, until expires. ref needs what
// Authenticate returns.
func issueCredential(key []byte, ref core.DeviceRef, flags byte, expires time.Time) (string, error) {
	client, err := uuid.Parse(ref.ClientID)
	mac, macErr := net.ParseMAC(ref.DeviceKey)
	lang := ref.Language
	if err != nil || macErr != nil || len(mac) != 6 || !ref.Epoch.Presented || len(lang) > 35 {
		return "", errCredential
	}
	b := []byte{credentialVersion, flags}
	for _, id := range []uuid.UUID{ref.TenantID, ref.ProductID, ref.DeviceID, client} {
		b = append(b, id[:]...)
	}
	b = append(b, mac...)
	b = binary.BigEndian.AppendUint64(b, uint64(ref.Epoch.Number))
	b = binary.BigEndian.AppendUint64(b, uint64(expires.Unix()))
	b = append(append(b, byte(len(lang))), lang...)
	return base64.RawURLEncoding.EncodeToString(append(b, sign(key, b)...)), nil
}

func sign(key, b []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(b)
	return m.Sum(nil)[:credentialMAC]
}

func readCredential(key []byte, s string, now time.Time) (core.DeviceRef, byte, error) {
	b, err := base64.RawURLEncoding.Strict().DecodeString(s)
	if err != nil || len(b) < credentialFixed+credentialMAC || len(key) == 0 {
		return core.DeviceRef{}, 0, errCredential
	}
	body := b[:len(b)-credentialMAC]
	if !hmac.Equal(sign(key, body), b[len(body):]) || body[0] != credentialVersion ||
		len(body) != credentialFixed+int(body[credentialFixed-1]) {
		return core.DeviceRef{}, 0, errCredential
	}
	id := func(i int) uuid.UUID { return uuid.UUID(body[2+16*i : 18+16*i]) }
	rest := body[2+4*16:]
	mac := hex.EncodeToString(rest[:6])
	ref := core.DeviceRef{
		TenantID: id(0), ProductID: id(1), DeviceID: id(2), ClientID: id(3).String(),
		DeviceKey: mac[0:2] + ":" + mac[2:4] + ":" + mac[4:6] + ":" + mac[6:8] + ":" + mac[8:10] + ":" + mac[10:12],
		Epoch:     core.Epoch(int64(binary.BigEndian.Uint64(rest[6:]))),
		Language:  string(body[credentialFixed:]),
	}
	if !now.Before(time.Unix(int64(binary.BigEndian.Uint64(rest[14:])), 0)) {
		return ref, body[1], errExpired
	}
	return ref, body[1], nil
}
