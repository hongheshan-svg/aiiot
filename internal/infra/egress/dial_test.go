package egress

import (
	"context"
	"net"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
)

// A dial that is not HTTP gets the same checks, with its own ports besides.
func TestDialContext(t *testing.T) {
	ctx := context.Background()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	port := l.Addr().(*net.TCPAddr).Port

	g := New(Options{})
	for _, address := range []string{l.Addr().String(), "10.0.0.1:465", "[::1]:465", "169.254.169.254:465"} {
		_, err := g.DialContext(ctx, "tcp", address, 465, port)
		require.ErrorIs(t, err, ErrNotPublic, address)
	}
	// A name that resolves to this machine is judged by the address.
	g = New(Options{Resolve: func(context.Context, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}})
	_, err = g.DialContext(ctx, "tcp", "mail.example.com:465", 465)
	require.ErrorIs(t, err, ErrNotPublic)
	// A public address at a port that is not allowed.
	g = New(Options{LocalAddrs: func() ([]net.Addr, error) { return nil, nil }})
	require.ErrorIs(t, g.checkAddress("93.184.216.34:22", []int{465, 587}), ErrNotPublic)
	require.NoError(t, g.checkAddress("93.184.216.34:587", []int{465, 587}))
	require.ErrorIs(t, g.check("tcp", "93.184.216.34:587", nil), ErrNotPublic)

	c, err := AllowingPrivate().DialContext(ctx, "tcp", l.Addr().String())
	require.NoError(t, err)
	require.NoError(t, c.Close())
}
