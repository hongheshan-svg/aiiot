// Package udp carries the audio of conversations over UDP as the MQTT+UDP
// protocol of the xiaozhi-esp32 firmware defines it
// (main/protocols/mqtt_protocol.cc and udp_probe.h in the reference copy).
//
// One packet is a 16 byte header and the Opus packet encrypted with AES-128 in
// CTR mode, with the header as the initial counter block:
//
//	type 1 | flags 1 | payload_len 2 | ssrc 4 | timestamp 4 | sequence 4
//
// CTR has no authentication. Whoever can see the packets of a conversation and
// send packets of their own cannot read the audio, but can drop, delay, alter
// and invent it. See docs/protocol-xiaozhi-mqtt.md.
//
// Server and device share one key. Their counter blocks never meet: the server
// sets the flags byte, which the firmware does not look at on what it
// receives, to flagDown, and gives every packet its own timestamp, so that the
// blocks of two packets differ above the sequence, which is where the counter
// counts.
package udp

import (
	"crypto/cipher"
	"crypto/subtle"
	"encoding/binary"
	"time"
)

const (
	headerSize = 16
	probeSize  = 32

	typeAudio = 0x01
	typePing  = 0x02
	typePong  = 0x03

	// flagDown marks what the server sends.
	flagDown = 0x01

	// maxDatagram is above anything the firmware sends.
	maxDatagram = 2048
	// MaxPayload keeps a datagram within one Ethernet frame.
	MaxPayload = 1400
)

type header struct {
	kind, flags          byte
	length               int
	ssrc, timestamp, seq uint32
}

// parse reads the header of a datagram and checks that the datagram is as long
// as it says.
func parse(b []byte) (header, bool) {
	if len(b) < headerSize {
		return header{}, false
	}
	h := header{
		kind: b[0], flags: b[1], length: int(binary.BigEndian.Uint16(b[2:])),
		ssrc: binary.BigEndian.Uint32(b[4:]), timestamp: binary.BigEndian.Uint32(b[8:]), seq: binary.BigEndian.Uint32(b[12:]),
	}
	switch h.kind {
	case typeAudio:
		return h, h.flags == 0 && h.length > 0 && len(b) == headerSize+h.length && h.seq > 0
	case typePing:
		return h, h.flags == 0 && h.length == 16 && len(b) == probeSize && h.timestamp == 0 && h.seq > 0
	}
	return header{}, false
}

func putHeader(b []byte, h header) {
	b[0], b[1] = h.kind, h.flags
	binary.BigEndian.PutUint16(b[2:], uint16(h.length))
	binary.BigEndian.PutUint32(b[4:], h.ssrc)
	binary.BigEndian.PutUint32(b[8:], h.timestamp)
	binary.BigEndian.PutUint32(b[12:], h.seq)
}

// scratch is the working memory of one goroutine that encrypts, so that no
// packet costs an allocation.
type scratch struct{ counter, stream [16]byte }

// crypt is AES-CTR with iv as the first counter block, a big-endian number.
// dst and src may be the same.
func (s *scratch) crypt(block cipher.Block, iv, dst, src []byte) {
	copy(s.counter[:], iv)
	for len(src) > 0 {
		block.Encrypt(s.stream[:], s.counter[:])
		n := subtle.XORBytes(dst, src, s.stream[:])
		dst, src = dst[n:], src[n:]
		for i := 15; i >= 0; i-- {
			s.counter[i]++
			if s.counter[i] != 0 {
				break
			}
		}
	}
}

// opusPlausible reports whether a packet of n bytes that begins with head may be
// mono Opus of the given duration (RFC 6716, section 3.1). It is no proof, but
// what somebody without the key sends rarely passes.
func opusPlausible(head [2]byte, n int, want time.Duration) bool {
	toc := head[0]
	if n < 1 || toc&0x04 != 0 { // stereo
		return false
	}
	var each time.Duration
	switch config := int(toc >> 3); {
	case config < 12: // SILK
		each = [...]time.Duration{10, 20, 40, 60}[config%4] * time.Millisecond
	case config < 16: // hybrid
		each = [...]time.Duration{10, 20}[config%2] * time.Millisecond
	default: // CELT
		each = [...]time.Duration{2500, 5000, 10000, 20000}[config%4] * time.Microsecond
	}
	frames := 1
	switch toc & 0x03 {
	case 1, 2:
		frames = 2
	case 3:
		if n < 2 {
			return false
		}
		frames = int(head[1] & 0x3f)
	}
	return each*time.Duration(frames) == want
}
