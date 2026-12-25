// Package transport carries bytes between a device and the gateway. It knows
// nothing about devices, messages or audio containers: that is the job of the
// protocol adapters.
//
// A transport implements Link, its raw connection, and offers each new
// connection to an Acceptor. Adapters never see a Link. They get a Conn, which
// adds the bounded send queue, the policy for slow devices and the close
// sequence, so that these are the same on every transport.
//
// A connection has two lanes. The control lane is reliable and ordered. The
// media lane may lose frames. What a lane maps to depends on the transport:
//
//	           control               media
//	WebSocket  text messages         binary messages
//	WebRTC     data channel          Opus RTP packets, unpacked
//	MQTT+UDP   publishes             datagrams
//
// The lane says how a frame travelled, not what it means: a xiaozhi binary
// message can hold JSON, and only its adapter can tell. Both lanes arrive
// through one Recv because their relative order matters where the transport has
// one: on a WebSocket, "stop listening" comes after the last audio frame.
package transport

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/core"
)

// Kind names a transport. It is a metric label.
type Kind string

// The transports.
const (
	KindWebSocket Kind = "websocket"
	KindWebRTC    Kind = "webrtc"
	KindMQTT      Kind = "mqtt" // with UDP for media
	KindMemory    Kind = "memory"
)

// Lane is one of the two channels of a connection.
type Lane uint8

// The lanes.
const (
	Control Lane = iota
	Media
)

func (l Lane) String() string {
	if l == Media {
		return "media"
	}
	return "control"
}

// Frame is one unit of transmission: a message, a packet or a datagram.
type Frame struct {
	Lane Lane
	Data []byte
	// Track is the track of a media frame, as in core.MediaFrame. No transport
	// carries video yet: Conn.Send refuses other tracks than audio.
	Track core.Track
	// Timestamp and Lost have the meaning they have in core.MediaFrame. Only
	// transports with their own media format, such as WebRTC, use them.
	Timestamp time.Duration
	Lost      int
}

// Link is the raw connection a transport implements.
type Link interface {
	Kind() Kind
	// Encrypted reports whether what travels between the device and the
	// platform is encrypted: this process ended TLS, or a proxy that is trusted
	// says the device used it. A transport that cannot tell answers false. It
	// does not change while the link lives.
	Encrypted() bool
	// Media returns the audio parameters when the transport itself fixes them,
	// as WebRTC does. It is false when the adapter negotiates them.
	Media() (core.MediaParams, bool)
	// Read blocks for the next frame. Only one goroutine calls it. After Close,
	// or when the connection ends, it returns an error: ErrClosed if the peer
	// closed in an orderly way, ErrTooLarge for an oversized message, anything
	// else for a lost connection.
	Read() (Frame, error)
	// Write sends one frame and blocks until the network has taken it. Only one
	// goroutine calls it. When ctx ends early the link may be unusable.
	Write(ctx context.Context, f Frame) error
	// Close tells the peer why, where the transport can, and releases the
	// connection. It may take a few seconds with a peer that does not answer,
	// must unblock Read, and is called exactly once.
	Close(reason core.CloseReason)
}

// ForwardedLink is a Link that can be reached through a reverse proxy.
type ForwardedLink interface {
	// ForwardedProtoIgnored reports whether the handshake said which protocol
	// the device used and was not believed, because it did not come from a
	// trusted proxy. It serves to explain why a link counts as unencrypted.
	ForwardedProtoIgnored() bool
}

// Handshake is what a device presents when it asks for a connection, before any
// frame. It holds credentials: its log form leaves them out, and nothing else
// may print it.
type Handshake struct {
	Kind       Kind
	RemoteAddr string
	// URL and Header are those of the HTTP request that opens a WebSocket or
	// carries a WebRTC offer.
	URL    *url.URL
	Header http.Header
}

// LogValue implements slog.LogValuer without headers and query.
func (h Handshake) LogValue() slog.Value {
	path := ""
	if h.URL != nil {
		path = h.URL.Path
	}
	return slog.GroupValue(slog.String("kind", string(h.Kind)), slog.String("remote", h.RemoteAddr), slog.String("path", path))
}

// Errors that an Acceptor returns, wrapped, to refuse a connection.
var (
	// ErrUnauthenticated: the credentials are missing, wrong or expired.
	ErrUnauthenticated = errors.New("transport: not authenticated")
	// ErrForbidden: the device is known but may not connect.
	ErrForbidden = errors.New("transport: forbidden")
	// ErrUnavailable: the node takes no more connections now.
	ErrUnavailable = errors.New("transport: unavailable")
)

// HTTPStatus maps an Admit error to a status code, for transports whose
// handshake is an HTTP request.
func HTTPStatus(err error) int {
	switch {
	case errors.Is(err, ErrUnauthenticated):
		return http.StatusUnauthorized
	case errors.Is(err, ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, ErrUnavailable):
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}

// Acceptor decides about new connections and runs them. The session runtime
// implements it, once per adapter.
type Acceptor interface {
	// Admit authenticates the device and reserves a place for it. It comes
	// before the transport commits any resources, so a WebSocket is refused with
	// an HTTP status and a WebRTC offer without an answer.
	Admit(ctx context.Context, h Handshake) (Ticket, error)
}

// Ticket is the permission for one connection.
type Ticket interface {
	// Serve runs the session and returns when the link is closed.
	Serve(l Link)
	// Cancel gives the place back when no link came about. It does nothing
	// after Serve, so it can be deferred.
	Cancel()
}
