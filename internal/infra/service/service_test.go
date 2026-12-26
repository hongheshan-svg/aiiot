package service

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCleanHidesSecrets(t *testing.T) {
	const secret = "planted-Secret-0123456789"
	for name, text := range map[string]string{
		"whole":    "bad key " + secret + " given",
		"part":     "key ending " + secret[14:] + " is unknown",
		"start":    "key " + secret[:8] + "**** is unknown",
		"case":     "KEY " + strings.ToUpper(secret),
		"base64":   "auth " + base64.StdEncoding.EncodeToString([]byte(secret)) + " refused",
		"broken":   secret[:10] + "\n" + secret,
		"repeated": secret + secret,
	} {
		got := Clean(text, secret)
		for i := 0; i+fragment <= len(secret); i++ {
			require.NotContains(t, strings.ToLower(got), strings.ToLower(secret[i:i+fragment]), "%s: %s", name, got)
		}
	}
	require.Equal(t, "a b", Clean("a\x00\n\tb", ""))
	require.LessOrEqual(t, len([]rune(Clean(strings.Repeat("长", 1000)))), maxVendorText+1)
	require.Equal(t, "short [redacted]", Clean("short abc", "abc"))
}

func TestConfigNeverPrintsTheSecret(t *testing.T) {
	c := Config{Secret: "planted"}
	require.NotContains(t, fmt.Sprintf("%v %+v %#v %s", c, c, c, c), "planted")
}
