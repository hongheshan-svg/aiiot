package egress

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOperatorAddresses(t *testing.T) {
	for _, c := range []struct {
		address          string
		encrypted, plain bool
	}{
		{"127.0.0.1:8100", true, true},
		{"10.1.2.3:8100", true, true},
		{"172.18.0.4:8100", true, true},
		{"[fd12::1]:8100", true, true},
		{"93.184.216.34:443", true, false},
		{"169.254.169.254:80", false, false},
		{"[::ffff:169.254.169.254]:80", false, false},
		{"[64:ff9b::a9fe:a9fe]:80", false, false},
		{"100.100.100.200:80", false, false},
		{"168.63.129.16:80", false, false},
		{"[fd00:ec2::254]:80", false, false},
		{"[fe80::1]:80", false, false},
		{"0.0.0.0:80", false, false},
		{"224.0.0.1:80", false, false},
	} {
		require.Equal(t, c.encrypted, checkOperator(c.address, false) == nil, c.address)
		require.Equal(t, c.plain, checkOperator(c.address, true) == nil, "plain %s", c.address)
	}
}
