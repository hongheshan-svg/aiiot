package sim

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
)

const (
	header2Size = 16
	header3Size = 4
)

// encodeFrame wraps an Opus packet in the binary framing of version. Versions
// other than 2 and 3 send the packet as is, as the firmware does.
func encodeFrame(version int, packet []byte, timestamp uint32) ([]byte, error) {
	switch version {
	case 2:
		b := make([]byte, header2Size, header2Size+len(packet))
		binary.BigEndian.PutUint16(b[0:], 2)
		// type 0 (Opus) and reserved stay zero.
		binary.BigEndian.PutUint32(b[8:], timestamp)
		binary.BigEndian.PutUint32(b[12:], uint32(len(packet)))
		return append(b, packet...), nil
	case 3:
		if len(packet) > 0xFFFF {
			return nil, errors.New("sim: packet too large for framing version 3")
		}
		b := make([]byte, header3Size, header3Size+len(packet))
		binary.BigEndian.PutUint16(b[2:], uint16(len(packet)))
		return append(b, packet...), nil
	default:
		return packet, nil
	}
}

// decodeFrame applies the firmware's receive checks: only the payload size is
// validated against the frame length.
func decodeFrame(version int, data []byte) Inbound {
	in := Inbound{Size: len(data)}
	var header int
	size := uint64(len(data))
	switch version {
	case 2:
		header = header2Size
		if len(data) >= header {
			in.Timestamp = binary.BigEndian.Uint32(data[8:])
			size = uint64(binary.BigEndian.Uint32(data[12:]))
			v, typ := binary.BigEndian.Uint16(data), binary.BigEndian.Uint16(data[2:])
			if v != 2 || typ != 0 {
				in.Odd = fmt.Sprintf("header version %d type %d (expected 2 and 0)", v, typ)
			}
		}
	case 3:
		header = header3Size
		if len(data) >= header {
			size = uint64(binary.BigEndian.Uint16(data[2:]))
			if data[0] != 0 {
				in.Odd = fmt.Sprintf("header type %d (expected 0)", data[0])
			}
		}
	}
	if len(data) < header || size > uint64(len(data)-header) {
		in.Invalid = fmt.Sprintf("invalid audio frame for protocol version %d: payload=%d, frame=%d", version, size, len(data))
		return in
	}
	in.Audio = data[header : header+int(size)]
	if int(size) != len(data)-header {
		in.Odd = fmt.Sprintf("%d bytes after the payload", len(data)-header-int(size))
	}
	return in
}

type webSocketTransport struct{}

type webSocketChannel struct {
	conn        *websocket.Conn
	version     int
	clientHello []byte
	hello       ServerHello
	early       []Inbound // received before the server hello
}

// Dial connects with the firmware's handshake headers and exchanges hello.
func (webSocketTransport) Dial(ctx context.Context, p DialParams) (Channel, error) {
	if p.URL == "" {
		return nil, errors.New("sim: no websocket URL")
	}
	header := http.Header{}
	if token := p.Token; token != "" {
		if !strings.Contains(token, " ") {
			token = "Bearer " + token
		}
		header.Set("Authorization", token)
	}
	header.Set("Protocol-Version", strconv.Itoa(p.Version))
	header.Set("Device-Id", p.Identity.MAC)
	header.Set("Client-Id", p.Identity.ClientID)
	header.Set("User-Agent", "") // the firmware sets none

	ctx, cancel := context.WithTimeout(ctx, p.HelloTimeout)
	defer cancel()
	conn, res, err := websocket.Dial(ctx, p.URL, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		if res != nil {
			return nil, fmt.Errorf("sim: websocket connect: status %d: %w", res.StatusCode, err)
		}
		return nil, fmt.Errorf("sim: websocket connect: %w", err)
	}
	conn.SetReadLimit(1 << 20)
	c := &webSocketChannel{conn: conn, version: p.Version,
		// Defaults of the firmware when the server omits audio_params.
		hello: ServerHello{SampleRate: 24000, FrameDuration: 60}}
	c.clientHello, err = json.Marshal(helloMessage{
		Type: "hello", Version: p.Version, Features: p.Features,
		Transport: "websocket", AudioParams: p.Audio,
	})
	if err == nil {
		err = conn.Write(ctx, websocket.MessageText, c.clientHello)
	}
	if err == nil {
		err = c.awaitHello(ctx)
	}
	if err != nil {
		_ = conn.CloseNow()
		return nil, fmt.Errorf("sim: hello: %w", err)
	}
	return c, nil
}

func (c *webSocketChannel) awaitHello(ctx context.Context) error {
	start := time.Now()
	ignored := ""
	for {
		in, err := c.read(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("no server hello after %s%s", time.Since(start).Round(time.Millisecond), ignored)
			}
			return err
		}
		o, ok := asObject(in.Text)
		if typ, _ := asString(member(o, "type")); !ok || typ != "hello" {
			c.early = append(c.early, in)
			continue
		}
		if transport, _ := asString(member(o, "transport")); transport != "websocket" {
			// The firmware ignores it and keeps waiting.
			ignored = fmt.Sprintf(" (ignored a hello with transport %q)", transport)
			continue
		}
		c.hello.Raw = in.Text
		c.hello.SessionID, _ = asString(member(o, "session_id"))
		if ap, ok := asObject(member(o, "audio_params")); ok {
			if f, ok := asNumber(member(ap, "sample_rate")); ok {
				c.hello.SampleRate = valueInt(f)
			}
			if f, ok := asNumber(member(ap, "frame_duration")); ok {
				c.hello.FrameDuration = valueInt(f)
			}
		}
		return nil
	}
}

func (c *webSocketChannel) read(ctx context.Context) (Inbound, error) {
	typ, data, err := c.conn.Read(ctx)
	if err != nil {
		return Inbound{}, err
	}
	if typ == websocket.MessageBinary {
		return decodeFrame(c.version, data), nil
	}
	if data == nil {
		data = []byte{}
	}
	return Inbound{Text: data, Size: len(data)}, nil
}

func (c *webSocketChannel) ClientHello() []byte      { return c.clientHello }
func (c *webSocketChannel) ServerHello() ServerHello { return c.hello }

func (c *webSocketChannel) SendControl(ctx context.Context, msg []byte) error {
	return c.conn.Write(ctx, websocket.MessageText, msg)
}

func (c *webSocketChannel) SendAudio(ctx context.Context, packet []byte, timestamp uint32) (int, error) {
	b, err := encodeFrame(c.version, packet, timestamp)
	if err != nil {
		return 0, err
	}
	return len(b), c.conn.Write(ctx, websocket.MessageBinary, b)
}

func (c *webSocketChannel) Recv(ctx context.Context) (Inbound, error) {
	if len(c.early) > 0 {
		in := c.early[0]
		c.early = c.early[1:]
		return in, nil
	}
	return c.read(ctx)
}

// Close closes the socket; the websocket transport has no goodbye message.
func (c *webSocketChannel) Close() error {
	return c.conn.Close(websocket.StatusNormalClosure, "")
}
