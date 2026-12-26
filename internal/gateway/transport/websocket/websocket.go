// Package websocket is the WebSocket server transport. Text messages are the
// control lane and binary messages the media lane.
package websocket

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
)

// Options configures the transport.
type Options struct {
	// MaxFrameBytes limits a received message. A larger one ends the connection.
	MaxFrameBytes int
	// PingInterval is how often a ping is sent, and how long its answer may
	// take. This finds connections that broke silently.
	PingInterval time.Duration
	Log          *slog.Logger
	// TrustedProxies are the reverse proxies whose X-Forwarded-Proto header is
	// believed when it says whether the device used TLS.
	TrustedProxies []netip.Prefix
}

// Private close codes for reasons that no standard code covers.
const (
	StatusReplaced         websocket.StatusCode = 4000
	StatusIdle             websocket.StatusCode = 4001
	StatusHandshakeTimeout websocket.StatusCode = 4002
	StatusSlowConsumer     websocket.StatusCode = 4003
	StatusUnauthorized     websocket.StatusCode = 4004
)

// statusOf maps a reason to a close code. The reason itself is sent as text.
func statusOf(r core.CloseReason) websocket.StatusCode {
	switch r {
	case core.ReasonReplaced:
		return StatusReplaced
	case core.ReasonIdle:
		return StatusIdle
	case core.ReasonHandshakeTimeout:
		return StatusHandshakeTimeout
	case core.ReasonSlowConsumer:
		return StatusSlowConsumer
	case core.ReasonUnauthorized:
		return StatusUnauthorized
	case core.ReasonShutdown:
		return websocket.StatusServiceRestart
	case core.ReasonTooBig:
		return websocket.StatusMessageTooBig
	case core.ReasonProtocolError:
		return websocket.StatusPolicyViolation
	case core.ReasonInternal:
		return websocket.StatusInternalError
	}
	return websocket.StatusNormalClosure
}

// Handler returns the endpoint that offers connections to a. A refused device
// gets an HTTP status, before the upgrade.
func Handler(a transport.Acceptor, o Options) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := transport.Handshake{Kind: transport.KindWebSocket, RemoteAddr: r.RemoteAddr, URL: r.URL, Header: r.Header}
		ticket, err := a.Admit(r.Context(), h)
		if err != nil {
			status := transport.HTTPStatus(err)
			if status == http.StatusServiceUnavailable {
				w.Header().Set("Retry-After", "5")
			}
			http.Error(w, http.StatusText(status), status)
			return
		}
		defer ticket.Cancel()
		c, err := websocket.Accept(w, r, nil) // no compression; same-origin only for browsers
		if err != nil {
			o.Log.Debug("websocket upgrade failed", "handshake", h, "error", err) // Accept has answered
			return
		}
		c.SetReadLimit(int64(o.MaxFrameBytes))
		l := &link{c: c, encrypted: Encrypted(r, o.TrustedProxies),
			forwardedIgnored: !fromTrusted(r.RemoteAddr, o.TrustedProxies) && len(r.Header.Values("X-Forwarded-Proto")) > 0}
		ctx, stop := context.WithCancel(context.Background())
		defer stop()
		go l.keepAlive(ctx, o.PingInterval)
		ticket.Serve(l)
	})
}

// Encrypted reports whether the device's side of the connection is encrypted.
// A trusted proxy that says which scheme the device used is believed, also when
// its own connection to us is encrypted and the device's is not. Each proxy
// appends to the header, so the last entry is the one the nearest proxy wrote.
// From any other address the header is ignored.
func Encrypted(r *http.Request, trusted []netip.Prefix) bool {
	if fromTrusted(r.RemoteAddr, trusted) {
		if values := r.Header.Values("X-Forwarded-Proto"); len(values) > 0 {
			entries := strings.Split(values[len(values)-1], ",")
			switch strings.ToLower(strings.TrimSpace(entries[len(entries)-1])) {
			case "https", "wss":
				return true
			default:
				return false
			}
		}
	}
	return r.TLS != nil
}

func fromTrusted(remote string, trusted []netip.Prefix) bool {
	ap, err := netip.ParseAddrPort(remote)
	if err != nil {
		return false
	}
	ip := ap.Addr().Unmap().WithZone("")
	return slices.ContainsFunc(trusted, func(p netip.Prefix) bool { return p.Contains(ip) })
}

type link struct {
	c                           *websocket.Conn
	encrypted, forwardedIgnored bool
}

func (l *link) Encrypted() bool { return l.encrypted }

// ForwardedProtoIgnored implements transport.ForwardedLink.
func (l *link) ForwardedProtoIgnored() bool { return l.forwardedIgnored }

func (l *link) Kind() transport.Kind { return transport.KindWebSocket }

// Media implements transport.Link: the parameters are the adapter's business.
func (l *link) Media() (core.MediaParams, bool) { return core.MediaParams{}, false }

func (l *link) Read() (transport.Frame, error) {
	// Ending the context of a read would drop the connection without a close
	// frame. Close unblocks the read instead.
	typ, data, err := l.c.Read(context.Background())
	if err != nil {
		if errors.Is(err, websocket.ErrMessageTooBig) {
			return transport.Frame{}, transport.ErrTooLarge
		}
		// Embedded clients often close without a status or just go away.
		switch websocket.CloseStatus(err) {
		case websocket.StatusNormalClosure, websocket.StatusGoingAway, websocket.StatusNoStatusRcvd:
			return transport.Frame{}, transport.ErrClosed
		}
		return transport.Frame{}, err
	}
	f := transport.Frame{Lane: transport.Control, Data: data}
	if typ == websocket.MessageBinary {
		f.Lane = transport.Media
	}
	return f, nil
}

func (l *link) Write(ctx context.Context, f transport.Frame) error {
	typ := websocket.MessageText
	if f.Lane == transport.Media {
		typ = websocket.MessageBinary
	}
	return l.c.Write(ctx, typ, f.Data)
}

func (l *link) Close(reason core.CloseReason) {
	_ = l.c.Close(statusOf(reason), string(reason)) // released even on error
}

// keepAlive pings until ctx ends or the peer stops answering, which it turns
// into a read error. Pongs are handled by Read.
func (l *link) keepAlive(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		pctx, cancel := context.WithTimeout(ctx, interval)
		err := l.c.Ping(pctx)
		cancel()
		if err != nil {
			_ = l.c.CloseNow()
			return
		}
	}
}
