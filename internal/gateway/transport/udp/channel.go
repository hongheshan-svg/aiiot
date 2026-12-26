package udp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"hash"
	"math"
	"net/netip"
	"sync"
	"time"
)

const (
	// window is how far behind the newest packet one may arrive and still be
	// taken, once.
	window = 32
	// maxJump bounds how far a sequence may run ahead, so that one forged
	// packet cannot shut out all that follow.
	maxJump = 1000
	// packetRate and packetBurst bound what one conversation may send. The
	// firmware sends 17 to 50 packets a second, and the audio of a wake word at
	// once.
	packetRate  = 200
	packetBurst = 400
	// followAfter is how many newer packets in a row must come from a new
	// address before a device without probes is followed there, and
	// followInterval how often at most.
	followAfter    = 3
	followInterval = time.Second
)

// ChannelOptions configures a Channel.
type ChannelOptions struct {
	// Probe: the device sends authenticated probes, and only they move the
	// address it is sent to once that is known.
	Probe bool
	// Deliver takes the audio of an accepted packet, which it owns. It is
	// called from the goroutines that read the socket and must not block.
	Deliver func(payload []byte, timestamp uint32)
}

// Channel is the media lane of one conversation: its key, its SSRC, the address
// of the device and the sequence numbers of both directions.
//
// The address of the device is where the first accepted packet came from.
// Afterwards, with probes, only a probe that is authenticated and newer than
// every one before moves it: a replayed or forged packet cannot redirect the
// audio. Without probes, which older firmware does not send, followAfter newer
// packets in a row from another address do.
type Channel struct {
	server *Server
	ssrc   uint32
	key    [16]byte
	block  cipher.Block
	probe  bool
	taker  func([]byte, uint32)
	opened time.Time

	mu       sync.Mutex
	closed   bool
	addr     netip.AddrPort
	highest  uint32
	seen     uint64 // bit i: highest-i has been taken
	probed   uint32
	tokens   float64
	refilled time.Time
	other    netip.AddrPort // a candidate to follow
	others   int
	followed time.Time
	mac      hash.Hash
	sum      []byte

	send    sync.Mutex
	txSeq   uint32
	txStamp uint32
	out     []byte
	tx      scratch
}

func newChannel(s *Server, ssrc uint32, o ChannelOptions) (*Channel, error) {
	c := &Channel{server: s, ssrc: ssrc, probe: o.Probe, taker: o.Deliver, opened: time.Now(), tokens: packetBurst}
	c.refilled = c.opened
	if _, err := rand.Read(c.key[:]); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(c.key[:])
	if err != nil {
		return nil, err
	}
	c.block = block
	c.mac = hmac.New(sha256.New, c.key[:])
	c.sum = make([]byte, 0, sha256.Size)
	return c, nil
}

// Key returns the AES key of the conversation.
func (c *Channel) Key() []byte { return append([]byte(nil), c.key[:]...) }

// Nonce returns the header template the device builds its packets from.
func (c *Channel) Nonce() []byte {
	b := make([]byte, headerSize)
	b[0] = typeAudio
	binary.BigEndian.PutUint32(b[4:], c.ssrc)
	return b
}

// Addr returns where the device is sent to; invalid while nothing has arrived.
func (c *Channel) Addr() netip.AddrPort {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.addr
}

// Close ends the channel. Nothing is accepted or sent afterwards.
func (c *Channel) Close() {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	c.server.remove(c)
}

// Send encrypts payload and sends it to the device. Without a known address,
// on a closed channel, or once the sequence is used up, it does nothing.
func (c *Channel) Send(payload []byte) error {
	if len(payload) == 0 || len(payload) > MaxPayload {
		return errPayload
	}
	c.mu.Lock()
	addr, closed := c.addr, c.closed
	c.mu.Unlock()
	if closed || !addr.IsValid() {
		return nil
	}
	c.send.Lock()
	defer c.send.Unlock()
	if c.txSeq == math.MaxUint32 {
		return nil
	}
	c.txSeq++
	// Milliseconds since the channel opened, but never the same twice.
	c.txStamp = max(c.txStamp+1, uint32(time.Since(c.opened)/time.Millisecond))
	if cap(c.out) < headerSize+len(payload) {
		c.out = make([]byte, headerSize+len(payload), headerSize+max(len(payload), 256))
	}
	b := c.out[:headerSize+len(payload)]
	putHeader(b, header{kind: typeAudio, flags: flagDown, length: len(payload), ssrc: c.ssrc, timestamp: c.txStamp, seq: c.txSeq})
	c.tx.crypt(c.block, b[:headerSize], b[headerSize:], payload)
	return c.server.write(b, addr)
}

// allow takes one packet from the budget. c.mu is held.
func (c *Channel) allow(now time.Time) bool {
	c.tokens = min(c.tokens+now.Sub(c.refilled).Seconds()*packetRate, packetBurst)
	c.refilled = now
	if c.tokens < 1 {
		return false
	}
	c.tokens--
	return true
}

// accept decides about an audio packet from from and records it.
func (c *Channel) accept(h header, from netip.AddrPort, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || !c.allow(now) {
		return false
	}
	newest := h.seq > c.highest
	if newest {
		if h.seq-c.highest > maxJump {
			return false
		}
		c.seen = c.seen<<min(h.seq-c.highest, 64) | 1
		c.highest = h.seq
	} else {
		behind := c.highest - h.seq
		if behind >= window || c.seen&(1<<behind) != 0 {
			return false
		}
		c.seen |= 1 << behind
	}
	switch {
	case !c.addr.IsValid():
		c.addr = from
	case from == c.addr:
		c.others = 0
	case !c.probe && newest:
		if from != c.other {
			c.other, c.others = from, 0
		}
		if c.others++; c.others >= followAfter && now.Sub(c.followed) >= followInterval {
			c.addr, c.followed, c.others = from, now, 0
		}
	}
	return true
}

// answer checks a PING and, if it is genuine, builds the PONG in place.
func (c *Channel) answer(b []byte, h header, from netip.AddrPort, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || !c.probe || !c.allow(now) || h.seq < c.probed || !hmac.Equal(b[headerSize:probeSize], c.tag(b[:headerSize])) {
		return false
	}
	// A repetition is answered, because the answer may have been lost, but
	// does not move anything: somebody else may have sent it.
	if h.seq > c.probed {
		c.probed, c.addr, c.others = h.seq, from, 0
	}
	b[0] = typePong
	copy(b[headerSize:probeSize], c.tag(b[:headerSize]))
	return true
}

// tag is the authentication tag of a probe header. c.mu is held.
func (c *Channel) tag(head []byte) []byte {
	c.mac.Reset()
	c.mac.Write(head)
	c.sum = c.mac.Sum(c.sum[:0])
	return c.sum[:16]
}
