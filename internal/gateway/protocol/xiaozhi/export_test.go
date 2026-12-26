package xiaozhi

import (
	"time"

	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
)

// Reissue signs a credential again with another expiry, as if the check-in had
// been long ago.
func Reissue(jwtSecret []byte, password string, expires time.Time) (string, error) {
	key, err := crypto.DeriveKey(jwtSecret, credentialPurpose)
	if err != nil {
		return "", err
	}
	ref, flags, err := readCredential(key, password, time.Unix(0, 0))
	if err != nil {
		return "", err
	}
	return issueCredential(key, ref, flags, expires)
}

// BrokerAddress is where the plain listener of a started adapter is.
func BrokerAddress(a protocol.Adapter) string {
	return a.(*adapter).mqtt.server.Addr(0).String()
}
