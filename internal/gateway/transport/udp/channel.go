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
	// maxStep is how far a sequence may run ahead at once. A larger jump is
	// taken only when followAfter packets in a row confirm it, so that one
	// forged packet cannot shut out all that follow.
	maxStep = 100
	// packetRate and packetBurst bound the audio of one conversation from the
	// address it is heard from. The firmware sends 17 to 50 packets a second,
	// and the audio of a wake word at once. Audio from any other address has a
	// smaller budget and probes a small one, so that junk with the right SSRC,
	// which is all it takes to be counted, spends only its own kind's. Junk with
	// the forged source address of the device stays possible for somebody on the
	// path, as does junk that spends the budget a probe or a change of address
	// needs.
	packetRate   = 200
	packetBurst  = 400
	strangeRate  = 50
	strangeBurst = 100
	probeRate    = 5
	probeBurst   = 10
	// followAfter is how many newer packets in a row must come from a new
	// address before audio is taken from there, and followInterval how often at
	// most an address moves, whether by audio or by a probe.
	followAfter    = 3
	followInterval = time.Second
)

// ChannelOptions configures a Channel.
type ChannelOptions struct {
	// Probe: the device sends authenticated probes, and only they say where it
	// is sent to.
	Probe bool
	// FrameDuration, if set, is that of the Opus packets the device sends.
	// A packet that does not decrypt to such a one moves nothing.
	FrameDuration time.Duration
	// Deliver takes the audio of an accepted packet, which it owns. It is
	// called from the goroutines that read the socket and must not block.
	Deliver func(payload []byte, timestamp uint32)
}

// Channel is the media lane of one conversation: its key, its SSRC, the address
// of the device and the sequence numbers of both directions.
//
// Where the device is sent to and where its audio is taken from are two things.
// With probes, only a probe that is authenticated and newer than every one
// before says where to send to. Audio is not authenticated: it is taken from
// the address of the first plausible packet or of the last probe, and followAfter
// newer plausible ones in a row from another address move that. Without probes,
// which older firmware does not send, the device is sent to where its audio
// comes from.
type Channel struct {
	server *Server
	ssrc   uint32
	key    [16]byte
	block  cipher.Block
	probe  bool
	frame  time.Duration
	taker  func([]byte, uint32)
	opened time.Time

	mu       sync.Mutex
	closed   bool
	addr     netip.AddrPort // where the device is sent to
	heard    netip.AddrPort // where its audio is taken from
	highest  uint32
	seen     uint64 // bit i: highest-i has been taken
	probed   uint32
	own      budget // of audio from heard
	strange  budget // of audio from elsewhere
	probes   budget
	other    netip.AddrPort // where packets come from that do not count yet
	otherSeq uint32         // the last of them
	others   int
	held     []packet  // the last of them, to be delivered if they come to count
	followed time.Time // when audio last moved heard
	aimed    time.Time // when a probe last moved addr
	mac      hash.Hash
	sum      []byte

	send    sync.Mutex
	txSeq   uint32
	txStamp uint32
	out     []byte
	tx      scratch
}

func newChannel(s *Server, ssrc uint32, o ChannelOptions) (*Channel, error) {
	c := &Channel{server: s, ssrc: ssrc, probe: o.Probe, frame: o.FrameDuration, taker: o.Deliver, opened: time.Now()}
	c.own = newBudget(packetRate, packetBurst, c.opened)
	c.strange = newBudget(strangeRate, strangeBurst, c.opened)
	c.probes = newBudget(probeRate, probeBurst, c.opened)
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

// budget is a token bucket of packets.
type budget struct {
	rate, burst, tokens float64
	refilled            time.Time
}

func newBudget(rate, burst float64, now time.Time) budget {
	return budget{rate: rate, burst: burst, tokens: burst, refilled: now}
}

// allow takes one packet from the budget.
func (b *budget) allow(now time.Time) bool {
	b.tokens = min(b.tokens+now.Sub(b.refilled).Seconds()*b.rate, b.burst)
	b.refilled = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// packet is an audio packet that waits for others to confirm it.
type packet struct {
	seq, timestamp uint32
	payload        []byte
}

// accept decides about an audio packet from from and records it. open decrypts
// it, or returns nil if that is no audio; it is called only for a packet that
// would move something, and what it returned is handed back. Packets that waited
// for this one are returned in before and go first.
func (c *Channel) accept(h header, from netip.AddrPort, now time.Time, open func() []byte) (before []packet, payload []byte, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, nil, false
	}
	share := &c.own
	if from != c.heard {
		share = &c.strange
	}
	if !share.allow(now) {
		return nil, nil, false
	}
	newest := h.seq > c.highest
	if from != c.heard || newest && h.seq-c.highest > maxStep {
		if payload = open(); payload == nil {
			if from == c.other {
				c.forget() // not in a row
			}
			return nil, nil, false
		}
		if c.heard.IsValid() || h.seq > maxStep {
			before, ok = c.confirm(packet{h.seq, h.timestamp, payload}, from, now)
			return before, payload, ok
		}
	}
	if newest {
		c.seen = c.seen<<min(h.seq-c.highest, 64) | 1
		c.highest = h.seq
	} else {
		behind := c.highest - h.seq
		if behind >= window || c.seen&(1<<behind) != 0 {
			return nil, nil, false
		}
		c.seen |= 1 << behind
	}
	c.hear(from)
	return nil, payload, true
}

// confirm counts a packet that is from another address or far ahead, and takes
// it once enough in a row agree. c.mu is held.
func (c *Channel) confirm(p packet, from netip.AddrPort, now time.Time) ([]packet, bool) {
	if p.seq <= c.highest {
		return nil, false
	}
	if from != c.other || p.seq <= c.otherSeq || p.seq-c.otherSeq > maxStep {
		c.other = from
		c.forget()
	}
	c.otherSeq = p.seq
	c.others++
	moves := c.heard.IsValid() && from != c.heard
	if c.others < followAfter || moves && now.Sub(c.followed) < followInterval {
		if len(c.held) == followAfter-1 {
			c.held = c.held[1:]
		}
		c.held = append(c.held, p)
		return nil, false
	}
	if moves {
		c.followed = now
	}
	before := c.held
	c.seen = c.seen<<min(p.seq-c.highest, 64) | 1
	c.highest = p.seq
	for _, q := range before {
		if behind := p.seq - q.seq; behind < 64 {
			c.seen |= 1 << behind
		}
	}
	c.hear(from)
	return before, true
}

// hear takes audio from from from now on. c.mu is held.
func (c *Channel) hear(from netip.AddrPort) {
	c.heard = from
	if !c.probe {
		c.addr = from
	}
	c.forget()
}

// forget drops what waits to be confirmed. c.mu is held.
func (c *Channel) forget() { c.others, c.held = 0, nil }

// answer checks a PING and, if it is genuine, builds the PONG in place.
func (c *Channel) answer(b []byte, h header, from netip.AddrPort, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || !c.probe || !c.probes.allow(now) || h.seq < c.probed || !hmac.Equal(b[headerSize:probeSize], c.tag(b[:headerSize])) {
		return false
	}
	// A repetition is answered, because the answer may have been lost, but
	// does not move anything: somebody else may have sent it.
	if h.seq > c.probed {
		c.probed = h.seq
		// The protocol has no way for the device to prove that it receives where
		// it claims to be, so how often the audio can be aimed elsewhere is
		// limited.
		switch {
		case !c.addr.IsValid():
			c.addr = from
		case from != c.addr && now.Sub(c.aimed) >= followInterval:
			c.addr, c.aimed = from, now
		}
		c.heard = from
		c.forget()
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
