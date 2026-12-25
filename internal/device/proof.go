package device

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
)

// serialKeyPurpose separates serial keys from every other use of the master key.
const serialKeyPurpose = "aiiot/device-serial-key/v1"

// SerialKey returns the 32-byte HMAC key of the device with that serial number
// of a product. The platform stores no per-device key: a factory tool burns the
// result into the device (eFuse HMAC key 0 on ESP32), and the platform derives
// it again to check the device's proof. masterKey is the decoded
// security.master_key. Never log the result.
func SerialKey(masterKey []byte, productKey, serial string) ([]byte, error) {
	if len(masterKey) != crypto.KeySize {
		return nil, fmt.Errorf("device: master key must be %d bytes", crypto.KeySize)
	}
	if productKey == "" || !ValidSerial(serial) {
		return nil, errors.New("device: a product key and a serial number are required")
	}
	// ValidSerial excludes the separator, so the pair is unambiguous.
	return crypto.DeriveKey(masterKey, serialKeyPurpose+"\x00"+productKey+"\x00"+serial)
}

// VerifyProof reports whether proof is the lower- or upper-case hex form of
// HMAC-SHA256(key, challenge).
func VerifyProof(key []byte, challenge, proof string) bool {
	got, err := hex.DecodeString(proof)
	if err != nil || len(got) != sha256.Size {
		return false
	}
	h := hmac.New(sha256.New, key)
	h.Write([]byte(challenge))
	return hmac.Equal(got, h.Sum(nil))
}

// ValidSerial reports whether s can be a serial number as the firmware reads it
// from eFuse: 1 to 32 printable ASCII characters.
func ValidSerial(s string) bool {
	if s == "" || len(s) > 32 {
		return false
	}
	for i := range len(s) {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}
