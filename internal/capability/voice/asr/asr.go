// Package asr is the vendor-neutral interface to streaming speech recognition.
//
// One Session recognises one utterance. The caller writes 16 kHz mono PCM as it
// arrives and reads events with Recv, normally from another goroutine:
//
//	s, err := provider.Open(ctx, asr.Options{})
//	defer s.Close()
//	go func() { ...; s.Write(pcm); ...; s.Finish() }()
//	for { ev, err := s.Recv(); if err == io.EOF { break } ... }
//
// Providers register under a name; see the doubao and fake subpackages.
package asr

import (
	"context"
	"encoding/json"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/speech"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

// SampleRate is the rate of the mono PCM written to a Session.
const SampleRate = 16000

// The typed errors, shared with the tts package. See package speech.
var (
	ErrAuth        = speech.ErrAuth
	ErrQuota       = speech.ErrQuota
	ErrTimeout     = speech.ErrTimeout
	ErrUnavailable = speech.ErrUnavailable
	ErrRequest     = speech.ErrRequest
	ErrClosed      = speech.ErrClosed
	ErrFinished    = speech.ErrFinished
)

// Error describes one provider failure.
type Error = speech.Error

// Retryable reports whether trying the utterance again may succeed.
func Retryable(err error) bool { return speech.Retryable(err) }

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

// Factory builds a provider from the decrypted JSON of a ProviderCredential.
type Factory = driver.Factory[json.RawMessage, Provider]

var registry = driver.NewRegistry[json.RawMessage, Provider]("asr")

// Register adds a provider under name. It panics on a duplicate.
func Register(name string, f Factory) { registry.Register(name, f) }

// Open builds the provider registered under name.
func Open(ctx context.Context, name string, config json.RawMessage, env driver.Env) (Provider, error) {
	return registry.Open(ctx, name, config, env)
}
