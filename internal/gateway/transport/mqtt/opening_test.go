package mqtt

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSourceOfAnIPv6AddressIsItsNetwork(t *testing.T) {
	source := func(s string) netip.Addr { return sourceOf(netip.MustParseAddr(s)) }
	require.Equal(t, source("2001:db8:1:2::1"), source("2001:db8:1:2:ffff::9"))
	require.NotEqual(t, source("2001:db8:1:2::1"), source("2001:db8:1:3::1"))
	require.NotEqual(t, source("192.0.2.1"), source("192.0.2.2"))
	require.Equal(t, source("192.0.2.1"), source("::ffff:192.0.2.1"))
}
