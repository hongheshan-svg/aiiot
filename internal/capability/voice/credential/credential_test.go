package credential

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
)

func TestSealIsBoundToTheRow(t *testing.T) {
	s, err := crypto.NewSealer(make([]byte, crypto.KeySize))
	require.NoError(t, err)
	tenant, id := uuid.New(), uuid.New()
	sealed, err := Seal(s, tenant, id, "key")
	require.NoError(t, err)
	require.NotContains(t, string(sealed), "key")

	got, err := Open(s, tenant, id, sealed)
	require.NoError(t, err)
	require.Equal(t, "key", got)

	_, err = Open(s, tenant, uuid.New(), sealed)
	require.ErrorIs(t, err, crypto.ErrDecrypt)
	_, err = Open(s, uuid.New(), id, sealed)
	require.ErrorIs(t, err, crypto.ErrDecrypt)

	sealed, err = Seal(s, tenant, id, "")
	require.NoError(t, err)
	require.Nil(t, sealed)
	got, err = Open(s, tenant, id, nil)
	require.NoError(t, err)
	require.Empty(t, got)

	_, err = Seal(s, tenant, uuid.Nil, "key")
	require.Error(t, err)
}
