package voice

import (
	"context"
	"sync"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
)

// persistent is the capability on a connection that stays open between
// conversations. Each conversation is one of its own, as when every one has its
// own connection, and an idle device costs nothing: the conversation begins
// with the first message that belongs to it and ends with the core.MediaClose
// that says so.
type persistent struct {
	c *Capability
	s capability.Session

	// Handle and Close do not run at the same time.
	current *conversation
	end     context.CancelFunc
	ending  sync.WaitGroup
}

// Handle implements capability.Handler.
func (p *persistent) Handle(ctx context.Context, m core.Message) {
	switch m := m.(type) {
	case core.MediaClose:
		if m.End {
			p.finish()
			return
		}
	case core.MediaOpen, core.MediaFrame, core.WakeWord:
		if p.current == nil {
			var own context.Context
			own, p.end = context.WithCancel(ctx)
			p.current = newConversation(own, p.c, p.s)
		}
	}
	if p.current != nil {
		p.current.Handle(ctx, m)
	}
}

// finish ends the conversation without waiting for its records.
func (p *persistent) finish() {
	if c := p.current; c != nil {
		p.current = nil
		p.end()
		p.ending.Go(c.Close)
	}
}

// Close implements capability.Handler.
func (p *persistent) Close() {
	p.finish()
	p.ending.Wait()
}
