package adminapi

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMasks(t *testing.T) {
	for in, want := range map[string]string{
		"":              "",
		"1":             "*",
		"12":            "**",
		"123":           "*23",
		"1234567":       "*****67",
		"12345678":      "****5678",
		"+15005550006":  "********0006",
		"电话一二三":         "***二三",
		"not a number!": "*********ber!",
	} {
		require.Equal(t, want, maskPhone(in), in)
	}
	for in, want := range map[string]string{
		"":                   "***",
		"no-at-sign":         "***",
		"@example.com":       "***",
		"a@example.com":      "***@example.com",
		"ab@example.com":     "***@example.com",
		"abc@example.com":    "a***@example.com",
		"张伟@example.com":     "***@example.com",
		"张小伟@例子.example":     "张***@例子.example",
		"a@b@example.com":    "***@b@example.com",
		"parent@example.com": "p***@example.com",
	} {
		require.Equal(t, want, maskEmail(in), in)
	}
}
