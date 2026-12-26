// Package tts is the vendor-neutral interface to streaming speech synthesis.
//
// One Session speaks one reply. The caller writes the text piece by piece,
// normally sentences, while another goroutine reads with Recv. Each piece is
// announced by a Segment event, followed by its audio:
//
//	s, err := provider.Open(ctx, tts.Options{Voice: id, SampleRate: 24000})
//	defer s.Close()
//	go func() { ...; s.Write(sentence); ...; s.Finish() }()
//	for { ev, err := s.Recv(); if err == io.EOF { break } ... }
//
// Providers register under a name; see the doubao and fake subpackages. Their
// failures are *provider.Error.
package tts

import (
	"context"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speech"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

// Errors of a session's state. Failures of the vendor are *provider.Error.
var (
	ErrClosed   = speech.ErrClosed
	ErrFinished = speech.ErrFinished
)

// EventType says what an Event carries.
type EventType int

const (
	// Segment starts the next piece of text: the audio that follows, up to the
	// next Segment, speaks Text.
	Segment EventType = iota + 1
	// Audio carries mono PCM of the current segment.
	Audio
)

func (t EventType) String() string {
	switch t {
	case Segment:
		return "segment"
	case Audio:
		return "audio"
	}
	return "unknown"
}

// Event is one item of synthesis output.
type Event struct {
	Type EventType
	// Index counts the pieces from 0, in Write order, skipping blank ones.
	Index int
	// Text is set on Segment events: the piece as written.
	Text string
	// PCM is set on Audio events: mono samples at Options.SampleRate. The
	// receiver owns the slice.
	PCM []int16
}

// Usage is what a session is billed for.
type Usage struct {
	// Characters sent for synthesis, as counted by the vendor where it says.
	Characters int
}

// Options configures one session.
type Options struct {
	// Voice is the vendor's voice id (Voice.provider_voice_id). Required.
	Voice string
	// Language is an optional BCP 47 hint of the language of the text. Empty
	// leaves it to the provider and the voice. Open fails with
	// provider.ErrUnsupportedLanguage if they cannot speak it.
	Language string
	// SampleRate of the returned PCM in Hz. Required.
	SampleRate int
	// Speed and Volume are multipliers from 0.5 to 2; zero means 1.
	Speed  float64
	Volume float64
	// Cloned says that Voice is one the Cloner of the provider made. Some
	// vendors serve those on another service than their own voices.
	Cloned bool
	// UserID identifies the device in the vendor's logs. Optional; do not put
	// personal data in it.
	UserID string
}

// Session speaks one reply. Write and Finish may be called from one goroutine
// while another calls Recv; Close and Usage from any.
type Session interface {
	// Write queues one piece of text and does not block on synthesis. Blank
	// text is ignored.
	Write(text string) error
	// Finish declares that no more text will come.
	Finish() error
	// Recv blocks for the next event. It returns io.EOF once everything written
	// before Finish has been delivered, the context's error after
	// cancellation, or a typed error.
	Recv() (Event, error)
	// Usage may be called at any time, also after a failure or Close.
	Usage() Usage
	// Close releases the session. Every session must be closed.
	Close() error
}

// Provider opens synthesis sessions. It is safe for concurrent use.
type Provider interface {
	// Open starts a session. Cancelling ctx aborts the session, not only Open.
	Open(ctx context.Context, opts Options) (Session, error)
}

// Factory builds a provider from a ProviderCredential.
type Factory = driver.Factory[provider.Config, Provider]

var registry = driver.NewRegistry[provider.Config, Provider]("tts")

// Register adds a provider under name. It panics on a duplicate.
func Register(name string, f Factory) { registry.Register(name, f) }

// Open builds the provider registered under name.
func Open(ctx context.Context, name string, cfg provider.Config, env provider.Env) (Provider, error) {
	return registry.Open(ctx, name, cfg, env)
}
