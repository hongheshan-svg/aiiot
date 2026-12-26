package service

import (
	"encoding/base64"
	"encoding/hex"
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

func TestCleanSeesThroughDisguises(t *testing.T) {
	const secret = "planted-Secret-0123456789"
	spaced := strings.Join(strings.Split(secret, ""), " ")
	hexed := hex.EncodeToString([]byte(secret))
	for name, text := range map[string]string{
		"spaced":       "key " + spaced + " refused",
		"grouped":      "key " + secret[:4] + " " + secret[4:9] + " " + secret[9:] + " refused",
		"hex":          "key " + hexed,
		"hex upper":    "key " + strings.ToUpper(hexed),
		"bearer":       "got " + base64.StdEncoding.EncodeToString([]byte("Bearer "+secret)),
		"user and key": "got " + base64.StdEncoding.EncodeToString([]byte("\x00bot\x00"+secret)),
	} {
		got := Clean(text, secret)
		require.Contains(t, got, "[redacted]", name)
		// What is left must not give away a run of the secret, however decoded.
		left := strings.ReplaceAll(got, " ", "")
		for _, word := range strings.Fields(got) {
			if raw, err := hex.DecodeString(word); err == nil {
				left += string(raw)
			}
			for skip := range 4 {
				if len(word) > skip {
					raw, _ := base64.RawStdEncoding.DecodeString(strings.TrimRight(word[skip:], "="))
					left += " " + string(raw)
				}
			}
		}
		for i := 0; i+2*fragment <= len(secret); i++ {
			require.NotContains(t, strings.ToLower(left), strings.ToLower(secret[i:i+2*fragment]), "%s: %s", name, got)
		}
	}
	require.Equal(t, "the model is not open to you", Clean("the model is not open to you", secret))
}

func TestConfigNeverPrintsTheSecret(t *testing.T) {
	c := Config{Secret: "planted"}
	require.NotContains(t, fmt.Sprintf("%v %+v %#v %s", c, c, c, c), "planted")
}
