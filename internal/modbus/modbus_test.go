package modbus_test

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/modbus"
)

func unhex(t *testing.T, s string) []byte {
	b, err := hex.DecodeString(s)
	require.NoError(t, err)
	return b
}

// The frames are the examples of the specification and its usual CRC test vector.
func TestFrames(t *testing.T) {
	require.Equal(t, uint16(0xCDC5), modbus.CRC(unhex(t, "01030000000a")))
	for _, c := range []struct {
		req modbus.Request
		pdu string
	}{
		{modbus.Request{Function: 1, Address: 19, Quantity: 19}, "0100130013"},
		{modbus.Request{Function: 3, Address: 107, Quantity: 3}, "03006b0003"},
		{modbus.Request{Function: 5, Address: 172, Bits: []bool{true}}, "0500acff00"},
		{modbus.Request{Function: 6, Address: 1, Registers: []uint16{3}}, "0600010003"},
		{modbus.Request{Function: 15, Address: 19, Bits: []bool{true, false, true, true, false, false, true, true, true, false}}, "0f0013000a02cd01"},
		{modbus.Request{Function: 16, Address: 1, Registers: []uint16{10, 258}}, "100001000204000a0102"},
	} {
		pdu, err := c.req.PDU()
		require.NoError(t, err)
		require.Equal(t, c.pdu, hex.EncodeToString(pdu))
	}
	require.Equal(t, "01030000000ac5cd", hex.EncodeToString(modbus.RTU{}.Encode(1, unhex(t, "030000000a"))))
}

func TestInvalidRequests(t *testing.T) {
	for _, r := range []modbus.Request{
		{Function: 3},
		{Function: 3, Quantity: 126},
		{Function: 1, Quantity: 2001},
		{Function: 3, Address: 0xffff, Quantity: 2},
		{Function: 6, Registers: []uint16{1, 2}},
		{Function: 16, Registers: make([]uint16, 124)},
		{Function: 7, Quantity: 1},
	} {
		_, err := r.PDU()
		require.ErrorIs(t, err, modbus.ErrRequest, "%+v", r)
	}
}

func TestDecodeResponses(t *testing.T) {
	read := modbus.Request{Function: 3, Address: 0, Quantity: 2}
	frame := modbus.RTU{}.Encode(7, unhex(t, "030400010002"))
	for i := range len(frame) - 1 {
		_, n, err := modbus.RTU{}.Decode(frame[:i], 7, read)
		require.NoError(t, err, i)
		require.Zero(t, n, "incomplete at %d bytes", i)
	}
	pdu, n, err := modbus.RTU{}.Decode(append(frame, 0xaa), 7, read)
	require.NoError(t, err)
	require.Equal(t, len(frame), n)
	out, err := read.Parse(pdu)
	require.NoError(t, err)
	require.Equal(t, []uint16{1, 2}, out.Registers)

	bad := append([]byte{}, frame...)
	bad[4] ^= 1
	_, _, err = modbus.RTU{}.Decode(bad, 7, read)
	require.ErrorIs(t, err, modbus.ErrCRC)
	for _, b := range [][]byte{
		modbus.RTU{}.Encode(8, unhex(t, "030400010002")),
		modbus.RTU{}.Encode(7, unhex(t, "040400010002")),
		modbus.RTU{}.Encode(7, unhex(t, "03020001")), // another length, not waited for
	} {
		_, _, err = modbus.RTU{}.Decode(b, 7, read)
		require.ErrorIs(t, err, modbus.ErrBadResponse)
	}

	exception := modbus.RTU{}.Encode(7, unhex(t, "8302"))
	pdu, n, err = modbus.RTU{}.Decode(exception, 7, read)
	require.NoError(t, err)
	require.Equal(t, 5, n)
	_, err = read.Parse(pdu)
	var e *modbus.ExceptionError
	require.ErrorAs(t, err, &e)
	require.Equal(t, uint8(2), e.Code)

	coils := modbus.Request{Function: 1, Quantity: 10}
	out, err = coils.Parse(unhex(t, "01020502"))
	require.NoError(t, err)
	require.Equal(t, []bool{true, false, true, false, false, false, false, false, false, true}, out.Bits)

	write := modbus.Request{Function: 6, Address: 1, Registers: []uint16{3}}
	_, err = write.Parse(unhex(t, "0600010003"))
	require.NoError(t, err)
	_, err = write.Parse(unhex(t, "0600010004"))
	require.ErrorIs(t, err, modbus.ErrBadResponse)
}

// link is a master and the other end of its line.
func link(t *testing.T, o modbus.Options) (*modbus.Client, net.Conn) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer l.Close()
	a, err := net.Dial("tcp", l.Addr().String())
	require.NoError(t, err)
	b, err := l.Accept()
	require.NoError(t, err)
	t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
	return modbus.NewClient(a, o), b
}

// request reads one read request of the master.
func request(t *testing.T, c net.Conn) {
	_, err := io.ReadFull(c, make([]byte, 8))
	if err != nil {
		t.Error(err)
	}
}

func registers(unit byte, values ...uint16) []byte {
	pdu := []byte{3, byte(2 * len(values))}
	for _, v := range values {
		pdu = binary.BigEndian.AppendUint16(pdu, v)
	}
	return modbus.RTU{}.Encode(unit, pdu)
}

var one = modbus.Request{Function: 3, Address: 0, Quantity: 1}

// A response that comes in pieces, with long pauses, is put together.
func TestSlowPieces(t *testing.T) {
	c, peer := link(t, modbus.Options{Timeout: 2 * time.Second})
	go func() {
		request(t, peer)
		for _, b := range registers(1, 42) {
			time.Sleep(20 * time.Millisecond)
			_, _ = peer.Write([]byte{b})
		}
	}()
	out, err := c.Do(1, one)
	require.NoError(t, err)
	require.Equal(t, []uint16{42}, out.Registers)
}

// lateReply asks twice. The answer to the first request comes after its timeout
// and has the unit, function and length the second one expects.
func lateReply(t *testing.T, quiet time.Duration) (uint16, *counts) {
	seen := &counts{}
	c, peer := link(t, modbus.Options{Timeout: 200 * time.Millisecond, Quiet: quiet, Observer: seen})
	go func() {
		request(t, peer)
		time.Sleep(300 * time.Millisecond)
		_, _ = peer.Write(registers(1, 111))
		request(t, peer)
		time.Sleep(20 * time.Millisecond)
		_, _ = peer.Write(registers(1, 222))
	}()
	_, err := c.Do(1, one)
	require.ErrorIs(t, err, modbus.ErrTimeout)
	out, err := c.Do(1, one)
	require.NoError(t, err)
	return out.Registers[0], seen
}

func TestLateReplyIsDrained(t *testing.T) {
	got, seen := lateReply(t, 300*time.Millisecond)
	require.Equal(t, uint16(222), got)
	require.Equal(t, 7, seen.drained)
	require.Equal(t, 1, seen.timeouts)
}

// The limit of the protocol: without the quiet time the late reply is taken for
// the next one. This shows that the test above tests something.
func TestLateReplyWithoutQuietTimeIsBelieved(t *testing.T) {
	got, _ := lateReply(t, time.Millisecond)
	require.Equal(t, uint16(111), got)
}

type counts struct{ requests, timeouts, crc, bad, drained, exceptions int }

func (c *counts) Request(modbus.Function) { c.requests++ }
func (c *counts) Timeout()                { c.timeouts++ }
func (c *counts) Exception(uint8)         { c.exceptions++ }
func (c *counts) CRCError()               { c.crc++ }
func (c *counts) BadResponse()            { c.bad++ }
func (c *counts) Drained(n int)           { c.drained += n }

// beat is a keep-alive as a link's owner may define one: 0xFF 0x48.
func beat(b []byte) (int, bool) {
	if b[0] != 0xFF {
		return 0, false
	}
	if len(b) < 2 {
		return 0, true
	}
	if b[1] == 0x48 {
		return 2, false
	}
	return 1, false
}

func TestInterjections(t *testing.T) {
	seen := &counts{}
	c, peer := link(t, modbus.Options{Timeout: 2 * time.Second, Interjection: beat, Observer: seen})
	// One whole and one half of a keep-alive while idle.
	_, err := peer.Write([]byte{0xFF, 0x48, 0xFF})
	require.NoError(t, err)
	time.Sleep(20 * time.Millisecond)
	require.NoError(t, c.Idle())
	go func() {
		request(t, peer)
		// The other half, one more, a stray 0xFF and then the response.
		_, _ = peer.Write([]byte{0x48, 0xFF})
		time.Sleep(20 * time.Millisecond)
		_, _ = peer.Write([]byte{0x48, 0xFF})
		_, _ = peer.Write(registers(1, 5))
	}()
	out, err := c.Do(1, one)
	require.NoError(t, err)
	require.Equal(t, []uint16{5}, out.Registers)
	require.Zero(t, seen.drained)
}

func TestFailures(t *testing.T) {
	seen := &counts{}
	c, peer := link(t, modbus.Options{Timeout: time.Second, Quiet: 50 * time.Millisecond, Observer: seen})
	go func() {
		bad := registers(1, 1)
		bad[3]++
		request(t, peer)
		_, _ = peer.Write(bad)
		request(t, peer)
		_, _ = peer.Write(modbus.RTU{}.Encode(1, []byte{0x83, 2}))
		request(t, peer)
		_, _ = peer.Write(registers(9, 1))
		request(t, peer)
		_, _ = peer.Write(registers(1, 3))
	}()
	_, err := c.Do(1, one)
	require.ErrorIs(t, err, modbus.ErrCRC)
	_, err = c.Do(1, one)
	var e *modbus.ExceptionError
	require.ErrorAs(t, err, &e)
	_, err = c.Do(1, one)
	require.ErrorIs(t, err, modbus.ErrBadResponse)
	out, err := c.Do(1, one)
	require.NoError(t, err)
	require.Equal(t, uint16(3), out.Registers[0])
	require.Equal(t, counts{requests: 4, crc: 1, bad: 1, exceptions: 1, drained: seen.drained}, *seen)

	require.NoError(t, peer.Close())
	_, err = c.Do(1, one)
	require.Error(t, err)
	require.NotErrorIs(t, err, modbus.ErrTimeout)
}

func TestNoisyLink(t *testing.T) {
	c, peer := link(t, modbus.Options{Timeout: 50 * time.Millisecond, Quiet: 100 * time.Millisecond, MaxDrain: 300 * time.Millisecond})
	done := make(chan struct{})
	defer close(done)
	go func() {
		request(t, peer)
		for {
			select {
			case <-done:
				return
			case <-time.After(10 * time.Millisecond):
				_, _ = peer.Write([]byte{0x55})
			}
		}
	}()
	_, err := c.Do(1, one)
	require.Error(t, err)
	_, err = c.Do(1, one)
	require.ErrorIs(t, err, modbus.ErrNoisy)
}

func TestFormats(t *testing.T) {
	for _, c := range []struct {
		f     modbus.Format
		regs  []uint16
		value string
	}{
		{modbus.Format{Type: modbus.Uint16}, []uint16{65535}, "65535"},
		{modbus.Format{Type: modbus.Int16}, []uint16{65535}, "-1"},
		{modbus.Format{Type: modbus.Uint16, Scale: 0.1}, []uint16{2301}, "230.1"},
		{modbus.Format{Type: modbus.Int16, Scale: 0.1, Offset: -40}, []uint16{650}, "25"},
		{modbus.Format{Type: modbus.Uint16, ByteOrder: modbus.Little}, []uint16{0x0100}, "1"},
		{modbus.Format{Type: modbus.Uint32}, []uint16{1, 2}, "65538"},
		{modbus.Format{Type: modbus.Uint32, WordOrder: modbus.Little}, []uint16{2, 1}, "65538"},
		{modbus.Format{Type: modbus.Uint32, ByteOrder: modbus.Little}, []uint16{0x0100, 0x0200}, "65538"},
		{modbus.Format{Type: modbus.Uint32, ByteOrder: modbus.Little, WordOrder: modbus.Little}, []uint16{0x0200, 0x0100}, "65538"},
		{modbus.Format{Type: modbus.Int32}, []uint16{0xffff, 0xfffe}, "-2"},
		{modbus.Format{Type: modbus.Uint64}, []uint16{0xffff, 0xffff, 0xffff, 0xffff}, "18446744073709551615"},
		{modbus.Format{Type: modbus.Int64}, []uint16{0x8000, 0, 0, 0}, "-9223372036854775808"},
		{modbus.Format{Type: modbus.Uint64, WordOrder: modbus.Little}, []uint16{4, 3, 2, 1}, "281483566841860"},
		{modbus.Format{Type: modbus.Float32}, []uint16{0x3fc0, 0}, "1.5"},
		{modbus.Format{Type: modbus.Float32}, []uint16{0x4366, 0x199a}, "230.1"},
		{modbus.Format{Type: modbus.Float32, WordOrder: modbus.Little}, []uint16{0x199a, 0x4366}, "230.1"},
		{modbus.Format{Type: modbus.Float64}, []uint16{0x3ff8, 0, 0, 0}, "1.5"},
	} {
		got, err := c.f.Decode(c.regs)
		require.NoError(t, err, "%+v", c.f)
		require.Equal(t, c.value, string(got), "%+v %x", c.f, c.regs)
		back, err := c.f.Encode(got)
		require.NoError(t, err, "%+v", c.f)
		require.Equal(t, c.regs, back, "%+v %s", c.f, got)
	}
	_, err := modbus.Format{Type: modbus.Float32}.Decode([]uint16{0x7fc0, 0})
	require.ErrorIs(t, err, modbus.ErrValue, "NaN")
	_, err = modbus.Format{Type: modbus.Uint32}.Decode([]uint16{1})
	require.ErrorIs(t, err, modbus.ErrValue)
}

func TestEncodeRanges(t *testing.T) {
	for _, c := range []struct {
		f     modbus.Format
		value string
	}{
		{modbus.Format{Type: modbus.Uint16}, "65536"},
		{modbus.Format{Type: modbus.Uint16}, "-1"},
		{modbus.Format{Type: modbus.Int16}, "32768"},
		{modbus.Format{Type: modbus.Int16}, "-32769"},
		{modbus.Format{Type: modbus.Uint16}, "1.5"},
		{modbus.Format{Type: modbus.Uint16, Scale: 0.1}, "1.25"},
		{modbus.Format{Type: modbus.Uint16, Scale: 0.1}, "6553.6"},
		{modbus.Format{Type: modbus.Uint64}, "18446744073709551616"},
		{modbus.Format{Type: modbus.Int64}, "9223372036854775808"},
		{modbus.Format{Type: modbus.Float32}, "1e39"},
		{modbus.Format{Type: modbus.Uint16}, `"5"`},
		{modbus.Format{Type: modbus.Uint16}, "null"},
		{modbus.Format{Type: modbus.Bool}, "1"},
	} {
		_, err := c.f.Encode(json.RawMessage(c.value))
		require.ErrorIs(t, err, modbus.ErrValue, "%+v %s", c.f, c.value)
	}
	got, err := modbus.Format{Type: modbus.Uint16, Scale: 0.1}.Encode(json.RawMessage("230.1"))
	require.NoError(t, err)
	require.Equal(t, []uint16{2301}, got)
}

func TestBits(t *testing.T) {
	f := modbus.Format{Type: modbus.Bool, Bit: 9}
	got, err := f.Decode([]uint16{0x0200})
	require.NoError(t, err)
	require.Equal(t, "true", string(got))
	require.Equal(t, uint16(0x0201), f.SetBit(1, true))
	require.Equal(t, uint16(1), f.SetBit(0x0201, false))
	little := modbus.Format{Type: modbus.Bool, Bit: 9, ByteOrder: modbus.Little}
	got, err = little.Decode([]uint16{0x0002})
	require.NoError(t, err)
	require.Equal(t, "true", string(got))
	require.Equal(t, uint16(0x0002), little.SetBit(0, true))
	for in, want := range map[string]bool{"true": true, "1": true, "false": false, "0": false} {
		v, err := modbus.ParseBool(json.RawMessage(in))
		require.NoError(t, err)
		require.Equal(t, want, v)
	}
	_, err = modbus.ParseBool(json.RawMessage("2"))
	require.ErrorIs(t, err, modbus.ErrValue)
}

func TestPlan(t *testing.T) {
	span := func(f modbus.Function, a, q uint16) modbus.Span {
		return modbus.Span{Function: f, Address: a, Quantity: q}
	}
	blocks := func(l modbus.Limits, spans ...modbus.Span) (out []modbus.Block) { return modbus.Plan(spans, l) }

	require.Equal(t, []modbus.Block{
		{Span: span(3, 0, 4), Members: []int{2, 0, 3}},
		{Span: span(3, 6, 1), Members: []int{1}},
		{Span: span(4, 4, 1), Members: []int{4}},
	}, blocks(modbus.Limits{}, span(3, 1, 1), span(3, 6, 1), span(3, 0, 1), span(3, 2, 2), span(4, 4, 1)))

	// A gap of 2 is bridged when allowed, a wider one never.
	require.Len(t, blocks(modbus.Limits{MaxGap: 2}, span(3, 0, 1), span(3, 3, 1)), 1)
	require.Len(t, blocks(modbus.Limits{MaxGap: 1}, span(3, 0, 1), span(3, 3, 1)), 2)

	// Overlapping, such as bits of one register.
	require.Equal(t, []modbus.Block{{Span: span(3, 5, 1), Members: []int{0, 1}}},
		blocks(modbus.Limits{}, span(3, 5, 1), span(3, 5, 1)))

	// The limits of the protocol and of the instrument; a value is never split.
	var many []modbus.Span
	for i := range uint16(70) {
		many = append(many, span(3, 2*i, 2))
	}
	got := blocks(modbus.Limits{}, many...)
	require.Len(t, got, 2)
	require.Equal(t, uint16(124), got[0].Quantity)
	got = blocks(modbus.Limits{MaxRegisters: 3}, many[:3]...)
	require.Len(t, got, 3)
	bits := blocks(modbus.Limits{}, span(1, 0, 1), span(1, 1999, 1), span(1, 2000, 1))
	require.Len(t, bits, 2, "the gap is not bridged, the neighbours are merged")
	bits = blocks(modbus.Limits{MaxGap: 2000}, span(1, 0, 1), span(1, 1999, 1), span(1, 2000, 1))
	require.Len(t, bits, 2, "2001 bits are more than one request carries")
}
