package crypto

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

func sealer(t *testing.T, fill byte) *Sealer {
	t.Helper()
	s, err := NewSealer(bytes.Repeat([]byte{fill}, KeySize))
	require.NoError(t, err)
	return s
}

func TestSealOpen(t *testing.T) {
	s := sealer(t, 1)
	for _, pt := range []string{"", "secret", string(make([]byte, 10_000))} {
		a, err := s.Seal([]byte(pt), []byte("aad"))
		require.NoError(t, err)
		require.Equal(t, keyVersion1, a[0])
		require.Len(t, a, 1+12+len(pt)+16)
		b, err := s.Seal([]byte(pt), []byte("aad"))
		require.NoError(t, err)
		require.NotEqual(t, a, b, "nonces must differ")
		got, err := s.Open(a, []byte("aad"))
		require.NoError(t, err)
		require.Equal(t, pt, string(got))
	}
}

func TestOpenRejects(t *testing.T) {
	s := sealer(t, 1)
	ct, err := s.Seal([]byte("secret"), []byte("tenant-a"))
	require.NoError(t, err)

	for i := range ct { // every byte is protected, including version and nonce
		bad := bytes.Clone(ct)
		bad[i] ^= 1
		_, err := s.Open(bad, []byte("tenant-a"))
		if i == 0 {
			require.ErrorIs(t, err, ErrUnknownKeyVersion)
		} else {
			require.ErrorIs(t, err, ErrDecrypt, "byte %d", i)
		}
	}
	for n := range ct {
		_, err := s.Open(ct[:n], []byte("tenant-a"))
		require.ErrorIs(t, err, ErrDecrypt, "truncated to %d", n)
	}
	_, err = s.Open(ct, []byte("tenant-b"))
	require.ErrorIs(t, err, ErrDecrypt)
	_, err = s.Open(ct, nil)
	require.ErrorIs(t, err, ErrDecrypt)
	_, err = sealer(t, 2).Open(ct, []byte("tenant-a"))
	require.ErrorIs(t, err, ErrDecrypt)
}

func TestNewSealerKeySize(t *testing.T) {
	for _, n := range []int{0, 16, 31, 33} {
		_, err := NewSealer(make([]byte, n))
		require.Error(t, err)
	}
}

func TestDeriveKey(t *testing.T) {
	a, err := DeriveKey([]byte("secret"), "a")
	require.NoError(t, err)
	again, err := DeriveKey([]byte("secret"), "a")
	require.NoError(t, err)
	b, err := DeriveKey([]byte("secret"), "b")
	require.NoError(t, err)
	require.Len(t, a, KeySize)
	require.Equal(t, a, again)
	require.NotEqual(t, a, b)
}
