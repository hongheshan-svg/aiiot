// Package mqtt is the transport of devices that hold an MQTT connection for
// control and open a UDP channel for the audio of each conversation, as the
// xiaozhi-esp32 firmware does (main/protocols/mqtt_protocol.cc in the
// reference copy).
//
// The broker is embedded and serves no other purpose than to end the MQTT
// connections of this node: there is no routing between clients. What a device
// publishes on its own topic goes to its session, and what the session sends is
// written to the device's connection, which needs no subscription: the firmware
// makes none. The message bus carries everything between nodes, as for the
// other transports.
package mqtt

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	mochi "github.com/mochi-mqtt/server/v2"

	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/udp"
)

// UpTopic is where the device with this client id publishes, and the only topic
// it may publish on.
func UpTopic(clientID string) string { return "devices/" + clientID + "/up" }

// DownTopic is what the server's messages to the device are published on.
func DownTopic(clientID string) string { return "devices/" + clientID + "/down" }

// Handshake headers that the server sets from the CONNECT packet. The password
// is in Authorization as a bearer token, so that it is treated as a credential.
const (
	HeaderClientID = "Mqtt-Client-Id"
	HeaderUsername = "Mqtt-Username"
)

// Listener is one address the server accepts connections on.
type Listener struct {
	Address string
	// TLS makes the listener one for MQTT over TLS, and its connections count
	// as encrypted.
	TLS *tls.Config
}

// Options configures a Server. All limits must be positive.
type Options struct {
	Listeners []Listener
	Acceptor  transport.Acceptor
	// Media carries the audio. Without one no media lane can be opened.
	Media *udp.Server
	// MediaHost is the host devices are told to send their audio to; empty
	// means the address their MQTT connection reached.
	MediaHost string
	// MediaPort is the port they are told; 0 means the one Media listens on.
	MediaPort int
	// TrustedProxies are the balancers whose PROXY protocol header, which they
	// must then send, says where a connection comes from.
	TrustedProxies []netip.Prefix
	// MaxPerSource limits the connections from one address, MaxOpening those
	// that have not yet proven who they are.
	MaxPerSource, MaxOpening int
	// HandshakeTimeout is for everything up to the accepted CONNECT.
	HandshakeTimeout time.Duration
	// MaxMessageBytes limits one packet.
	MaxMessageBytes int
	// MessageRate and ByteRate limit what one device may send in a second; a
	// burst of four seconds of it is let through. 0 means 50 and 128 KiB.
	MessageRate, ByteRate int
	// MediaDelay keeps audio and control messages apart, which travel
	// separately: the first audio waits that long after a message, so that a
	// device has been told to play before it gets something to play, and a
	// message waits that long after audio, so that the end of the playing does
	// not overtake it. 0 means 40 ms, negative none.
	MediaDelay time.Duration
	Log        *slog.Logger
}

const (
	// maxKeepalive bounds how long a silent connection lives. The firmware asks
	// for 240 seconds.
	maxKeepalive = 600
	// ConnectTimeout is how long a connection has to send its CONNECT, a TLS
	// handshake included; no more than HandshakeTimeout.
	ConnectTimeout = 5 * time.Second
	// maxPasswordBytes is far above a credential.
	maxPasswordBytes = 1024
)

// Server is the broker of one node.
type Server struct {
	o      Options
	broker *mochi.Server
	log    *slog.Logger

	mu        sync.Mutex
	listeners []net.Listener
	opening   []*login // those that have not logged in yet, oldest first
	sources   map[netip.Addr]int
	conns     map[net.Conn]bool // true once a session serves it
	stopped   bool
	empty     chan struct{} // closed when stopped and no connection is left
	accept    sync.WaitGroup
	serving   sync.WaitGroup
}

// New returns a Server that does not listen yet.
func New(o Options) (*Server, error) {
	if o.Acceptor == nil || o.MaxPerSource <= 0 || o.MaxOpening <= 0 || o.HandshakeTimeout <= 0 || o.MaxMessageBytes <= 0 {
		return nil, errors.New("mqtt: an acceptor and positive limits are required")
	}
	if o.MessageRate <= 0 {
		o.MessageRate = 50
	}
	if o.ByteRate <= 0 {
		o.ByteRate = 128 << 10
	}
	if o.MediaDelay == 0 {
		o.MediaDelay = 40 * time.Millisecond
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	c := mochi.NewDefaultServerCapabilities()
	// Nothing is queued in the broker, stored or passed on.
	c.MaximumClientWritesPending = 4
	c.MaximumSessionExpiryInterval = 0
	c.MaximumPacketSize = uint32(o.MaxMessageBytes)
	c.ReceiveMaximum, c.MaximumInflight = 16, 16
	c.TopicAliasMaximum = 0
	c.MaximumQos, c.RetainAvailable = 1, 0
	c.WildcardSubAvailable, c.SharedSubAvailable, c.SubIDAvailable = 0, 0, 0
	s := &Server{o: o, log: o.Log, sources: map[netip.Addr]int{}, conns: map[net.Conn]bool{}, empty: make(chan struct{})}
	s.broker = mochi.New(&mochi.Options{
		Capabilities:            c,
		ClientNetReadBufferSize: 512, ClientNetWriteBufferSize: 512,
		// The broker logs whole packets, which hold credentials and what
		// people said.
		Logger: slog.New(slog.DiscardHandler),
	})
	if err := s.broker.AddHook(&hook{s: s}, nil); err != nil {
		return nil, fmt.Errorf("mqtt: %w", err)
	}
	return s, nil
}

// Start listens and begins to accept.
func (s *Server) Start(context.Context) error {
	for _, l := range s.o.Listeners {
		nl, err := net.Listen("tcp", l.Address)
		if err != nil {
			s.close()
			return fmt.Errorf("mqtt: %w", err)
		}
		s.mu.Lock()
		s.listeners = append(s.listeners, nl)
		s.mu.Unlock()
		s.log.Info("listening for MQTT devices", "address", nl.Addr().String(), "tls", l.TLS != nil)
		s.accept.Go(func() { s.serve(nl, l.TLS) })
	}
	return nil
}

// Addr returns the address of the i-th listener, once started.
func (s *Server) Addr(i int) net.Addr {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.listeners[i].Addr()
}

func (s *Server) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.listeners {
		_ = l.Close()
	}
}

// Stop accepts no more connections and closes those that have not proven who
// they are. The others are closed by their sessions; see Wait.
func (s *Server) Stop(context.Context) error {
	s.close()
	s.accept.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return nil
	}
	s.stopped = true
	for c, served := range s.conns {
		if !served {
			_ = c.Close()
		}
	}
	if len(s.conns) == 0 {
		s.finish()
	}
	return nil
}

// finish releases what is shared by the connections, after the last one.
func (s *Server) finish() {
	close(s.empty)
	_ = s.broker.Close()
	if s.o.Media != nil {
		go func() { _ = s.o.Media.Close() }()
	}
}

// Wait returns when the server is stopped and every connection is gone.
func (s *Server) Wait(ctx context.Context) error {
	select {
	case <-s.empty:
		s.serving.Wait()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) serve(l net.Listener, secure *tls.Config) {
	for {
		c, err := l.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			s.log.Warn("could not accept a connection", "error", err)
			time.Sleep(50 * time.Millisecond)
			continue
		}
		s.mu.Lock()
		// Full: whoever has said nothing for longest makes room.
		if s.stopped || len(s.opening) >= s.o.MaxOpening && !s.evict(netip.Addr{}) {
			s.mu.Unlock()
			_ = c.Close()
			continue
		}
		l := &login{Conn: c}
		s.opening = append(s.opening, l)
		s.conns[c] = false
		s.serving.Go(func() { s.handle(l, secure) })
		s.mu.Unlock()
	}
}

// login is a connection until it has logged in.
type login struct {
	net.Conn
	source netip.Addr // once known
	// connected: it has sent a whole CONNECT. Fewer bytes than that cost
	// nothing to send, and protect nothing.
	connected atomic.Bool
}

// evict closes the oldest connection that is logging in and has not sent its
// CONNECT, of that source if it is valid. s.mu is held.
func (s *Server) evict(source netip.Addr) bool {
	for i, l := range s.opening {
		if !l.connected.Load() && (!source.IsValid() || l.source == source) {
			s.opening = slices.Delete(s.opening, i, i+1)
			_ = l.Conn.Close()
			return true
		}
	}
	return false
}

// claim gives a login its source and reports whether that source has a place
// left: its share of the logins is an eighth. s.mu is held.
func (s *Server) claim(l *login, source netip.Addr) bool {
	share, n := max(s.o.MaxOpening/8, 1), 0
	for _, o := range s.opening {
		if o.source == source {
			n++
		}
	}
	if n >= share && !s.evict(source) {
		return false
	}
	l.source = source
	return true
}

// sourceOf is what the limits count an address as: an IPv6 one as its /64, which
// one holder has at will.
func sourceOf(a netip.Addr) netip.Addr {
	a = a.Unmap()
	if a.Is6() {
		p, _ := a.Prefix(64)
		return p.Addr()
	}
	return a
}

// conn is a connection as the broker sees it.
type conn struct {
	net.Conn
	raw       net.Conn // under TLS
	remote    net.Addr
	encrypted bool
	opened    func() // once, when the device has proven who it is
	login     *login
	// client is set when it has, and then touched only by the goroutine that
	// reads the connection.
	client *client
}

func (c *conn) RemoteAddr() net.Addr { return c.remote }

func (s *Server) handle(l *login, secure *tls.Config) {
	raw := l.Conn
	var source netip.Addr
	var opening sync.Once
	opened := func() {
		opening.Do(func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if i := slices.Index(s.opening, l); i >= 0 {
				s.opening = slices.Delete(s.opening, i, i+1)
			}
		})
	}
	defer func() {
		opened()
		_ = raw.Close()
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.conns, raw)
		if source.IsValid() {
			if s.sources[source]--; s.sources[source] == 0 {
				delete(s.sources, source)
			}
		}
		if s.stopped && len(s.conns) == 0 {
			select {
			case <-s.empty:
			default:
				s.finish()
			}
		}
	}()
	_ = raw.SetDeadline(time.Now().Add(min(ConnectTimeout, s.o.HandshakeTimeout)))
	remote := raw.RemoteAddr()
	peer := addrOf(remote)
	if slices.ContainsFunc(s.o.TrustedProxies, func(p netip.Prefix) bool { return p.Contains(peer) }) {
		from, err := transport.ReadProxyHeader(raw)
		if err != nil {
			s.log.Debug("no PROXY header from a trusted proxy", "remote", remote.String(), "error", err)
			return
		}
		if from.IsValid() {
			remote, peer = net.TCPAddrFromAddrPort(from), from.Addr()
		}
	}
	peer = sourceOf(peer)
	s.mu.Lock()
	full := s.sources[peer] >= s.o.MaxPerSource || !s.claim(l, peer)
	if !full {
		source = peer
		s.sources[peer]++
	}
	s.mu.Unlock()
	if full {
		s.log.Debug("too many connections from one address", "remote", remote.String())
		return
	}
	c := &conn{Conn: l, raw: raw, remote: remote, opened: opened, login: l}
	if secure != nil {
		c.Conn, c.encrypted = tls.Server(l, secure), true
	}
	err := s.broker.EstablishConnection("tcp", c)
	if c.client != nil && c.client.link == nil { // accepted, never served
		c.client.ticket.Cancel()
	}
	if err != nil && !errors.Is(err, io.EOF) {
		s.log.Debug("MQTT connection ended", "remote", remote.String(), "error", err)
	}
}

func addrOf(a net.Addr) netip.Addr {
	ap, err := netip.ParseAddrPort(a.String())
	if err != nil {
		return netip.Addr{}
	}
	return ap.Addr().Unmap()
}
