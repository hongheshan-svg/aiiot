package volc

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"
)

func TestAVendorsWordsQuoteNoPieceOfTheKey(t *testing.T) {
	const key = "planted-volc-key-8842"
	c := &Config{Secret: key}
	for _, said := range []string{"key ending " + key[len(key)-8:], base64.StdEncoding.EncodeToString([]byte("Bearer " + key))} {
		got := c.Failure(45000000, said, "log").Error()
		require.Contains(t, got, "[redacted]", said)
	}
}

func TestAClosingVendorQuotesNoKey(t *testing.T) {
	const key = "planted-volc-key-8842"
	c := &Config{Secret: key}
	err := c.Cleaned(websocket.CloseError{Code: websocket.StatusPolicyViolation, Reason: "bad key " + key[8:]})
	require.NotContains(t, err.Error(), key[8:])
	require.Equal(t, websocket.StatusPolicyViolation, websocket.CloseStatus(err))
	require.Equal(t, context.Canceled, c.Cleaned(context.Canceled))
}
