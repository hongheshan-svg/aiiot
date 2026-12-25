package config

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVendorNetworksAndPorts(t *testing.T) {
	c, err := load(t, "voice: { blocked_vendor_networks: [203.0.114.7, 2400:3200::/32], extra_vendor_ports: [8443] }")
	require.NoError(t, err)
	require.Equal(t, []int{8443}, c.Voice.ExtraVendorPorts)
	p, err := c.Voice.BlockedVendorPrefixes()
	require.NoError(t, err)
	require.Equal(t, "[203.0.114.7/32 2400:3200::/32]", fmt.Sprint(p))

	c, err = load(t, "", "AIIOT_VOICE__BLOCKED_VENDOR_NETWORKS=::ffff:11.0.0.0/104, 12.1.2.3/8", "AIIOT_VOICE__EXTRA_VENDOR_PORTS=80,8443")
	require.NoError(t, err)
	require.Equal(t, []int{80, 8443}, c.Voice.ExtraVendorPorts)
	p, err = c.Voice.BlockedVendorPrefixes()
	require.NoError(t, err)
	require.Equal(t, "[11.0.0.0/8 12.0.0.0/8]", fmt.Sprint(p))

	for _, bad := range []string{
		"voice: { blocked_vendor_networks: [vendor.example] }",
		"voice: { extra_vendor_ports: [70000] }",
		"voice: { extra_vendor_ports: [https] }",
	} {
		_, err := load(t, bad)
		require.Error(t, err, bad)
	}
}
