package udp

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

var (
	errPayload = errors.New("udp: payload is empty or too large")
	// ErrClosed is returned by Open after Close.
	ErrClosed = errors.New("udp: server closed")
)

// socketBuffer is asked of the kernel in both directions; it may give less.
const socketBuffer = 4 << 20

// Stats counts datagrams.
type Stats struct {
	Received, Rejected, Probes uint64
}

// Server is the one UDP socket of a node, shared by all conversations and read
// by one goroutine.
type Server struct {
	conn *net.UDPConn
	wg   sync.WaitGroup

	mu       sync.RWMutex
	channels map[uint32]*Channel
	closed   bool

	received, rejected, probes atomic.Uint64
}

// Listen opens the socket and begins to read. readers of 0 means one, which is
// what keeps the packets of a conversation in the order the network brought
// them: several take turns at the socket anyway, gain little, since taking a
// packet costs far less than receiving it, and overtake each other.
func Listen(address string, readers int) (*Server, error) {
	addr, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		return nil, fmt.Errorf("udp: %w", err)
	}
	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		return nil, fmt.Errorf("udp: %w", err)
	}
	_ = conn.SetReadBuffer(socketBuffer)
	_ = conn.SetWriteBuffer(socketBuffer)
	if readers <= 0 {
		readers = 1
	}
	s := &Server{conn: conn, channels: map[uint32]*Channel{}}
	for range readers {
		s.wg.Go(s.read)
	}
	return s, nil
}

// Port returns the port listened on.
func (s *Server) Port() int { return s.conn.LocalAddr().(*net.UDPAddr).Port }

// Stats returns the counts so far.
func (s *Server) Stats() Stats {
	return Stats{Received: s.received.Load(), Rejected: s.rejected.Load(), Probes: s.probes.Load()}
}

// Open opens the channel of a new conversation, with a key of its own and an
// SSRC that no other open one has.
func (s *Server) Open(o ChannelOptions) (*Channel, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, ErrClosed
	}
	var b [4]byte
	for {
		if _, err := rand.Read(b[:]); err != nil {
			return nil, fmt.Errorf("udp: %w", err)
		}
		ssrc := binary.BigEndian.Uint32(b[:])
		if _, taken := s.channels[ssrc]; taken {
			continue
		}
		c, err := newChannel(s, ssrc, o)
		if err != nil {
			return nil, fmt.Errorf("udp: %w", err)
		}
		s.channels[ssrc] = c
		return c, nil
	}
}

// Channels returns how many are open.
func (s *Server) Channels() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.channels)
}

func (s *Server) remove(c *Channel) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.channels[c.ssrc] == c {
		delete(s.channels, c.ssrc)
	}
}

// Close closes the socket and waits for the readers.
func (s *Server) Close() error {
	s.mu.Lock()
	closed := s.closed
	s.closed = true
	s.mu.Unlock()
	if closed {
		return nil
	}
	err := s.conn.Close()
	s.wg.Wait()
	return err
}

func (s *Server) write(b []byte, to netip.AddrPort) error {
	_, err := s.conn.WriteToUDPAddrPort(b, to)
	return err
}

func (s *Server) read() {
	buf := make([]byte, maxDatagram)
	var work scratch
	for {
		n, from, err := s.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(time.Millisecond) // such as an ICMP error of an earlier send
			continue
		}
		s.handle(buf[:n], from, &work)
	}
}

// handle takes one datagram. It answers only an authenticated probe, with as
// many bytes as came, so it cannot be made to amplify.
func (s *Server) handle(b []byte, from netip.AddrPort, work *scratch) {
	s.received.Add(1)
	h, ok := parse(b)
	if !ok {
		s.rejected.Add(1)
		return
	}
	s.mu.RLock()
	c := s.channels[h.ssrc]
	s.mu.RUnlock()
	if c == nil {
		s.rejected.Add(1)
		return
	}
	now := time.Now()
	if h.kind == typePing {
		if !c.answer(b, h, from, now) {
			s.rejected.Add(1)
			return
		}
		s.probes.Add(1)
		_ = s.write(b, from)
		return
	}
	decrypt := func() []byte {
		payload := make([]byte, h.length)
		work.crypt(c.block, b[:headerSize], payload, b[headerSize:])
		return payload
	}
	ready, payload, ok := c.accept(h, from, now, func() []byte {
		payload := decrypt()
		var head [2]byte
		copy(head[:], payload)
		if c.frame > 0 && !opusPlausible(head, h.length, c.frame) {
			return nil
		}
		return payload
	})
	if !ok {
		s.rejected.Add(1)
		return
	}
	if ready != nil {
		c.deliverRow(ready)
		return
	}
	if payload == nil {
		payload = decrypt()
	}
	c.deliver(packet{h.seq, h.timestamp, payload})
}
