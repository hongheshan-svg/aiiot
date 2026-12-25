// Package fake is a scripted speaker embedder for tests. Importing it registers
// "fake".
package fake

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
)

// Model is what Embedder.Model returns.
const Model = "fake-1"

// Answer is the reaction to one call.
type Answer struct {
	Vector speaker.Vector
	Delay  time.Duration
	Err    error
}

// Embedder gives its answers in order, repeating the last one.
type Embedder struct {
	mu      sync.Mutex
	answers []Answer
	calls   []speaker.Audio
}

// New returns an embedder. Without answers every voice is the vector {1, 0}.
func New(answers ...Answer) *Embedder {
	if len(answers) == 0 {
		answers = []Answer{{Vector: speaker.Vector{1, 0}}}
	}
	return &Embedder{answers: answers}
}

// Model implements speaker.Embedder.
func (e *Embedder) Model() string { return Model }

// Embed implements speaker.Embedder.
func (e *Embedder) Embed(ctx context.Context, a speaker.Audio) (speaker.Vector, error) {
	e.mu.Lock()
	answer := e.answers[min(len(e.calls), len(e.answers)-1)]
	e.calls = append(e.calls, a)
	e.mu.Unlock()
	select {
	case <-time.After(answer.Delay):
	case <-ctx.Done():
		return nil, provider.ContextError("fake", ctx.Err())
	}
	return slices.Clone(answer.Vector), answer.Err
}

// Calls returns the audio received so far.
func (e *Embedder) Calls() []speaker.Audio {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.calls)
}

func init() {
	speaker.Register("fake", func(context.Context, provider.Config, provider.Env) (speaker.Embedder, error) {
		return New(), nil
	})
}
