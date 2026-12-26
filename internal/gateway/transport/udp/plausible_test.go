package udp

// Nothing moves the window or the address of a conversation before it is
// plausible: a packet without the key, sent blind or from elsewhere, must not
// shut the device out or take its audio.

import (
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// voice is an Opus packet of one 60 ms mono SILK frame.
func voice(n int) []byte { return append([]byte{0x58}, fmt.Sprintf("-%d", n)...) }

func voiced(t *testing.T, probe bool) (*Server, *Channel, chan got) {
	t.Helper()
	s, err := Listen("127.0.0.1:0", 2)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	in := make(chan got, 1024)
	c, err := s.Open(ChannelOptions{Probe: probe, FrameDuration: 60 * time.Millisecond,
		Deliver: func(p []byte, ts uint32) { in <- got{p, ts} }})
	require.NoError(t, err)
	return s, c, in
}

func TestOpusPlausible(t *testing.T) {
	for _, c := range []struct {
		head [2]byte
		n    int
		ok   bool
	}{
		{[2]byte{0x58}, 40, true},        // SILK wideband, 60 ms
		{[2]byte{0x59}, 40, false},       // two of them: 120 ms
		{[2]byte{0x5c}, 40, false},       // stereo
		{[2]byte{0x4b, 0x03}, 40, true},  // three SILK frames of 20 ms
		{[2]byte{0xfb, 0x03}, 40, true},  // three CELT frames of 20 ms
		{[2]byte{0xfb, 0x02}, 40, false}, // 40 ms
		{[2]byte{0xfb}, 1, false},        // the count is missing
		{[2]byte{0x08}, 40, false},       // 20 ms
	} {
		require.Equal(t, c.ok, opusPlausible(c.head, c.n, 60*time.Millisecond), "%x %d", c.head, c.n)
	}
}

func TestForgeryCannotShutOutOrRedirect(t *testing.T) {
	for _, probe := range []bool{true, false} {
		t.Run(fmt.Sprint("probe=", probe), func(t *testing.T) {
			s, c, in := voiced(t, probe)
			d, evil := newDevice(t, s, c), newDevice(t, s, c)
			// A forged first packet takes nothing.
			evil.send(t, evil.packet(1, 0, []byte{0xff, 0xff, 0xff}))
			silent(t, in)
			require.False(t, c.Addr().IsValid())
			if probe {
				// Nor does audio before the device has shown where it is.
				evil.send(t, evil.packet(2, 0, voice(0)))
				silent(t, in)
				d.send(t, d.ping(1))
				require.Len(t, d.receive(t, time.Second), probeSize)
			}
			d.send(t, d.packet(1, 0, voice(1)))
			expect(t, in, string(voice(1)))
			home := c.Addr()
			for _, seq := range []uint32{1000, 2000, 3000} {
				evil.send(t, evil.packet(seq, 0, []byte{0xff, 0xff}))
			}
			silent(t, in)
			for i := 2; i < 100; i++ {
				d.send(t, d.packet(uint32(i), 0, voice(i)))
				expect(t, in, string(voice(i)))
			}
			require.Equal(t, home, c.Addr())
		})
	}
}

func TestLargeJumpNeedsConfirmation(t *testing.T) {
	c := &Channel{tokens: packetBurst}
	from, elsewhere := netip.MustParseAddrPort("127.0.0.1:1"), netip.MustParseAddrPort("127.0.0.1:2")
	now := time.Now()
	require.True(t, c.accept(header{seq: 1}, from, now))
	require.False(t, c.accept(header{seq: 500}, from, now))
	require.True(t, c.accept(header{seq: 2}, from, now), "one jump moves nothing")
	require.False(t, c.accept(header{seq: 500}, from, now))
	require.False(t, c.accept(header{seq: 501}, from, now))
	require.True(t, c.accept(header{seq: 502}, from, now))
	require.True(t, c.accept(header{seq: 503}, from, now))
	// From elsewhere nothing counts until followed.
	require.False(t, c.accept(header{seq: 504}, elsewhere, now))
	require.True(t, c.accept(header{seq: 504}, from, now))
}

func TestProbeMovesAtMostOnceASecond(t *testing.T) {
	s, c, _ := voiced(t, true)
	a, b, victim := newDevice(t, s, c), newDevice(t, s, c), newDevice(t, s, c)
	a.send(t, a.ping(1))
	require.NotNil(t, a.receive(t, time.Second))
	b.send(t, a.ping(2))
	require.NotNil(t, b.receive(t, time.Second))
	moved := c.Addr()
	victim.send(t, a.ping(3))
	require.NotNil(t, victim.receive(t, time.Second))
	require.Equal(t, moved, c.Addr())
}
