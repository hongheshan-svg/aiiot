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

// Model is the name of the fake's model.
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
	model   speaker.Model
}

// New returns an embedder. Without answers every voice is the vector {1, 0}.
func New(answers ...Answer) *Embedder {
	if len(answers) == 0 {
		answers = []Answer{{Vector: speaker.Vector{1, 0}}}
	}
	return &Embedder{answers: answers, model: speaker.Model{Name: Model}}
}

// Use changes the model that the embedder says it is.
func (e *Embedder) Use(m speaker.Model) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.model = m
}

// Model implements speaker.Embedder.
func (e *Embedder) Model(context.Context) (speaker.Model, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.model, nil
}

// Embed implements speaker.Embedder.
func (e *Embedder) Embed(ctx context.Context, a speaker.Audio) (speaker.Embedding, error) {
	e.mu.Lock()
	answer := e.answers[min(len(e.calls), len(e.answers)-1)]
	e.calls = append(e.calls, a)
	model := e.model
	e.mu.Unlock()
	select {
	case <-time.After(answer.Delay):
	case <-ctx.Done():
		return speaker.Embedding{}, provider.ContextError("fake", ctx.Err())
	}
	return speaker.Embedding{Model: model, Vector: slices.Clone(answer.Vector)}, answer.Err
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
