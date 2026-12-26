// Package fake is a scripted second check of wake words for tests.
package fake

import (
	"context"
	"slices"
	"sync"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/wakecheck"
)

// Checker answers every request the same way and records it.
type Checker struct {
	Result wakecheck.Result
	Err    error
	// Block, when not nil, holds every check until it is closed or the context
	// ends.
	Block chan struct{}
	// Panic makes every check panic.
	Panic bool

	mu       sync.Mutex
	requests []wakecheck.Request
}

// Check implements wakecheck.Checker.
func (c *Checker) Check(ctx context.Context, r wakecheck.Request) (wakecheck.Result, error) {
	c.mu.Lock()
	c.requests = append(c.requests, r)
	c.mu.Unlock()
	if c.Block != nil {
		select {
		case <-c.Block:
		case <-ctx.Done():
			return wakecheck.Result{}, ctx.Err()
		}
	}
	if c.Panic {
		panic("fake: the second check panics")
	}
	return c.Result, c.Err
}

// Requests returns what was asked so far.
func (c *Checker) Requests() []wakecheck.Request {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.requests)
}
