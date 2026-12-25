package main

import (
	"context"
	"net/netip"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReport(t *testing.T) {
	o, err := policy("9.9.0.0/16", "8443")
	require.NoError(t, err)
	hosts := map[string]string{"a.example": "8.8.8.8", "b.example": "9.9.9.9", "c.example": "10.0.0.1"}
	var out strings.Builder
	report(t.Context(), &out, []string{
		"wss://a.example", "https://a.example:8443/v1", "http://a.example/v1", "https://b.example", "http://c.example:11434/v1",
	}, o, func(_ context.Context, h string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr(hosts[h])}, nil
	})
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	require.Len(t, lines, 3, out.String())
	require.Contains(t, lines[0], "refused a.example: port 80")
	require.Contains(t, lines[1], "refused b.example: 9.9.9.9 is in a network")
	require.Equal(t, "c.example: a private address", lines[2])

	_, err = policy("x", "")
	require.Error(t, err)
	_, err = policy("", "0")
	require.Error(t, err)
}
