package sim

// MQTT with UDP, as the firmware does it (protocols/mqtt_protocol.cc): one MQTT
// connection from the start, and for each conversation a hello, a UDP channel
// and a goodbye.

import (
	"cmp"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/sim/mqttclient"
)

const (
	udpHeader     = 16
	udpAudio      = 0x01
	udpPing       = 0x02
	udpPong       = 0x03
	probeInterval = 15 * time.Second
	mqttDefault   = "8883"
)

// Impairment is what the network does to the UDP packets, each way. The values
// are probabilities from 0 to 1.
type Impairment struct {
	Loss, Duplicate, Reorder float64
	// RebindAfter moves the device to another local port after it has sent
	// this many audio packets, as a NAT that forgets does; 0 never.
	RebindAfter int
	// ProbeEvery replaces the 15 seconds between the probes of the firmware.
	ProbeEvery time.Duration
	Seed       uint64
}

// UDPStats counts the datagrams of a device, over all its conversations.
type UDPStats struct {
	Sent, Received, Dropped, Duplicated, Reordered, Rebinds, ProbesSent, ProbesAnswered uint64
}

type udpCounters struct {
	sent, received, dropped, duplicated, reordered, rebinds, probesSent, probesAnswered atomic.Uint64
}

// mqttLink is the MQTT side of a device, and its Transport.
type mqttLink struct {
	d *Device

	mu       sync.Mutex
	client   *mqttclient.Client
	publish  string
	channel  *mqttChannel
	reboot   chan struct{} // closed when told to restart while idle
	rebooted bool
	stats    udpCounters
}

func newMQTTLink(d *Device) *mqttLink { return &mqttLink{d: d, reboot: make(chan struct{})} }

// restarted forgets that the device was told to restart.
func (l *mqttLink) restarted() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reboot, l.rebooted = make(chan struct{}), false
}

// connect connects with the settings of the last check-in, unless connected.
func (l *mqttLink) connect(ctx context.Context) (*mqttclient.Client, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.client != nil {
		select {
		case <-l.client.Done():
		default:
			return l.client, nil
		}
	}
	m := l.d.mqttSettings
	endpoint := m.String("endpoint")
	if endpoint == "" {
		return nil, errors.New("sim: no MQTT endpoint")
	}
	host, port, err := net.SplitHostPort(endpoint)
	if err != nil {
		host, port = endpoint, mqttDefault
	}
	secure := l.d.cfg.MQTTTLS
	// Which ports the firmware takes for TLS is decided in its network
	// component, which the reference copy does not have.
	if secure == nil && port == mqttDefault {
		secure = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	keepalive := time.Duration(m.Int("keepalive")) * time.Second
	ctx, cancel := context.WithTimeout(ctx, l.d.cfg.Timeouts.Hello)
	defer cancel()
	c, err := mqttclient.Dial(ctx, net.JoinHostPort(host, port), mqttclient.Options{
		ClientID: m.String("client_id"), Username: m.String("username"), Password: m.String("password"),
		KeepAlive: keepalive, TLS: secure, OnMessage: l.receive,
	})
	if err != nil {
		return nil, fmt.Errorf("sim: %w", err)
	}
	l.client, l.publish = c, m.String("publish_topic")
	l.d.logf("MQTT connected to %s", endpoint)
	return c, nil
}

func (l *mqttLink) send(msg []byte) error {
	l.mu.Lock()
	c, topic := l.client, l.publish
	l.mu.Unlock()
	if c == nil {
		return ErrConnectionClosed
	}
	return c.Publish(topic, msg)
}

func (l *mqttLink) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.client != nil {
		_ = l.client.Close()
		l.client = nil
	}
}

// receive takes what the server publishes: to the conversation while there is
// one, else it is handled as an idle device does.
func (l *mqttLink) receive(_ string, payload []byte) {
	l.mu.Lock()
	ch := l.channel
	// What follows a goodbye is for an idle device again.
	if ch != nil && ch.ends(payload) {
		l.channel = nil
	}
	l.mu.Unlock()
	if ch != nil {
		ch.deliver(Inbound{Text: payload, Size: len(payload)})
		return
	}
	o, _ := asObject(payload)
	typ, _ := asString(member(o, "type"))
	l.d.emit(Event{Dir: DirRecv, Type: typ, State: "idle", Size: len(payload), Message: payload})
	switch typ {
	case "mcp":
		p := member(o, "payload")
		if _, ok := asObject(p); !ok {
			return
		}
		if reply := l.d.mcp.handle(p); reply != nil {
			b, err := json.Marshal(deviceMessage{Type: "mcp", Payload: reply})
			if err == nil {
				err = l.send(b)
			}
			if err != nil {
				l.d.logf("could not answer a tool call: %v", err)
			}
		}
	case "system":
		if command, _ := asString(member(o, "command")); command == "reboot" {
			l.mu.Lock()
			defer l.mu.Unlock()
			if !l.rebooted {
				l.rebooted = true
				close(l.reboot)
			}
		}
	case "alert", "goodbye", "notify", "custom":
	default:
		l.d.warnf("message to an idle device: "+typ, nil)
	}
}

// idle stays connected for d, or for ever if d is negative.
func (l *mqttLink) idle(ctx context.Context, d time.Duration) error {
	c, err := l.connect(ctx)
	if err != nil {
		return err
	}
	var timer <-chan time.Time
	if d >= 0 {
		t := time.NewTimer(d)
		defer t.Stop()
		timer = t.C
	}
	l.mu.Lock()
	reboot := l.reboot
	l.mu.Unlock()
	select {
	case <-reboot:
		return ErrRebootRequested
	case <-c.Done():
		return fmt.Errorf("%w: %w", ErrConnectionClosed, c.Err())
	case <-timer:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Dial implements Transport: hello, and the UDP channel the answer offers.
func (l *mqttLink) Dial(ctx context.Context, p DialParams) (Channel, error) {
	client, err := l.connect(ctx)
	if err != nil {
		return nil, err
	}
	ch := &mqttChannel{l: l, client: client, inbox: make(chan Inbound, 1024), done: make(chan struct{}),
		hello: ServerHello{SampleRate: 24000, FrameDuration: 60}}
	ch.clientHello, err = json.Marshal(helloMessage{
		Type: "hello", Version: 3, Features: p.Features, Transport: "udp", AudioParams: p.Audio,
	})
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	l.channel = ch
	l.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, p.HelloTimeout)
	defer cancel()
	if err = l.send(ch.clientHello); err == nil {
		err = ch.awaitHello(ctx)
	}
	if err != nil {
		ch.drop()
		return nil, fmt.Errorf("sim: hello: %w", err)
	}
	return ch, nil
}

type mqttChannel struct {
	l           *mqttLink
	client      *mqttclient.Client
	clientHello []byte
	hello       ServerHello
	early       []Inbound
	inbox       chan Inbound
	done        chan struct{}
	closed      sync.Once
	goodbye     atomic.Bool  // the server has said it
	session     atomic.Value // the session id, a string

	mu      sync.Mutex
	conn    *net.UDPConn
	server  *net.UDPAddr
	block   cipher.Block
	key     []byte
	nonce   []byte
	local   uint32 // last sequence sent
	remote  uint32 // last sequence accepted
	probes  uint32
	random  *rand.Rand
	heldOut []byte
	heldIn  []byte
	readers sync.WaitGroup
}

// ends reports whether the message is the goodbye of this channel.
func (c *mqttChannel) ends(msg []byte) bool {
	o, _ := asObject(msg)
	typ, _ := asString(member(o, "type"))
	id, _ := asString(member(o, "session_id"))
	// The session id is written before the channel is used by another
	// goroutine than the one that reads here.
	said, _ := c.session.Load().(string)
	if typ != "goodbye" || (id != "" && id != said) {
		return false
	}
	c.goodbye.Store(true)
	return true
}

func (c *mqttChannel) deliver(in Inbound) {
	select {
	case c.inbox <- in:
	case <-c.done:
	}
}

func (c *mqttChannel) awaitHello(ctx context.Context) error {
	for {
		var in Inbound
		select {
		case in = <-c.inbox:
		case <-c.client.Done():
			return c.client.Err()
		case <-ctx.Done():
			return errors.New("no server hello")
		}
		o, ok := asObject(in.Text)
		if typ, _ := asString(member(o, "type")); !ok || typ != "hello" {
			c.early = append(c.early, in)
			continue
		}
		if transport, _ := asString(member(o, "transport")); transport != "udp" {
			continue
		}
		return c.open(in.Text, o)
	}
}

func (c *mqttChannel) open(raw []byte, o object) error {
	c.hello.Raw = raw
	c.hello.SessionID, _ = asString(member(o, "session_id"))
	c.session.Store(c.hello.SessionID)
	if ap, ok := asObject(member(o, "audio_params")); ok {
		if f, ok := asNumber(member(ap, "sample_rate")); ok {
			c.hello.SampleRate = valueInt(f)
		}
		if f, ok := asNumber(member(ap, "frame_duration")); ok {
			c.hello.FrameDuration = valueInt(f)
		}
	}
	u, ok := asObject(member(o, "udp"))
	if !ok {
		return errors.New("the server hello has no udp")
	}
	host, _ := asString(member(u, "server"))
	port, _ := asNumber(member(u, "port"))
	key, _ := asString(member(u, "key"))
	nonce, _ := asString(member(u, "nonce"))
	var err error
	c.key, err = hex.DecodeString(key)
	if err == nil {
		c.nonce, err = hex.DecodeString(nonce)
	}
	if err != nil || len(c.key) != 16 || len(c.nonce) != udpHeader {
		return errors.New("the server hello has no usable key and nonce")
	}
	if c.block, err = aes.NewCipher(c.key); err != nil {
		return err
	}
	if c.server, err = net.ResolveUDPAddr("udp", net.JoinHostPort(host, strconv.Itoa(valueInt(port)))); err != nil {
		return err
	}
	im := c.l.d.cfg.UDP
	c.random = rand.New(rand.NewPCG(im.Seed, uint64(len(raw))))
	c.mu.Lock()
	err = c.bind()
	c.mu.Unlock()
	if err != nil {
		return err
	}
	f, _ := asObject(member(o, "features"))
	if probe := member(f, "udp_probe"); string(probe) == "true" {
		c.readers.Go(c.probe)
	}
	return nil
}

// bind opens a socket, replacing the current one; c.mu is held.
func (c *mqttChannel) bind() error {
	conn, err := net.DialUDP("udp", nil, c.server)
	if err != nil {
		return err
	}
	if c.conn != nil {
		_ = c.conn.Close()
	}
	c.conn = conn
	c.readers.Go(func() { c.receive(conn) })
	return nil
}

// transmit sends a datagram through the impaired network; c.mu is held.
func (c *mqttChannel) transmit(b []byte) error {
	im, stats := c.l.d.cfg.UDP, &c.l.stats
	stats.sent.Add(1)
	switch {
	case c.random.Float64() < im.Loss:
		stats.dropped.Add(1)
		return nil
	case c.heldOut == nil && c.random.Float64() < im.Reorder:
		stats.reordered.Add(1)
		c.heldOut = b
		return nil
	}
	_, err := c.conn.Write(b)
	if err == nil && c.random.Float64() < im.Duplicate {
		stats.duplicated.Add(1)
		_, err = c.conn.Write(b)
	}
	if c.heldOut != nil && err == nil {
		_, err = c.conn.Write(c.heldOut)
		c.heldOut = nil
	}
	return err
}

func (c *mqttChannel) crypt(dst, src, header []byte) {
	cipher.NewCTR(c.block, header).XORKeyStream(dst, src)
}

// SendAudio implements Channel.
func (c *mqttChannel) SendAudio(_ context.Context, packet []byte, timestamp uint32) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	select {
	case <-c.done:
		return 0, ErrConnectionClosed
	default:
	}
	b := make([]byte, udpHeader+len(packet))
	copy(b, c.nonce)
	binary.BigEndian.PutUint16(b[2:], uint16(len(packet)))
	binary.BigEndian.PutUint32(b[8:], timestamp)
	c.local++
	binary.BigEndian.PutUint32(b[12:], c.local)
	c.crypt(b[udpHeader:], packet, b[:udpHeader])
	if after := c.l.d.cfg.UDP.RebindAfter; after > 0 && int(c.local) == after+1 {
		c.l.stats.rebinds.Add(1)
		if err := c.bind(); err != nil {
			return 0, err
		}
	}
	// A datagram the network does not take is lost, as media may be.
	_ = c.transmit(b)
	return len(b), nil
}

func (c *mqttChannel) probe() {
	tick := time.NewTicker(cmp.Or(c.l.d.cfg.UDP.ProbeEvery, probeInterval))
	defer tick.Stop()
	for {
		b := make([]byte, 2*udpHeader)
		b[0], b[3] = udpPing, udpHeader
		copy(b[4:8], c.nonce[4:8])
		c.mu.Lock()
		c.probes++
		binary.BigEndian.PutUint32(b[12:], c.probes)
		m := hmac.New(sha256.New, c.key)
		m.Write(b[:udpHeader])
		copy(b[udpHeader:], m.Sum(nil))
		c.l.stats.probesSent.Add(1)
		_ = c.transmit(b)
		c.mu.Unlock()
		select {
		case <-tick.C:
		case <-c.done:
			return
		}
	}
}

func (c *mqttChannel) receive(conn *net.UDPConn) {
	buf := make([]byte, 2048)
	for {
		n, err := conn.Read(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(10 * time.Millisecond) // such as port unreachable
			continue
		}
		b := append([]byte(nil), buf[:n]...)
		c.mu.Lock()
		im, stats := c.l.d.cfg.UDP, &c.l.stats
		var batch [][]byte
		switch {
		case c.random.Float64() < im.Loss:
			stats.dropped.Add(1)
		case c.heldIn == nil && c.random.Float64() < im.Reorder:
			stats.reordered.Add(1)
			c.heldIn = b
		default:
			batch = append(batch, b)
			if c.random.Float64() < im.Duplicate {
				stats.duplicated.Add(1)
				batch = append(batch, b)
			}
			if c.heldIn != nil {
				batch = append(batch, c.heldIn)
				c.heldIn = nil
			}
		}
		var out []Inbound
		for _, b := range batch {
			if in, ok := c.accept(b); ok {
				out = append(out, in)
			}
		}
		c.mu.Unlock()
		for _, in := range out {
			c.deliver(in)
		}
	}
}

// accept applies the checks of the firmware to a datagram; c.mu is held.
func (c *mqttChannel) accept(b []byte) (Inbound, bool) {
	if len(b) == 2*udpHeader && b[0] == udpPong {
		m := hmac.New(sha256.New, c.key)
		m.Write(b[:udpHeader])
		if hmac.Equal(m.Sum(nil)[:udpHeader], b[udpHeader:]) {
			c.l.stats.probesAnswered.Add(1)
		}
		return Inbound{}, false
	}
	if len(b) < udpHeader || b[0] != udpAudio {
		return Inbound{}, false
	}
	sequence := binary.BigEndian.Uint32(b[12:])
	if sequence <= c.remote {
		return Inbound{}, false
	}
	c.remote = sequence
	c.l.stats.received.Add(1)
	audio := make([]byte, len(b)-udpHeader)
	c.crypt(audio, b[udpHeader:], b[:udpHeader])
	return Inbound{Audio: audio, Timestamp: binary.BigEndian.Uint32(b[8:]), Size: len(b)}, true
}

func (c *mqttChannel) ClientHello() []byte      { return c.clientHello }
func (c *mqttChannel) ServerHello() ServerHello { return c.hello }

// SendControl implements Channel.
func (c *mqttChannel) SendControl(_ context.Context, msg []byte) error { return c.l.send(msg) }

// Recv implements Channel.
func (c *mqttChannel) Recv(ctx context.Context) (Inbound, error) {
	if len(c.early) > 0 {
		in := c.early[0]
		c.early = c.early[1:]
		return in, nil
	}
	select {
	case in := <-c.inbox:
		return in, nil
	case <-c.client.Done():
		return Inbound{}, c.client.Err()
	case <-c.done:
		return Inbound{}, net.ErrClosed
	case <-ctx.Done():
		return Inbound{}, ctx.Err()
	}
}

// Close implements Channel: goodbye, unless the server has said it. The MQTT
// connection stays.
func (c *mqttChannel) Close() error {
	select {
	case <-c.done:
		return nil
	default:
	}
	var err error
	if !c.goodbye.Load() {
		var b []byte
		if b, err = json.Marshal(deviceMessage{SessionID: c.hello.SessionID, Type: "goodbye"}); err == nil {
			err = c.l.send(b)
		}
	}
	c.drop()
	return err
}

// drop forgets the channel without a word.
func (c *mqttChannel) drop() {
	c.closed.Do(func() {
		close(c.done)
		c.l.mu.Lock()
		if c.l.channel == c {
			c.l.channel = nil
		}
		c.l.mu.Unlock()
		c.mu.Lock()
		if c.conn != nil {
			_ = c.conn.Close()
		}
		c.mu.Unlock()
		c.readers.Wait()
	})
}

// UDPStats returns what the device has seen of its datagrams.
func (d *Device) UDPStats() UDPStats {
	if d.mqtt == nil {
		return UDPStats{}
	}
	s := &d.mqtt.stats
	return UDPStats{s.sent.Load(), s.received.Load(), s.dropped.Load(), s.duplicated.Load(), s.reordered.Load(),
		s.rebinds.Load(), s.probesSent.Load(), s.probesAnswered.Load()}
}

// ConnectBroker connects to the MQTT broker of the last Boot, as the firmware
// does when it starts.
func (d *Device) ConnectBroker(ctx context.Context) error {
	if d.mqtt == nil {
		return errors.New("sim: not an MQTT device")
	}
	_, err := d.mqtt.connect(ctx)
	return err
}

// Idle stays connected without a conversation for dur, or until ctx ends if dur
// is negative, serving tool calls. It returns ErrRebootRequested when told to
// restart and ErrConnectionClosed when the connection is lost.
func (d *Device) Idle(ctx context.Context, dur time.Duration) error {
	if d.mqtt == nil {
		return errors.New("sim: not an MQTT device")
	}
	return d.mqtt.idle(ctx, dur)
}

// Disconnect closes the MQTT connection, as switching off does.
func (d *Device) Disconnect() {
	if d.mqtt != nil {
		d.mqtt.close()
	}
}
