package sim

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Transport names accepted by NewTransport.
const (
	TransportWebSocket = "ws"
	TransportWebRTC    = "webrtc"
	// TransportMQTT is MQTT for control and UDP for audio. It is a property of
	// a Device, see NewDevice.
	TransportMQTT = "mqtt"
)

// ErrNotImplemented marks a transport that does not exist yet.
var ErrNotImplemented = errors.New("not implemented yet")

// DialParams is what a transport needs to open an audio channel.
type DialParams struct {
	URL          string
	Token        string
	Version      int // binary framing version
	Identity     Identity
	Features     Features
	Audio        AudioParams // the device's uplink audio
	HelloTimeout time.Duration
}

// ServerHello is the server's answer to hello.
type ServerHello struct {
	SessionID string
	// SampleRate and FrameDuration describe the downlink audio.
	SampleRate    int
	FrameDuration int // milliseconds
	Raw           []byte
}

// Inbound is one message from the server: control JSON or an audio packet.
type Inbound struct {
	Text      []byte // control message; nil for audio
	Audio     []byte // Opus packet
	Timestamp uint32
	Size      int // bytes on the wire
	// Invalid explains why an audio frame was discarded by the framing.
	Invalid string
	// Odd notes header values the firmware accepts without looking at them.
	Odd string
}

// Channel is an open audio channel. Sends may be called concurrently with Recv.
type Channel interface {
	// ClientHello is the hello message that was sent.
	ClientHello() []byte
	ServerHello() ServerHello
	SendControl(ctx context.Context, msg []byte) error
	// SendAudio returns the number of bytes sent.
	SendAudio(ctx context.Context, packet []byte, timestamp uint32) (int, error)
	// Recv returns the next message. Cancelling ctx may break the channel.
	Recv(ctx context.Context) (Inbound, error)
	Close() error
}

// Transport opens audio channels, including the hello exchange.
type Transport interface {
	Dial(ctx context.Context, p DialParams) (Channel, error)
}

// NewTransport returns the transport of that name; "" means WebSocket.
func NewTransport(name string) (Transport, error) {
	switch name {
	case "", TransportWebSocket:
		return webSocketTransport{}, nil
	case TransportWebRTC:
		return nil, fmt.Errorf("sim: transport %q: %w", name, ErrNotImplemented)
	default:
		return nil, fmt.Errorf("sim: unknown transport %q", name)
	}
}
