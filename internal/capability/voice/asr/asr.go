// Package asr is the vendor-neutral interface to streaming speech recognition.
//
// One Session recognises one utterance. The caller writes 16 kHz mono PCM as it
// arrives and reads events with Recv, normally from another goroutine. Whether
// Partial and EndOfUtterance come before Finish depends on the provider and the
// language, so a caller must be able to end an utterance by itself.
//
//	s, err := provider.Open(ctx, asr.Options{})
//	defer s.Close()
//	go func() { ...; s.Write(pcm); ...; s.Finish() }()
//	for { ev, err := s.Recv(); if err == io.EOF { break } ... }
//
// Providers register under a name; see the doubao and fake subpackages. Their
// failures are *provider.Error.
package asr

import (
	"context"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speech"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

// SampleRate is the rate of the mono PCM written to a Session.
const SampleRate = 16000

// Errors of a session's state. Failures of the vendor are *provider.Error.
var (
	ErrClosed   = speech.ErrClosed
	ErrFinished = speech.ErrFinished
)

// EventType says what an Event reports.
type EventType int

const (
	// Partial carries the text recognised so far; later events replace it.
	Partial EventType = iota + 1
	// EndOfUtterance means the vendor detected that the speaker stopped. Text
	// is what was recognised so far. The session stays open: the caller
	// normally calls Finish next. It may be repeated if speech resumes.
	EndOfUtterance
	// Final is the result of the whole session, sent once after Finish. Its
	// Text is empty if nothing was recognised.
	Final
)

func (t EventType) String() string {
	switch t {
	case Partial:
		return "partial"
	case EndOfUtterance:
		return "end_of_utterance"
	case Final:
		return "final"
	}
	return "unknown"
}

// Event is one recognition result. Text always covers the whole session.
type Event struct {
	Type EventType
	Text string
}

// Usage is what a session is billed for.
type Usage struct {
	// Audio is the duration of the audio sent to the vendor.
	Audio time.Duration
}

// Options configures one session.
type Options struct {
	// Language is the BCP 47 tag of the language the speaker is expected to
	// use. Empty leaves it to the provider: its default, or detection. Open
	// fails with provider.ErrUnsupportedLanguage for one it cannot recognise.
	Language string
	// UserID identifies the speaker or device in the vendor's logs. Optional;
	// do not put personal data in it.
	UserID string
}

// Session recognises one utterance. Write and Finish may be called from one
// goroutine while another calls Recv; Close and Usage from any.
type Session interface {
	// Write sends mono PCM at SampleRate. pcm is not retained.
	Write(pcm []int16) error
	// Finish declares that no more audio will come. Recv then delivers Final.
	Finish() error
	// Recv blocks for the next event. It returns io.EOF after Final, the
	// context's error after cancellation, or a typed error.
	Recv() (Event, error)
	// Usage may be called at any time, also after a failure or Close.
	Usage() Usage
	// Close releases the session. Every session must be closed.
	Close() error
}

// Provider opens recognition sessions. It is safe for concurrent use.
type Provider interface {
	// Open starts a session. Cancelling ctx aborts the session, not only Open.
	Open(ctx context.Context, opts Options) (Session, error)
}

// Factory builds a provider from a ProviderCredential.
type Factory = driver.Factory[provider.Config, Provider]

var registry = driver.NewRegistry[provider.Config, Provider]("asr")

// Register makes a provider available under name. display is what a user is
// told it is called.
func Register(name, display string, f Factory) {
	registry.Register(name, f)
	displays.Store(name, display)
}

var displays sync.Map

// DisplayName returns the name of a provider as the user knows it, "" if it has
// none.
func DisplayName(name string) string {
	v, _ := displays.Load(name)
	s, _ := v.(string)
	return s
}

// Open builds the provider registered under name.
func Open(ctx context.Context, name string, cfg provider.Config, env provider.Env) (Provider, error) {
	return registry.Open(ctx, name, cfg, env)
}
