package tap

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
)

// Timing of a watch. The lease on the gateway nodes outlives a few lost
// renewals and ends by itself when the watching node is gone.
const (
	renewEvery = 3 * time.Second
	leaseTTL   = 15 * time.Second
	// bufferSize is how many entries wait for a slow reader; the oldest go.
	bufferSize = 500
)

// Target is what a Stream watches.
type Target struct {
	Tenant, Device uuid.UUID
	// Content: the reader may read conversations, so what was said is shown.
	Content bool
}

// Stream is one watch, on the side of the reader.
type Stream struct {
	id     uuid.UUID
	target Target
	bus    bus.Bus
	log    *slog.Logger
	sub    bus.Subscription

	mu      sync.Mutex
	entries []Line
	skipped int

	ready chan struct{} // capacity 1: there is something to take
	stop  chan struct{}
	done  chan struct{}
	once  sync.Once
}

// Open starts a watch. The caller must Close it.
func Open(ctx context.Context, b bus.Bus, log *slog.Logger, t Target) (*Stream, error) {
	s := &Stream{id: uuid.New(), target: t, bus: b, log: log,
		ready: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	sub, err := b.Subscribe(dataSubject(t.Device), s.receive)
	if err != nil {
		return nil, err
	}
	s.sub = sub
	if err := s.announce(ctx, false); err != nil {
		_ = sub.Unsubscribe()
		return nil, err
	}
	go s.renew()
	return s, nil
}

func (s *Stream) announce(ctx context.Context, stop bool) error {
	data, err := json.Marshal(control{Watch: s.id, Tenant: s.target.Tenant, Device: s.target.Device,
		Content: s.target.Content, TTLMS: leaseTTL.Milliseconds(), Stop: stop})
	if err != nil {
		return err
	}
	return s.bus.Publish(ctx, controlSubject, data)
}

func (s *Stream) renew() {
	defer close(s.done)
	t := time.NewTicker(renewEvery)
	defer t.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
		}
		if err := s.announce(context.Background(), false); err != nil {
			s.log.Warn("could not renew a watch", "error", err)
		}
	}
}

func (s *Stream) receive(m *bus.Msg) {
	var b batch
	if json.Unmarshal(m.Data, &b) != nil || b.Entry == nil || b.Tenant != s.target.Tenant {
		return
	}
	encode := func(e *wireEntry) json.RawMessage {
		var out bytes.Buffer
		enc := json.NewEncoder(&out)
		enc.SetEscapeHTML(false)
		if enc.Encode(e) != nil {
			return nil
		}
		return bytes.TrimSuffix(out.Bytes(), []byte("\n"))
	}
	line := Line{hidden: encode(b.Entry)}
	// Whether this reader may see what was said is decided here, whatever
	// others that watch the device may see.
	if s.target.Content && len(b.Full) > 0 {
		b.Entry.Body = b.Full
		line.full = encode(b.Entry)
	}
	if line.hidden == nil {
		return
	}
	s.mu.Lock()
	s.skipped += b.Lost
	if len(s.entries) >= bufferSize {
		s.entries[0] = Line{}
		s.entries = s.entries[1:]
		s.skipped++
	}
	s.entries = append(s.entries, line)
	s.mu.Unlock()
	select {
	case s.ready <- struct{}{}:
	default:
	}
}

// Line is an entry as this watch received it.
type Line struct{ hidden, full json.RawMessage }

// JSON is the entry, with what was said only if content is set and the watch
// was opened for it. The reader may decide at the last moment.
func (l Line) JSON(content bool) json.RawMessage {
	if content && l.full != nil {
		return l.full
	}
	return l.hidden
}

// Ready has a value when Take has something.
func (s *Stream) Ready() <-chan struct{} { return s.ready }

// Take returns what has arrived, oldest first, and how many entries were lost
// before it.
func (s *Stream) Take() (entries []Line, skipped int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, skipped = s.entries, s.skipped
	s.entries, s.skipped = nil, 0
	return entries, skipped
}

// Close ends the watch.
func (s *Stream) Close() {
	s.once.Do(func() {
		_ = s.sub.Unsubscribe()
		close(s.stop)
		<-s.done
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := s.announce(ctx, true); err != nil {
			s.log.Debug("could not end a watch; its lease will", "error", err)
		}
	})
}
