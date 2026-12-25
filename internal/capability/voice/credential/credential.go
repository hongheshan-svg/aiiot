// Package credential seals the secret of a ProviderCredential. Everything that
// stores or reads such a secret must go through it: the ciphertext is bound to
// its row, so that a value copied to another credential or tenant is useless.
package credential

import (
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
)

// Seal returns the value for the secret column of the credential with the given
// id. The id must be known beforehand (store.NewID). An empty secret gives nil,
// which is what the column holds when the vendor needs none.
func Seal(s *crypto.Sealer, tenantID, credentialID uuid.UUID, secret string) ([]byte, error) {
	aad, err := associated(tenantID, credentialID)
	if err != nil || secret == "" {
		return nil, err
	}
	return s.Seal([]byte(secret), aad)
}

// Open reverses Seal. Errors never contain the secret.
func Open(s *crypto.Sealer, tenantID, credentialID uuid.UUID, sealed []byte) (string, error) {
	aad, err := associated(tenantID, credentialID)
	if err != nil || len(sealed) == 0 {
		return "", err
	}
	secret, err := s.Open(sealed, aad)
	if err != nil {
		return "", fmt.Errorf("credential %s: %w", credentialID, err)
	}
	return string(secret), nil
}

func associated(tenantID, credentialID uuid.UUID) ([]byte, error) {
	if tenantID == uuid.Nil || credentialID == uuid.Nil {
		return nil, errors.New("credential: tenant and credential id are required")
	}
	return fmt.Appendf(nil, "provider_credentials/secret/%s/%s", tenantID, credentialID), nil
}
