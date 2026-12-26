package udp

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"net"
	"net/netip"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// device does what the firmware does with what the server hello says.
type device struct {
	conn  *net.UDPConn
	block cipher.Block
	key   []byte
	nonce []byte
}

func newDevice(t testing.TB, s *Server, c *Channel) *device {
	t.Helper()
	conn, err := net.DialUDP("udp", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: s.Port()})
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	block, err := aes.NewCipher(c.Key())
	require.NoError(t, err)
	return &device{conn: conn, block: block, key: c.Key(), nonce: c.Nonce()}
}

func (d *device) packet(seq, timestamp uint32, payload []byte) []byte {
	b := make([]byte, headerSize+len(payload))
	putHeader(b, header{kind: typeAudio, length: len(payload), ssrc: binary.BigEndian.Uint32(d.nonce[4:]), timestamp: timestamp, seq: seq})
	cipher.NewCTR(d.block, b[:headerSize]).XORKeyStream(b[headerSize:], payload)
	return b
}

func (d *device) send(t testing.TB, b []byte) {
	t.Helper()
	_, err := d.conn.Write(b)
	require.NoError(t, err)
}

func (d *device) ping(seq uint32) []byte {
	b := make([]byte, probeSize)
	copy(b, []byte{typePing, 0, 0, 16})
	copy(b[4:8], d.nonce[4:8])
	b[15] = byte(seq)
	m := hmac.New(sha256.New, d.key)
	m.Write(b[:16])
	copy(b[16:], m.Sum(nil))
	return b
}

func (d *device) receive(t testing.TB, wait time.Duration) []byte {
	t.Helper()
	require.NoError(t, d.conn.SetReadDeadline(time.Now().Add(wait)))
	b := make([]byte, maxDatagram)
	n, err := d.conn.Read(b)
	if err != nil {
		return nil
	}
	return b[:n]
}

type got struct {
	payload []byte
	ts      uint32
}

func setup(t testing.TB, probe bool) (*Server, *Channel, chan got) {
	t.Helper()
	s, err := Listen("127.0.0.1:0", 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	in := make(chan got, 1024)
	c, err := s.Open(ChannelOptions{Probe: probe, Deliver: func(p []byte, ts uint32, lost int) { in <- got{p, ts} }})
	require.NoError(t, err)
	return s, c, in
}

func expect(t *testing.T, in chan got, payload string) {
	t.Helper()
	select {
	case g := <-in:
		require.Equal(t, payload, string(g.payload))
	case <-time.After(2 * time.Second):
		t.Fatalf("%q did not arrive", payload)
	}
}

func silent(t *testing.T, in chan got) {
	t.Helper()
	select {
	case g := <-in:
		t.Fatalf("unexpected %q", g.payload)
	case <-time.After(100 * time.Millisecond):
	}
}

// The test vectors of docs/mqtt-udp-probe.md section 12.
func TestProbeVectors(t *testing.T) {
	key, _ := hex.DecodeString("000102030405060708090a0b0c0d0e0f")
	ping, _ := hex.DecodeString("02000010112233440000000000000001daef4dd63a34feb152d16095500e9506")
	pong, _ := hex.DecodeString("030000101122334400000000000000017cd8501761355f1009447bad2c4f8a56")
	c := &Channel{probe: true, probes: newBudget(probeRate, probeBurst, time.Now()), mac: hmac.New(sha256.New, key)}
	h, ok := parse(ping)
	require.True(t, ok)
	require.True(t, c.answer(ping, h, netip.MustParseAddrPort("127.0.0.1:1"), time.Now()))
	require.Equal(t, pong, ping)
}

func TestCryptMatchesStandardCTR(t *testing.T) {
	block, err := aes.NewCipher(make([]byte, 16))
	require.NoError(t, err)
	iv := bytes.Repeat([]byte{0xff}, 16) // the counter wraps all the way
	iv[0] = 1
	src := bytes.Repeat([]byte("abcdefg"), 40)
	for n := 0; n <= len(src); n += 13 {
		want := make([]byte, n)
		cipher.NewCTR(block, iv).XORKeyStream(want, src[:n])
		have := make([]byte, n)
		var s scratch
		s.crypt(block, iv, have, src[:n])
		require.Equal(t, want, have, "%d bytes", n)
	}
}

func TestBothDirections(t *testing.T) {
	s, c, in := setup(t, false)
	d := newDevice(t, s, c)
	require.NoError(t, c.Send([]byte("too early")))
	d.send(t, d.packet(1, 0, []byte("hello")))
	expect(t, in, "hello")

	var stamps []uint32
	for i := range 3 {
		require.NoError(t, c.Send([]byte("reply")))
		b := d.receive(t, time.Second)
		require.NotNil(t, b)
		require.Equal(t, byte(typeAudio), b[0])
		require.Equal(t, byte(flagDown), b[1], "the server's counter blocks are apart from the device's")
		require.Equal(t, d.nonce[4:8], b[4:8])
		require.EqualValues(t, i+1, b[15])
		stamps = append(stamps, uint32(b[8])<<24|uint32(b[9])<<16|uint32(b[10])<<8|uint32(b[11]))
		plain := make([]byte, len(b)-headerSize)
		cipher.NewCTR(d.block, b[:headerSize]).XORKeyStream(plain, b[headerSize:])
		require.Equal(t, "reply", string(plain))
	}
	require.Less(t, stamps[0], stamps[1])
	require.Less(t, stamps[1], stamps[2])
}

func TestReplayForgeryAndGarbage(t *testing.T) {
	s, c, in := setup(t, false)
	d := newDevice(t, s, c)
	first := d.packet(1, 0, []byte("one"))
	d.send(t, first)
	expect(t, in, "one")
	d.send(t, first) // replayed
	silent(t, in)
	d.send(t, d.packet(3, 0, []byte("three"))) // ahead of its turn
	d.send(t, d.packet(2, 0, []byte("two")))
	expect(t, in, "two")
	expect(t, in, "three")
	d.send(t, d.packet(3, 0, []byte("three")))
	silent(t, in)
	d.send(t, d.packet(3+maxStep+1, 0, []byte("far ahead")))
	silent(t, in)
	d.send(t, d.packet(100, 0, []byte("on")))
	expect(t, in, "on")
	d.send(t, d.packet(100-window, 0, []byte("too old")))
	silent(t, in)

	bad := d.packet(101, 0, []byte("x"))
	for name, change := range map[string]func([]byte) []byte{
		"type":     func(b []byte) []byte { b[0] = 9; return b },
		"flags":    func(b []byte) []byte { b[1] = flagDown; return b },
		"length":   func(b []byte) []byte { b[3] = 9; return b },
		"ssrc":     func(b []byte) []byte { b[4] ^= 1; return b },
		"sequence": func(b []byte) []byte { b[12], b[13], b[14], b[15] = 0, 0, 0, 0; return b },
		"short":    func(b []byte) []byte { return b[:7] },
	} {
		d.send(t, change(append([]byte(nil), bad...)))
		t.Log(name)
	}
	silent(t, in)

	c.Close()
	d.send(t, d.packet(102, 0, []byte("closed")))
	silent(t, in)
	require.Zero(t, s.Channels())
}

func TestProbesAndAddressChange(t *testing.T) {
	s, c, in := setup(t, true)
	d := newDevice(t, s, c)
	ping := d.ping(1)
	d.send(t, ping)
	require.Len(t, d.receive(t, time.Second), probeSize)
	old := c.Addr()
	require.True(t, old.IsValid())

	// The device behind a new mapping of its NAT, or somebody else.
	other := newDevice(t, s, c)
	for i := range uint32(10) {
		other.send(t, d.packet(1+i, 0, []byte("moved")))
	}
	for range 10 {
		expect(t, in, "moved")
	}
	require.Equal(t, old, c.Addr(), "audio is heard from there, but aims nothing")
	other.send(t, ping) // replayed
	require.Len(t, other.receive(t, time.Second), probeSize)
	require.Equal(t, old, c.Addr(), "a replayed probe moves nothing")
	forged := d.ping(2)
	forged[20] ^= 1
	other.send(t, forged)
	require.Nil(t, other.receive(t, 100*time.Millisecond), "a forged probe is not answered")
	other.send(t, d.ping(2))
	require.Len(t, other.receive(t, time.Second), probeSize)
	require.NotEqual(t, old, c.Addr())
	d.send(t, ping) // now old
	require.Nil(t, d.receive(t, 100*time.Millisecond))
}

func TestAddressFollowsWithoutProbes(t *testing.T) {
	s, c, in := setup(t, false)
	d := newDevice(t, s, c)
	d.send(t, d.packet(1, 0, []byte("a")))
	expect(t, in, "a")
	old := c.Addr()
	other := newDevice(t, s, c)
	for i := range uint32(followAfter) {
		require.Equal(t, old, c.Addr())
		silent(t, in)
		other.send(t, d.packet(2+i, 0, []byte("b")))
	}
	for range followAfter {
		expect(t, in, "b")
	}
	require.NotEqual(t, old, c.Addr())
}

func TestFloodIsBounded(t *testing.T) {
	_, c, _ := setup(t, false)
	from := netip.MustParseAddrPort("127.0.0.1:9")
	c.heard = from
	now := time.Now()
	taken := 0
	for i := range uint32(5000) {
		if take(c, i+1, from, now) {
			taken++
		}
	}
	require.Equal(t, packetBurst, taken)
}

func TestKeysAreNeverReused(t *testing.T) {
	s, c, _ := setup(t, false)
	seen := map[string]bool{string(c.Key()): true}
	for range 100 {
		n, err := s.Open(ChannelOptions{Deliver: func([]byte, uint32, int) {}})
		require.NoError(t, err)
		require.False(t, seen[string(n.Key())])
		seen[string(n.Key())] = true
		n.Close()
	}
}

func TestCloseLeaksNothing(t *testing.T) {
	before := runtime.NumGoroutine()
	s, err := Listen("127.0.0.1:0", 4)
	require.NoError(t, err)
	require.NoError(t, s.Close())
	_, err = s.Open(ChannelOptions{})
	require.ErrorIs(t, err, ErrClosed)
	// Not require.Eventually, which runs goroutines of its own.
	for end := time.Now().Add(time.Second); runtime.NumGoroutine() > before && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
	require.LessOrEqual(t, runtime.NumGoroutine(), before)
}

func FuzzHeader(f *testing.F) {
	f.Add([]byte{1, 0, 0, 1, 1, 2, 3, 4, 0, 0, 0, 0, 0, 0, 0, 1, 'x'})
	f.Add(append([]byte{2, 0, 0, 16, 1, 2, 3, 4, 0, 0, 0, 0, 0, 0, 0, 1}, make([]byte, 16)...))
	s, err := Listen("127.0.0.1:0", 1)
	require.NoError(f, err)
	f.Cleanup(func() { _ = s.Close() })
	c, err := s.Open(ChannelOptions{Probe: true, Deliver: func([]byte, uint32, int) {}})
	require.NoError(f, err)
	f.Fuzz(func(t *testing.T, b []byte) {
		var work scratch
		if len(b) >= 8 {
			copy(b[4:8], c.Nonce()[4:8]) // reach the channel
		}
		s.handle(b, netip.MustParseAddrPort("127.0.0.1:9"), &work)
	})
}

// One packet of 60 ms of speech through the whole receiving path, without the
// socket.
func BenchmarkReceive(b *testing.B) {
	s, c, _ := setup(b, false)
	c.taker = func([]byte, uint32, int) {}
	d := newDevice(b, s, c)
	packet := d.packet(1, 0, make([]byte, 120))
	from := netip.MustParseAddrPort("127.0.0.1:9")
	var work scratch
	seq := uint32(0)
	b.ReportAllocs()
	for b.Loop() {
		seq++
		c.own.tokens = packetBurst
		packet[12], packet[13], packet[14], packet[15] = byte(seq>>24), byte(seq>>16), byte(seq>>8), byte(seq)
		s.handle(packet, from, &work)
	}
}

func BenchmarkSend(b *testing.B) {
	s, c, _ := setup(b, false)
	d := newDevice(b, s, c)
	c.addr = d.conn.LocalAddr().(*net.UDPAddr).AddrPort()
	c.heard = c.addr
	payload := make([]byte, 120)
	b.ReportAllocs()
	for b.Loop() {
		_ = c.Send(payload)
	}
}

// Datagrams over the loopback, from the socket to the consumer.
func BenchmarkSocket(b *testing.B) {
	s, c, _ := setup(b, false)
	var got atomic.Int64
	c.taker = func([]byte, uint32, int) { got.Add(1) }
	d := newDevice(b, s, c)
	packet := d.packet(1, 0, make([]byte, 120))
	seq, sent := uint32(0), int64(0)
	b.ReportAllocs()
	for b.Loop() {
		seq++
		sent++
		c.mu.Lock()
		c.own.tokens = packetBurst
		c.mu.Unlock()
		packet[12], packet[13], packet[14], packet[15] = byte(seq>>24), byte(seq>>16), byte(seq>>8), byte(seq)
		_, _ = d.conn.Write(packet)
		// Keep the socket buffer from overflowing.
		for wait := 0; sent-got.Load() > 64 && wait < 1000; wait++ {
			runtime.Gosched()
		}
	}
	b.ReportMetric(float64(got.Load())/float64(sent), "delivered")
}
