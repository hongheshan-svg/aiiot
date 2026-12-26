package session

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Refusals are throttled by where they come from: one holder has a whole /64.
func TestRefusalSource(t *testing.T) {
	require.Equal(t, source("[2001:db8::1]:1"), source("[2001:db8::ffff:2]:2"))
	require.NotEqual(t, source("[2001:db8::1]:1"), source("[2001:db8:0:1::1]:1"))
	require.Equal(t, "192.0.2.1", source("[::ffff:192.0.2.1]:5"))
	require.Equal(t, "192.0.2.1", source("192.0.2.1:5"))
	require.Equal(t, "pipe", source("pipe"))
}
