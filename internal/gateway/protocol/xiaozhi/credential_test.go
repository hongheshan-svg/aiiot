package xiaozhi

import (
	"bytes"
	"encoding/base64"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
)

func testRef() core.DeviceRef {
	return core.DeviceRef{TenantID: uuid.New(), ProductID: uuid.New(), DeviceID: uuid.New(), ClientID: uuid.NewString(),
		DeviceKey: "02:00:00:00:00:0a", Language: "zh-Hant-TW", Epoch: core.Epoch(3)}
}

func TestCredential(t *testing.T) {
	key, now, ref := bytes.Repeat([]byte{1}, 32), time.Now(), testRef()
	password, err := issueCredential(key, ref, credentialMCP, now.Add(time.Hour))
	require.NoError(t, err)
	require.Less(t, len(password), 200, "modems limit the length")
	got, flags, err := readCredential(key, password, now)
	require.NoError(t, err)
	require.Equal(t, ref, got)
	require.Equal(t, credentialMCP, flags)

	_, _, err = readCredential(key, password, now.Add(time.Hour))
	require.ErrorIs(t, err, errExpired)
	_, _, err = readCredential(bytes.Repeat([]byte{2}, 32), password, now)
	require.ErrorIs(t, err, errCredential)
	raw, err := base64.RawURLEncoding.DecodeString(password)
	require.NoError(t, err)
	for i := range raw {
		forged := bytes.Clone(raw)
		forged[i] ^= 1
		_, _, err := readCredential(key, base64.RawURLEncoding.EncodeToString(forged), now)
		require.ErrorIs(t, err, errCredential, "byte %d", i)
	}
	_, _, err = readCredential(nil, password, now)
	require.Error(t, err)
}

func FuzzCredential(f *testing.F) {
	key := bytes.Repeat([]byte{1}, 32)
	valid, err := issueCredential(key, testRef(), 0, time.Unix(1<<40, 0))
	require.NoError(f, err)
	f.Add(valid)
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		if _, _, err := readCredential(key, s, time.Unix(0, 0)); err == nil && s != valid {
			t.Fatalf("accepted %q", s)
		}
	})
}
