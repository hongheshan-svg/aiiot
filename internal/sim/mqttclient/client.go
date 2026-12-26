// Package mqttclient is a minimal MQTT 3.1.1 client that does what the
// xiaozhi-esp32 firmware does with its own: connect with a user name and
// password and a clean session, publish at QoS 0, ping, and take whatever is
// published to it, without subscribing.
package mqttclient

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/mochi-mqtt/server/v2/packets"
)

// Options configures a connection.
type Options struct {
	ClientID, Username, Password string
	// KeepAlive is announced to the broker and pinged within; 0 means the 240
	// seconds of the firmware.
	KeepAlive time.Duration
	TLS       *tls.Config // nil: no TLS
	// Will, if set, is the topic of a last will, which a device never sends.
	Will string
	// OnMessage takes what the broker publishes, in order, from one goroutine.
	OnMessage func(topic string, payload []byte)
}

// ErrRefused is wrapped when the broker does not accept the CONNECT.
var ErrRefused = errors.New("mqtt: connection refused")

// Client is one connection.
type Client struct {
	conn   net.Conn
	r      *bufio.Reader
	done   chan struct{}
	stop   sync.Once
	writes sync.Mutex

	mu    sync.Mutex
	err   error
	codes chan []byte
}

// Dial connects and waits for the CONNACK.
func Dial(ctx context.Context, address string, o Options) (*Client, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("mqtt: %w", err)
	}
	if o.TLS != nil {
		config := o.TLS
		if config.ServerName == "" {
			config = config.Clone()
			config.ServerName, _, _ = net.SplitHostPort(address)
		}
		t := tls.Client(conn, config)
		if err := t.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("mqtt: %w", err)
		}
		conn = t
	}
	return Open(ctx, conn, o)
}

// Open speaks MQTT on a connection that is already there.
func Open(ctx context.Context, conn net.Conn, o Options) (*Client, error) {
	if o.KeepAlive == 0 {
		o.KeepAlive = 240 * time.Second
	}
	c := &Client{conn: conn, r: bufio.NewReaderSize(conn, 256), done: make(chan struct{}), codes: make(chan []byte, 1)}
	pk := packets.Packet{
		FixedHeader: packets.FixedHeader{Type: packets.Connect}, ProtocolVersion: 4,
		Connect: packets.ConnectParams{
			ProtocolName: []byte("MQTT"), Clean: true, Keepalive: uint16(o.KeepAlive / time.Second),
			ClientIdentifier: o.ClientID, UsernameFlag: o.Username != "", Username: []byte(o.Username),
			PasswordFlag: o.Password != "", Password: []byte(o.Password),
			WillFlag: o.Will != "", WillTopic: o.Will, WillPayload: []byte("gone"),
		},
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	err := c.write(pk.ConnectEncode)
	var ack packets.Packet
	if err == nil {
		ack, err = c.read()
	}
	switch {
	case err != nil:
		_ = conn.Close()
		return nil, fmt.Errorf("%w: %w", ErrRefused, err)
	case ack.FixedHeader.Type != packets.Connack || ack.ReasonCode != 0:
		_ = conn.Close()
		return nil, fmt.Errorf("%w: code %d", ErrRefused, ack.ReasonCode)
	}
	_ = conn.SetDeadline(time.Time{})
	go c.receive(o.OnMessage)
	go c.ping(o.KeepAlive)
	return c, nil
}

func (c *Client) write(encode func(*bytes.Buffer) error) error {
	var b bytes.Buffer
	if err := encode(&b); err != nil {
		return fmt.Errorf("mqtt: %w", err)
	}
	return c.Raw(b.Bytes())
}

// Raw sends bytes as they are.
func (c *Client) Raw(b []byte) error {
	c.writes.Lock()
	defer c.writes.Unlock()
	if _, err := c.conn.Write(b); err != nil {
		return fmt.Errorf("mqtt: %w", err)
	}
	return nil
}

func (c *Client) read() (packets.Packet, error) {
	var pk packets.Packet
	first, err := c.r.ReadByte()
	if err != nil {
		return pk, err
	}
	if err := pk.FixedHeader.Decode(first); err != nil {
		return pk, err
	}
	if pk.FixedHeader.Remaining, _, err = packets.DecodeLength(c.r); err != nil {
		return pk, err
	}
	if pk.FixedHeader.Remaining > 1<<20 {
		return pk, errors.New("mqtt: packet too large")
	}
	body := make([]byte, pk.FixedHeader.Remaining)
	if _, err := io.ReadFull(c.r, body); err != nil {
		return pk, err
	}
	pk.ProtocolVersion = 4
	switch pk.FixedHeader.Type {
	case packets.Connack:
		err = pk.ConnackDecode(body)
	case packets.Publish:
		err = pk.PublishDecode(body)
	case packets.Suback:
		err = pk.SubackDecode(body)
	}
	return pk, err
}

func (c *Client) receive(take func(string, []byte)) {
	for {
		pk, err := c.read()
		if err != nil {
			c.end(err)
			return
		}
		switch pk.FixedHeader.Type {
		case packets.Publish:
			if take != nil {
				take(pk.TopicName, pk.Payload)
			}
		case packets.Suback:
			select {
			case c.codes <- pk.ReasonCodes:
			default:
			}
		}
	}
}

func (c *Client) ping(keepalive time.Duration) {
	t := time.NewTicker(keepalive / 2)
	defer t.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-t.C:
			if err := c.Raw([]byte{packets.Pingreq << 4, 0}); err != nil {
				c.end(err)
				return
			}
		}
	}
}

func (c *Client) end(err error) {
	c.stop.Do(func() {
		c.mu.Lock()
		c.err = err
		c.mu.Unlock()
		_ = c.conn.Close()
		close(c.done)
	})
}

// Publish sends a message at QoS 0.
func (c *Client) Publish(topic string, payload []byte) error {
	pk := packets.Packet{FixedHeader: packets.FixedHeader{Type: packets.Publish}, ProtocolVersion: 4,
		TopicName: topic, Payload: payload}
	return c.write(pk.PublishEncode)
}

// Retain sends a retained message, which a device never does.
func (c *Client) Retain(topic string, payload []byte) error {
	pk := packets.Packet{FixedHeader: packets.FixedHeader{Type: packets.Publish, Retain: true}, ProtocolVersion: 4,
		TopicName: topic, Payload: payload}
	return c.write(pk.PublishEncode)
}

// Subscribe asks for a filter and returns the code of the answer.
func (c *Client) Subscribe(ctx context.Context, filter string) (byte, error) {
	pk := packets.Packet{FixedHeader: packets.FixedHeader{Type: packets.Subscribe, Qos: 1}, ProtocolVersion: 4,
		PacketID: 1, Filters: packets.Subscriptions{{Filter: filter}}}
	if err := c.write(pk.SubscribeEncode); err != nil {
		return 0, err
	}
	select {
	case codes := <-c.codes:
		if len(codes) != 1 {
			return 0, errors.New("mqtt: malformed SUBACK")
		}
		return codes[0], nil
	case <-c.done:
		return 0, c.Err()
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

// Done is closed when the connection is gone.
func (c *Client) Done() <-chan struct{} { return c.done }

// Err says why.
func (c *Client) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Close disconnects in an orderly way.
func (c *Client) Close() error {
	_ = c.Raw([]byte{packets.Disconnect << 4, 0})
	c.end(net.ErrClosed)
	return nil
}

// Abort drops the connection without saying so, as a device that loses power.
func (c *Client) Abort() { c.end(net.ErrClosed) }
