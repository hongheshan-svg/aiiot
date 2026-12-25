// Package memory is an in-process transport for tests of adapters and
// capabilities. Frames are not buffered: a write waits until the peer receives.
package memory

import (
	"context"
	"sync"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
)

// Link is the platform's end.
type Link struct {
	up, down chan transport.Frame
	media    *core.MediaParams
	peerGone chan struct{} // the device closed
	gone     chan struct{} // the platform closed
	peerOnce sync.Once
	reason   core.CloseReason // set before gone is closed
	// Secure makes the link count as encrypted. Set it before the link is used.
	Secure bool
}

// Peer is the device's end.
type Peer struct{ l *Link }

// New returns the two ends of a connection. A non-nil media makes the transport
// fix the audio parameters, like WebRTC.
func New(media *core.MediaParams) (*Link, *Peer) {
	l := &Link{
		up: make(chan transport.Frame), down: make(chan transport.Frame),
		media: media, peerGone: make(chan struct{}), gone: make(chan struct{}),
	}
	return l, &Peer{l}
}

// Kind implements transport.Link.
func (l *Link) Kind() transport.Kind { return transport.KindMemory }

// Encrypted implements transport.Link.
func (l *Link) Encrypted() bool { return l.Secure }

// Media implements transport.Link.
func (l *Link) Media() (core.MediaParams, bool) {
	if l.media == nil {
		return core.MediaParams{}, false
	}
	return *l.media, true
}

// Read implements transport.Link.
func (l *Link) Read() (transport.Frame, error) {
	select {
	case f := <-l.up:
		return f, nil
	case <-l.peerGone:
	case <-l.gone:
	}
	return transport.Frame{}, transport.ErrClosed
}

// Write implements transport.Link.
func (l *Link) Write(ctx context.Context, f transport.Frame) error {
	select {
	case l.down <- f:
		return nil
	case <-l.peerGone:
		return transport.ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close implements transport.Link.
func (l *Link) Close(reason core.CloseReason) {
	l.reason = reason
	close(l.gone)
}

// Send delivers a frame to the platform.
func (p *Peer) Send(ctx context.Context, f transport.Frame) error {
	select {
	case p.l.up <- f:
		return nil
	case <-p.l.gone:
		return &transport.ClosedError{Reason: p.l.reason}
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Recv returns the next frame from the platform, or a *transport.ClosedError
// with the platform's reason.
func (p *Peer) Recv(ctx context.Context) (transport.Frame, error) {
	select {
	case f := <-p.l.down:
		return f, nil
	case <-p.l.gone:
		return transport.Frame{}, &transport.ClosedError{Reason: p.l.reason}
	case <-ctx.Done():
		return transport.Frame{}, ctx.Err()
	}
}

// Close is the device hanging up.
func (p *Peer) Close() { p.l.peerOnce.Do(func() { close(p.l.peerGone) }) }
