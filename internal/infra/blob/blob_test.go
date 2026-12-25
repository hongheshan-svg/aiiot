package blob_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
)

func TestValidateKey(t *testing.T) {
	for _, key := range []string{"a", "t1/firmware/1.0.bin", "音频/a b", "..a/b..", strings.Repeat("a", 512)} {
		require.NoError(t, blob.ValidateKey(key), key)
	}
	for _, key := range []string{"", "/a", "a/", "a//b", ".", "..", "a/../b", "a/./b", `a\b`, "a\x00b", "a\nb", "\xff", strings.Repeat("a", 513)} {
		require.ErrorIs(t, blob.ValidateKey(key), blob.ErrInvalidKey, "%q", key)
	}
}
