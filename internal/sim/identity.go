package sim

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/google/uuid"
)

// Defaults of a simulated device.
const (
	DefaultBaseMAC  = "02:00:00:00:00:01" // locally administered, obviously synthetic
	DefaultBoard    = "aiiot-sim"
	DefaultVersion  = "2.6.1" // firmware version of the pinned reference
	DefaultLanguage = "en-US" // Kconfig default LANGUAGE_EN_US
)

// Identity is what distinguishes one device from another.
type Identity struct {
	MAC      string // Device-Id: six colon-separated hex pairs
	ClientID string // Client-Id: UUID v4
	Board    string
	Version  string // running firmware version
	Language string // BCP 47 tag: Accept-Language and the body's language
	// SerialNumber switches activation to version 2 (HMAC challenge).
	SerialNumber string
	// HMACKey plays the role of the eFuse HMAC key. It is never logged.
	HMACKey []byte
}

// UserAgent is the firmware's "board/version".
func (i Identity) UserAgent() string { return i.Board + "/" + i.Version }

// NewIdentity returns the identity of device number offset counted from
// baseMAC. The client id is derived from the MAC so that a device keeps its
// identity between runs, as the firmware's persisted UUID does.
func NewIdentity(baseMAC string, offset int) (Identity, error) {
	if baseMAC == "" {
		baseMAC = DefaultBaseMAC
	}
	hw, err := net.ParseMAC(baseMAC)
	if err != nil || len(hw) != 6 {
		return Identity{}, fmt.Errorf("sim: invalid MAC address %q", baseMAC)
	}
	if offset < 0 {
		return Identity{}, errors.New("sim: negative device offset")
	}
	var v uint64
	for _, b := range hw {
		v = v<<8 | uint64(b)
	}
	v += uint64(offset)
	for i := 5; i >= 0; i-- {
		hw[i] = byte(v)
		v >>= 8
	}
	mac := strings.ToLower(hw.String())
	return Identity{
		MAC:      mac,
		ClientID: clientID(mac),
		Board:    DefaultBoard,
		Version:  DefaultVersion,
		Language: DefaultLanguage,
	}, nil
}

func clientID(mac string) string {
	sum := sha256.Sum256([]byte("aiiot-sim:" + mac))
	var id uuid.UUID
	copy(id[:], sum[:])
	id[6] = id[6]&0x0f | 0x40 // version 4
	id[8] = id[8]&0x3f | 0x80 // RFC 4122 variant
	return id.String()
}
