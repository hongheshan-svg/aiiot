package mqtt_test

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/mqtt"
)

// half is a connection from the given address, behind a balancer, that sends no
// more than its PROXY header.
func half(t *testing.T, address, from string) net.Conn {
	t.Helper()
	c, err := net.Dial("tcp", address)
	require.NoError(t, err)
	t.Cleanup(func() { _ = c.Close() })
	_, err = fmt.Fprintf(c, "PROXY TCP4 %s 10.0.0.1 4444 1883\r\n", from)
	require.NoError(t, err)
	time.Sleep(20 * time.Millisecond)
	return c
}

func closed(c net.Conn) bool {
	_ = c.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	_, err := c.Read(make([]byte, 1))
	var timeout net.Error
	return err != nil && !(errors.As(err, &timeout) && timeout.Timeout())
}

// A few addresses cannot keep everybody else from logging in.
func TestLoginSlots(t *testing.T) {
	a := newAcceptor()
	_, address := start(t, a, proxied(func(o *mqtt.Options) {
		o.HandshakeTimeout, o.MaxOpening = time.Minute, 16 // two for one source
	}))
	var first, others []net.Conn
	for range 3 {
		first = append(first, half(t, address, "198.51.100.1"))
	}
	require.True(t, closed(first[0]), "the oldest of the source goes")
	require.False(t, closed(first[1]))
	require.False(t, closed(first[2]))

	// Full: the oldest silent one makes room.
	for i := range 14 {
		others = append(others, half(t, address, fmt.Sprintf("203.0.113.%d", i)))
	}
	require.False(t, closed(first[1]))
	newcomer := half(t, address, "192.0.2.9")
	require.True(t, closed(first[1]))
	require.False(t, closed(newcomer))
	require.False(t, closed(others[0]))
}

// proxied trusts the header of a balancer on this machine.
func proxied(more func(*mqtt.Options)) func(*mqtt.Options) {
	return func(o *mqtt.Options) {
		o.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
		more(o)
	}
}

// A connection that says something but never logs in keeps no place from
// another of its address: only a whole CONNECT does.
func TestHalfAConnectKeepsNoPlace(t *testing.T) {
	a := newAcceptor()
	_, address := start(t, a, func(o *mqtt.Options) { o.MaxOpening = 16 })
	var idle []net.Conn
	for range 2 {
		c, err := net.Dial("tcp", address)
		require.NoError(t, err)
		defer c.Close()
		_, err = c.Write([]byte{0x10})
		require.NoError(t, err)
		idle = append(idle, c)
	}
	time.Sleep(50 * time.Millisecond)
	_, _, err := connect(t, address, "honest", nil)
	require.NoError(t, err)
	require.True(t, closed(idle[0]))
}

// And it is not given long to finish one.
func TestConnectDeadline(t *testing.T) {
	a := newAcceptor()
	_, address := start(t, a, func(o *mqtt.Options) { o.HandshakeTimeout = time.Minute })
	c, err := net.Dial("tcp", address)
	require.NoError(t, err)
	defer c.Close()
	_, err = c.Write([]byte{0x10})
	require.NoError(t, err)
	require.NoError(t, c.SetReadDeadline(time.Now().Add(mqtt.ConnectTimeout+2*time.Second)))
	_, err = c.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF)
}
