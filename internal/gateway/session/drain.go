package session

import (
	"context"
	"fmt"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
)

// Pace is how a node lets its devices go when it shuts down, so that they do
// not all arrive at the other nodes in the same instant. The zero value closes
// every session at once.
type Pace struct {
	// IdleSpread is the time over which the sessions without a conversation
	// are closed.
	IdleSpread time.Duration
	// ConversationLimit is how long, after those, a conversation may still run
	// before its session is closed as well.
	ConversationLimit time.Duration
}

// conversationCheck is how often a drain looks for conversations that are over.
const conversationCheck = 100 * time.Millisecond

// Drain refuses new connections, closes all sessions at the pace of Deps and
// waits for their teardown until ctx ends.
func (r *Runtime) Drain(ctx context.Context) error {
	r.mu.Lock()
	if !r.draining {
		r.draining = true
		if r.places == 0 {
			close(r.empty)
		}
	}
	r.mu.Unlock()
	r.letGo(ctx)
	var err error
	select {
	case <-r.empty:
	case <-ctx.Done():
		r.mu.Lock()
		err = fmt.Errorf("session: %d connections still open: %w", r.places, ctx.Err())
		r.mu.Unlock()
	}
	// Only now: until it is gone, a session obeys what concerns its device.
	if e := r.recheck.Unsubscribe(); e != nil {
		r.log.Debug("could not unsubscribe", "error", e)
	}
	return err
}

// letGo closes the sessions: the idle ones spread over the pace, those in a
// conversation when it is over, and whatever is left when the time for that,
// or ctx, has ended.
func (r *Runtime) letGo(ctx context.Context) {
	closed := map[*session]bool{}
	shut := func(s *session) {
		if !closed[s] {
			closed[s] = true
			s.Close(core.ReasonShutdown)
		}
	}
	var idle []*session
	for _, s := range r.open() {
		if !s.talking() {
			idle = append(idle, s)
		}
	}
	start := time.Now()
	for i, s := range idle {
		due := start.Add(time.Duration(float64(r.pace.IdleSpread) * float64(i) / float64(len(idle))))
		if !sleep(ctx, time.Until(due)) {
			break
		}
		if !s.talking() { // it may have begun to meanwhile
			shut(s)
		}
	}
	limited, cancel := context.WithTimeout(ctx, r.pace.ConversationLimit)
	defer cancel()
	for limited.Err() == nil {
		waiting := false
		for _, s := range r.open() {
			if s.talking() {
				waiting = true
			} else {
				shut(s)
			}
		}
		if !waiting || !sleep(limited, conversationCheck) {
			break
		}
	}
	for _, s := range r.open() {
		shut(s)
	}
}

// open returns the sessions of the node.
func (r *Runtime) open() []*session {
	r.mu.Lock()
	defer r.mu.Unlock()
	open := make([]*session, 0, len(r.sessions))
	for s := range r.sessions {
		open = append(open, s)
	}
	return open
}

// sleep waits and is false when ctx has ended.
func sleep(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	select {
	case <-time.After(d):
		return true
	case <-ctx.Done():
		return false
	}
}

// talking reports whether a conversation is open. A connection that carries
// media and does not outlast a conversation is one for as long as it lasts.
func (s *session) talking() bool {
	p := s.protocol()
	if p == nil {
		return false
	}
	if c, ok := p.(protocol.ConversationSession); ok {
		return c.InConversation()
	}
	_, media := p.Media()
	return media
}
