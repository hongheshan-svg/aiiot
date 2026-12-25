// Package crypto seals secrets at rest and derives purpose-bound keys.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"errors"
	"fmt"
)

// KeySize is the master key length in bytes.
const KeySize = 32

const keyVersion1 byte = 1

var (
	// ErrDecrypt reports that a ciphertext is damaged, was sealed with another
	// key, or was bound to different associated data.
	ErrDecrypt = errors.New("crypto: decryption failed")
	// ErrUnknownKeyVersion reports a ciphertext sealed with a key version this
	// Sealer does not hold.
	ErrUnknownKeyVersion = errors.New("crypto: unknown key version")
)

// Sealer encrypts with AES-256-GCM. A sealed value is
//
//	key version (1 byte) | nonce (12 bytes) | ciphertext | tag (16 bytes)
//
// and the key version is authenticated together with the caller's aad. A
// Sealer is safe for concurrent use.
type Sealer struct {
	current byte
	keys    map[byte]cipher.AEAD
}

// NewSealer returns a Sealer for a 32-byte master key.
func NewSealer(masterKey []byte) (*Sealer, error) {
	if len(masterKey) != KeySize {
		return nil, fmt.Errorf("crypto: master key must be %d bytes, got %d", KeySize, len(masterKey))
	}
	block, err := aes.NewCipher(masterKey)
	if err != nil {
		return nil, fmt.Errorf("crypto: %w", err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block) // prepends the nonce itself
	if err != nil {
		return nil, fmt.Errorf("crypto: %w", err)
	}
	return &Sealer{current: keyVersion1, keys: map[byte]cipher.AEAD{keyVersion1: aead}}, nil
}

// Seal encrypts plaintext and binds it to aad, which is not stored and must be
// given again to Open. Use an aad that names where the value lives (for example
// tenant, table and column) so sealed values cannot be swapped between rows.
func (s *Sealer) Seal(plaintext, aad []byte) ([]byte, error) {
	aead := s.keys[s.current]
	out := make([]byte, 1, 1+len(plaintext)+aead.Overhead())
	out[0] = s.current
	return aead.Seal(out, nil, plaintext, boundAAD(s.current, aad)), nil
}

// Open reverses Seal. It returns ErrDecrypt or ErrUnknownKeyVersion.
func (s *Sealer) Open(ciphertext, aad []byte) ([]byte, error) {
	if len(ciphertext) == 0 {
		return nil, ErrDecrypt
	}
	aead, ok := s.keys[ciphertext[0]]
	if !ok {
		return nil, fmt.Errorf("%w: %d", ErrUnknownKeyVersion, ciphertext[0])
	}
	pt, err := aead.Open(nil, nil, ciphertext[1:], boundAAD(ciphertext[0], aad))
	if err != nil {
		return nil, ErrDecrypt
	}
	return pt, nil
}

func boundAAD(version byte, aad []byte) []byte {
	return append([]byte{version}, aad...)
}

// DeriveKey derives an independent 32-byte key from secret with HKDF-SHA256,
// so one configured secret can serve several purposes without key reuse.
func DeriveKey(secret []byte, purpose string) ([]byte, error) {
	return hkdf.Key(sha256.New, secret, nil, purpose, KeySize)
}
