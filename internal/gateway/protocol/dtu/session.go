package dtu

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/modbus"
)

const (
	// maxBuffered bounds what waits for the poller; the oldest is dropped.
	maxBuffered = 4096
	// maxWrites is how many property sets may wait for the bus.
	maxWrites = 32
)

type session struct {
	c      *transport.Conn
	lang   string
	cancel context.CancelFunc
	bus    *stream
	msgs   chan core.Message // from the poller
	writes chan write
	gone   chan struct{} // closed when the connection has ended
	err    error         // why, set before gone is closed

	upgradable bool   // the DTU takes upgrades
	lastReport string // used by the poller
}

type write struct {
	set core.PropertySet
	at  time.Time
}

var _ protocol.Session = (*session)(nil)

// Open implements protocol.Adapter: the proof was checked before, so what is
// left is to accept, and to start polling the bus.
func (a *adapter) Open(ctx context.Context, c *transport.Conn, p protocol.Peer) (protocol.Session, error) {
	h := helloFromHeader(c.Handshake().Header)
	key, err := device.SerialKey(a.masterKey, p.Device.ProductKey, p.Device.DeviceKey)
	if err != nil {
		return nil, err
	}
	now := a.now().Unix()
	accept := answer{
		Version: wireVersion, OK: true, Time: now, HeartbeatS: int(a.cfg.Heartbeat / time.Second),
		Proof: acceptProof(key, h.Nonce, now),
	}
	// Queued before the poller starts, so it is the first thing the DTU reads.
	if err := c.Send(transport.Frame{Lane: transport.Control, Data: accept.line()}); err != nil {
		return nil, err
	}
	log := a.log.With("connection", c.ID(), "device", p.Device)
	a.showHello(p.Device, h)

	link := defaultLink
	t, err := parseProduct(p.Product.ProtocolConfig)
	if err == nil {
		var own configJSON
		if own, err = decode(p.ProtocolConfig); err == nil {
			link, err = linkOf(t, own.Link)
		}
	}
	if err != nil { // stored past the validation
		log.Warn("unusable protocol configuration, using the default link settings", "error", err)
		link = defaultLink
	}

	ctx, cancel := context.WithCancel(ctx)
	if a.upgrades != nil && h.Firmware != "" {
		// Before the session offers anything: what was offered is settled.
		err := a.upgrades.Connected(ctx, p.Device.DeviceID,
			firmware.Seen{Version: h.Firmware, Board: h.Board, Components: h.Components})
		if err != nil {
			log.Warn("could not record the firmware version", "error", err)
		}
	}
	s := &session{
		upgradable: h.Upgrade == 1 && h.Firmware != "",
		c:          c, lang: p.Device.Language, cancel: cancel,
		msgs: make(chan core.Message, 16), writes: make(chan write, maxWrites), gone: make(chan struct{}),
	}
	s.bus = newStream(func(b []byte) error {
		return c.Send(transport.Frame{Lane: transport.Control, Data: b})
	}, a.metrics.Drained)
	poll := &poller{
		a: a, s: s, gateway: p.Device.DeviceID, log: log, link: link, meters: map[string]*meter{},
		client: modbus.NewClient(s.bus, modbus.Options{
			Timeout: link.responseTimeout, Quiet: link.quietTime, Gap: link.requestGap,
			MaxDrain: max(10*time.Second, 3*link.quietTime), Interjection: s.interjection(ctx), Observer: a.metrics,
		}),
	}
	go s.receive()
	go poll.run(ctx)
	return s, nil
}

// receive feeds the bytes of the connection to the poller.
func (s *session) receive() {
	for {
		f, err := s.c.Recv()
		if err != nil {
			s.err = err
			s.cancel() // first: the poller must not take this for a fault of its own
			s.bus.close()
			close(s.gone)
			return
		}
		s.bus.push(f.Data)
	}
}

// Media implements protocol.Session.
func (s *session) Media() (core.MediaParams, bool) { return core.MediaParams{}, false }

// Language implements protocol.Session.
func (s *session) Language() string { return s.lang }

// Recv implements protocol.Session.
func (s *session) Recv() (core.Message, error) {
	select {
	case m := <-s.msgs:
		return m, nil
	case <-s.gone:
		return nil, s.err
	}
}

// Send implements protocol.Session. Properties of the meters can be written,
// with the answer through Recv, and the DTU can be told to upgrade.
func (s *session) Send(m core.Message) error {
	if u, ok := m.(core.FirmwareUpgrade); ok {
		return s.sendUpgrade(u)
	}
	set, ok := m.(core.PropertySet)
	if !ok {
		return core.ErrUnsupported
	}
	values := make(map[string]json.RawMessage, len(set.Values))
	for k, v := range set.Values {
		values[k] = v
	}
	set.Values = values
	select {
	case s.writes <- write{set: set, at: time.Now()}:
		return nil
	default:
		return errBusy
	}
}

// Close implements protocol.Session.
func (s *session) Close(reason core.CloseReason) {
	s.cancel()
	s.c.Close(reason)
}

// stream is the RS-485 bus as the Modbus client sees it. It is read by one
// goroutine, the poller's.
type stream struct {
	send    func([]byte) error
	dropped func(int)
	// notify has a token when there is something new.
	notify chan struct{}

	mu       sync.Mutex
	buf      []byte
	closed   bool
	deadline time.Time
}

var _ modbus.Port = (*stream)(nil)

func newStream(send func([]byte) error, dropped func(int)) *stream {
	return &stream{send: send, dropped: dropped, notify: make(chan struct{}, 1)}
}

func (s *stream) signal() {
	select {
	case s.notify <- struct{}{}:
	default:
	}
}

// push never blocks: a bus nobody listens to must not stop the connection from
// being read, which would hide that it has ended.
func (s *stream) push(b []byte) {
	s.mu.Lock()
	s.buf = append(s.buf, b...)
	over := len(s.buf) - maxBuffered
	if over > 0 {
		s.buf = s.buf[over:]
	}
	s.mu.Unlock()
	if over > 0 {
		s.dropped(over)
	}
	s.signal()
}

func (s *stream) close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.signal()
}

func (s *stream) SetReadDeadline(t time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deadline = t
	return nil
}

// Read returns what has arrived, also when the deadline has passed.
func (s *stream) Read(p []byte) (int, error) {
	for {
		s.mu.Lock()
		if len(s.buf) > 0 {
			n := copy(p, s.buf)
			s.buf = s.buf[n:]
			s.mu.Unlock()
			return n, nil
		}
		closed, deadline := s.closed, s.deadline
		s.mu.Unlock()
		if closed {
			return 0, io.ErrClosedPipe
		}
		wait := time.Until(deadline)
		if wait <= 0 {
			return 0, os.ErrDeadlineExceeded
		}
		timer := time.NewTimer(wait)
		select {
		case <-s.notify:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// Write implements io.Writer: it queues the frame for the DTU.
func (s *stream) Write(p []byte) (int, error) {
	if err := s.send(append([]byte(nil), p...)); err != nil {
		return 0, err
	}
	return len(p), nil
}
