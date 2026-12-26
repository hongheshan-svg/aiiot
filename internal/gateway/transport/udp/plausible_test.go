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
	s, err := Listen("127.0.0.1:0", 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	in := make(chan got, 1024)
	c, err := s.Open(ChannelOptions{Probe: probe, FrameDuration: 60 * time.Millisecond,
		Deliver: func(p []byte, ts uint32, lost int) { in <- got{p, ts} }})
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
	c := newTestChannel()
	from, elsewhere := netip.MustParseAddrPort("127.0.0.1:1"), netip.MustParseAddrPort("127.0.0.1:2")
	now := time.Now()
	require.True(t, take(c, 1, from, now))
	require.False(t, take(c, 500, from, now))
	require.True(t, take(c, 2, from, now), "one jump moves nothing")
	require.False(t, take(c, 500, from, now))
	require.False(t, take(c, 501, from, now))
	require.True(t, take(c, 502, from, now))
	require.True(t, take(c, 503, from, now))
	// From elsewhere nothing counts until followed.
	require.False(t, take(c, 504, elsewhere, now))
	require.True(t, take(c, 504, from, now))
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

func collect(t *testing.T, in chan got, want ...int) {
	t.Helper()
	have, expected := []string{}, []string{}
	for _, n := range want {
		expected = append(expected, string(voice(n)))
		select {
		case g := <-in:
			have = append(have, string(g.payload))
		case <-time.After(2 * time.Second):
			t.Fatalf("only %v of %v arrived", have, want)
		}
	}
	require.ElementsMatch(t, expected, have)
	silent(t, in)
}

// The firmware repeats a lost PING only a second later: the opening words
// arrive meanwhile and count, while nothing is sent anywhere yet.
func TestNothingIsLostWhenTheFirstPingIs(t *testing.T) {
	s, c, in := voiced(t, true)
	d := newDevice(t, s, c)
	for i := 1; i <= 5; i++ {
		d.send(t, d.packet(uint32(i), 0, voice(i)))
	}
	collect(t, in, 1, 2, 3, 4, 5)
	require.False(t, c.Addr().IsValid(), "audio aims nothing")
}

// A NAT that changes while a child speaks: the next PING is 15 s away.
func TestRebindDuringSpeechLosesNothing(t *testing.T) {
	s, c, in := voiced(t, true)
	d := newDevice(t, s, c)
	d.send(t, d.ping(1))
	require.Len(t, d.receive(t, time.Second), probeSize)
	old := c.Addr()
	d.send(t, d.packet(1, 0, voice(1)))
	collect(t, in, 1)
	moved, evil := newDevice(t, s, c), newDevice(t, s, c)
	for i := 2; i <= 6; i++ {
		// Forged packets between the real ones take nothing away.
		evil.send(t, evil.packet(uint32(i+1000), 0, []byte{0xff, 0xff}))
		moved.send(t, d.packet(uint32(i), 0, voice(i)))
	}
	collect(t, in, 2, 3, 4, 5, 6)
	require.Equal(t, old, c.Addr(), "the downlink waits for a PING")
	moved.send(t, d.packet(4, 0, voice(4)))
	silent(t, in)
}

// What is sent without the key decrypts to noise, which counts for nothing.
func TestForgedPacketsAmongRealOnes(t *testing.T) {
	for _, probe := range []bool{true, false} {
		for _, forged := range []int{1, 3} {
			t.Run(fmt.Sprint("probe=", probe, " forged=", forged), func(t *testing.T) {
				s, c, in := voiced(t, probe)
				d, evil := newDevice(t, s, c), newDevice(t, s, c)
				d.send(t, d.packet(1, 0, voice(1)))
				collect(t, in, 1)
				if probe {
					d.send(t, d.ping(1))
					require.Len(t, d.receive(t, time.Second), probeSize)
				}
				home := c.Addr()
				for i := range forged {
					evil.send(t, evil.packet(uint32(2+i), 0, []byte{0xff, byte(i)}))
				}
				for i := 2; i <= 8; i++ {
					d.send(t, d.packet(uint32(i), 0, voice(i)))
					evil.send(t, evil.packet(uint32(i+1), 0, []byte{0xff, 0x00}))
				}
				collect(t, in, 2, 3, 4, 5, 6, 7, 8)
				require.Equal(t, home, c.Addr())
			})
		}
	}
}

// Noise from one address does not add up to a move, however much of it: the few
// packets that pass by chance are not in a row.
func TestNoiseBreaksTheRow(t *testing.T) {
	c := newTestChannel()
	now := time.Now()
	home := netip.MustParseAddrPort("192.0.2.1:1000")
	noisy := netip.MustParseAddrPort("192.0.2.2:2000")
	require.True(t, take(c, 1, home, now))
	for i := uint32(2); i < 20; i += 2 {
		require.False(t, take(c, i, noisy, now))
		_, _, ok := c.accept(header{seq: i + 1}, noisy, now, func() []byte { return nil })
		require.False(t, ok)
	}
	require.Equal(t, home, c.heard)
}

func take(c *Channel, seq uint32, from netip.AddrPort, now time.Time) bool {
	_, _, ok := c.accept(header{seq: seq}, from, now, func() []byte { return []byte{} })
	return ok
}

// Whoever knows the SSRC can send junk from anywhere. It spends nothing of what
// the device sends from its own address, and no probe's share.
func TestJunkFromElsewhereShutsNothingOut(t *testing.T) {
	s, c, in := voiced(t, true)
	d, other := newDevice(t, s, c), newDevice(t, s, c)
	d.send(t, d.packet(1, 0, voice(1)))
	collect(t, in, 1)
	junk := header{kind: typeAudio, ssrc: c.ssrc, seq: 5}
	now := time.Now()
	for range 10 * packetBurst {
		_, _, ok := c.accept(junk, netip.MustParseAddrPort("192.0.2.9:9"), now, func() []byte { return nil })
		require.False(t, ok)
	}
	for i := uint32(2); i <= 20; i++ {
		_, _, ok := c.accept(header{seq: i}, c.heard, now, func() []byte { return nil })
		require.True(t, ok, i)
	}
	other.send(t, other.ping(1))
	require.Len(t, other.receive(t, time.Second), probeSize)
}

// A move forgets nothing of what has been taken.
func TestNothingIsTakenTwiceAcrossAMove(t *testing.T) {
	c := newTestChannel()
	now := time.Now()
	home := netip.MustParseAddrPort("192.0.2.1:1000")
	moved := netip.MustParseAddrPort("192.0.2.2:2000")
	for i := uint32(1); i <= 10; i++ {
		require.True(t, take(c, i, home, now))
	}
	require.False(t, take(c, 11, moved, now))
	require.False(t, take(c, 12, moved, now))
	require.True(t, take(c, 13, moved, now))
	for i := uint32(1); i <= 13; i++ {
		require.False(t, take(c, i, moved, now), i)
	}
}

func newTestChannel() *Channel {
	now := time.Now()
	return &Channel{own: newBudget(packetRate, packetBurst, now), strange: newBudget(strangeRate, strangeBurst, now)}
}

// Readers of one socket, and networks, hand packets that lie close together on
// in any order.
func TestConfirmationInAnyOrder(t *testing.T) {
	home := netip.MustParseAddrPort("192.0.2.1:1000")
	moved := netip.MustParseAddrPort("192.0.2.2:2000")
	for _, c := range []struct {
		name string
		seqs []uint32 // as they arrive; the last makes the move
		want []uint32 // as they are handed over; none: no move
	}{
		{"in order", []uint32{11, 12, 13}, []uint32{11, 12, 13}},
		{"last two swapped", []uint32{11, 13, 12}, []uint32{11, 12, 13}},
		{"first two swapped", []uint32{12, 11, 13}, []uint32{11, 12, 13}},
		{"rotated left", []uint32{12, 13, 11}, []uint32{11, 12, 13}},
		{"rotated right", []uint32{13, 11, 12}, []uint32{11, 12, 13}},
		{"reversed", []uint32{13, 12, 11}, []uint32{11, 12, 13}},
		{"with losses", []uint32{17, 11, 14}, []uint32{11, 14, 17}},
		{"after a jump", []uint32{502, 500, 501}, []uint32{500, 501, 502}},
		{"repeated", []uint32{11, 11, 12}, nil},
		{"repeated later", []uint32{11, 12, 11}, nil},
		{"too far apart", []uint32{11, 12, 11 + rowSpan + 1}, nil},
		{"taken before", []uint32{9, 11, 12}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			ch := newTestChannel()
			ch.probe = true
			now := time.Now()
			ch.heard, ch.addr = home, home
			for i := uint32(1); i <= 10; i++ {
				require.True(t, take(ch, i, home, now))
			}
			var ready []packet
			for _, seq := range c.seqs {
				require.Nil(t, ready, "moved early")
				var ok bool
				ready, _, ok = ch.accept(header{seq: seq, timestamp: seq}, moved, now, func() []byte { return []byte{byte(seq)} })
				require.Equal(t, ready != nil, ok)
			}
			var got []uint32
			for _, p := range ready {
				require.Equal(t, []byte{byte(p.seq)}, p.payload)
				require.Equal(t, p.seq, p.timestamp)
				got = append(got, p.seq)
			}
			require.Equal(t, c.want, got)
			require.Equal(t, home, ch.addr, "audio aims nothing")
			require.LessOrEqual(t, len(ch.held), followAfter-1)
			for _, seq := range got {
				require.False(t, take(ch, seq, moved, now), "taken twice: %d", seq)
			}
		})
	}
}
