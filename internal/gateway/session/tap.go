package session

// What a watched device sends and receives, for its live message stream. Every
// function here returns at once for a device that nobody watches.

import (
	"errors"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

func (s *session) watched() *tap.Watched {
	w := s.r.tap.Watched(s.peer.Device.TenantID, s.peer.Device.DeviceID)
	if w != nil {
		w.WithholdOwn(s.peer.Device.ClientID)
	}
	return w
}

// describe returns what describes the frames of this connection, or nil if the
// adapter does not say.
func (s *session) describe() tap.Describer {
	s.describing.Lock()
	defer s.describing.Unlock()
	if !s.described {
		s.described = true
		if d, ok := s.adapter.(protocol.FrameDescriber); ok {
			s.describer = d.Describer(s.ctx, s.peer)
		}
	}
	return s.describer
}

// tapFrame is transport.Options.Tap.
func (s *session) tapFrame(up bool, f transport.Frame) {
	w := s.watched()
	if w == nil {
		return
	}
	kind := string(s.conn.Kind())
	if _, datagrams := s.conn.Datagram(); datagrams && f.Lane == transport.Media {
		kind = "udp" // the audio does not travel where the messages do
	} else if datagrams && len(f.Data) == 0 {
		return // the transport's own note that the audio channel is gone
	}
	if f.Lane == transport.Media {
		var duration time.Duration
		if p := s.protocol(); p != nil {
			if media, ok := p.Media(); ok {
				duration = media.Down.FrameDuration
				if up {
					duration = media.Up.FrameDuration
				}
			}
		}
		w.Sound(up, kind, len(f.Data), duration)
		return
	}
	direction := tap.Down
	if up {
		direction = tap.Up
	}
	d := s.describe()
	if d == nil {
		w.Emit(tap.Entry{Direction: direction, Transport: kind, Kind: tap.KindFrame, Name: "frame", Size: len(f.Data)})
		return
	}
	for _, e := range d.Frame(up, f.Data) {
		e.Direction, e.Transport = direction, kind
		w.Emit(e)
	}
}

// tapMessage shows a message of package core, for protocols whose frames do not
// say what they mean.
func (s *session) tapMessage(m core.Message) {
	w := s.watched()
	if w == nil {
		return
	}
	if d := s.describe(); d == nil || !d.Messages() {
		return
	}
	model := s.peer.Product.Model
	if sub := core.SubOf(m); sub != "" {
		model = core.ThingModel{}
		if c, ok := s.lookUp(sub); ok && c.product != nil {
			model = c.product.Model
		}
	}
	if e, ok := tap.Message(m, model); ok {
		e.Transport = string(s.conn.Kind())
		w.Emit(e)
	}
}

func (s *session) tapConnect() {
	if w := s.watched(); w != nil {
		w.Emit(tap.Entry{Transport: string(s.conn.Kind()), Kind: tap.KindConnect, Name: "connected",
			Body: map[string]any{"protocol": s.adapter.Name(), "encrypted": s.conn.Encrypted(), "language": tap.Scrub(s.language)}})
	}
}

func (s *session) tapDisconnect(reason string) {
	if w := s.watched(); w != nil {
		w.Emit(tap.Entry{Transport: string(s.conn.Kind()), Kind: tap.KindDisconnect, Name: reason,
			Body: map[string]any{"reason": reason, "seconds": int(time.Since(s.started).Seconds())}})
	}
}

func (s *session) tapError(name, reason string, err error) {
	w := s.watched()
	if w == nil {
		return
	}
	body := map[string]any{"reason": reason}
	if err != nil {
		body["error"] = tap.Scrub(err.Error())
	}
	w.Emit(tap.Entry{Transport: string(s.conn.Kind()), Kind: tap.KindError, Name: name, Body: body})
}

// refused shows that a device that proved who it is was turned away.
func (r *Runtime) refused(ref core.DeviceRef, kind transport.Kind, err error) {
	w := r.tap.Watched(ref.TenantID, ref.DeviceID)
	if w == nil || !errors.Is(err, transport.ErrForbidden) && !errors.Is(err, transport.ErrUnauthenticated) {
		return
	}
	w.Emit(tap.Entry{Transport: string(kind), Kind: tap.KindError, Name: "connection refused",
		Body: map[string]any{"error": tap.Scrub(err.Error())}})
}
