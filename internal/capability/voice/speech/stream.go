package speech

import (
	"context"
	"sync"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
)

// Stream carries the events of one session from the goroutine that produces
// them to the caller of Recv, and implements cancellation for both.
type Stream[E any] struct {
	ctx     context.Context
	name    string // of the provider
	events  chan E
	quit    chan struct{}
	release func()
	stop    func() bool
	once    sync.Once

	mu  sync.Mutex
	err error // terminal error, set by End
}

// NewStream returns a stream of the named provider bound to ctx. release frees the session's
// resources; it runs once, when ctx ends or Close is called, and must be quick
// and safe to call while the producer is still running.
func NewStream[E any](ctx context.Context, providerName string, release func()) *Stream[E] {
	s := &Stream[E]{ctx: ctx, name: providerName, events: make(chan E, 32), quit: make(chan struct{}), release: release}
	s.stop = context.AfterFunc(ctx, s.abort)
	return s
}

// Emit queues an event for Recv. It reports false once the session is
// cancelled or closed, and the producer should then return. Only the producer
// may call Emit and End.
func (s *Stream[E]) Emit(e E) bool {
	select {
	case <-s.quit:
		return false
	default:
	}
	select {
	case s.events <- e:
		return true
	case <-s.quit:
		return false
	}
}

// End finishes the stream: once the queued events are consumed, Recv returns
// err, which is io.EOF for a normal end. The producer calls it exactly once.
func (s *Stream[E]) End(err error) {
	s.mu.Lock()
	s.err = err
	s.mu.Unlock()
	close(s.events)
}

// Done is closed when the session is cancelled or closed.
func (s *Stream[E]) Done() <-chan struct{} { return s.quit }

// ContextErr is the error for the end of the stream's context, or nil.
func (s *Stream[E]) ContextErr() error { return provider.ContextError(s.name, s.ctx.Err()) }

// Err reports why the session accepts no more input: the context's error,
// ErrClosed, or the terminal error. It is nil while the session is running.
func (s *Stream[E]) Err() error {
	if err := s.ContextErr(); err != nil {
		return err
	}
	select {
	case <-s.quit:
		return ErrClosed
	default:
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// Recv returns the next event. After cancellation it returns the context's
// error at once and drops queued events.
func (s *Stream[E]) Recv() (E, error) {
	var zero E
	if err := s.interrupted(); err != nil {
		return zero, err
	}
	select {
	case e, ok := <-s.events:
		if err := s.interrupted(); err != nil {
			return zero, err
		}
		if !ok {
			s.mu.Lock()
			defer s.mu.Unlock()
			return zero, s.err
		}
		return e, nil
	case <-s.ctx.Done():
		return zero, s.ContextErr()
	case <-s.quit:
		return zero, s.interrupted()
	}
}

func (s *Stream[E]) interrupted() error {
	if err := s.ContextErr(); err != nil {
		return err
	}
	select {
	case <-s.quit:
		return ErrClosed
	default:
		return nil
	}
}

func (s *Stream[E]) abort() {
	s.once.Do(func() {
		close(s.quit)
		if s.release != nil {
			s.release()
		}
	})
}

// Close releases the session. It is safe to call more than once.
func (s *Stream[E]) Close() error {
	s.stop()
	s.abort()
	return nil
}
