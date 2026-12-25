// Package fake is a scripted speech recogniser for tests. Importing it
// registers "fake".
package fake

import (
	"context"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speech"
)

// Step is one thing the fake does, after the previous step.
type Step struct {
	// AfterAudio waits until this much audio, in total, has been written.
	AfterAudio time.Duration
	// AfterFinish waits for Finish.
	AfterFinish bool
	// Delay is waited once the conditions above hold.
	Delay time.Duration
	// Event is delivered unless Err is set.
	Event asr.Event
	// Err ends the session with this error.
	Err error
}

// Script is the behaviour of one session. A session ends with io.EOF after a
// Final event, and stays open if its steps run out without one.
type Script struct {
	OpenErr error
	Steps   []Step
}

// Say recognises text: a partial result with the first audio, then after
// Finish the final one.
func Say(text string) Script {
	return Script{Steps: []Step{
		{AfterAudio: time.Millisecond, Event: asr.Event{Type: asr.Partial, Text: text}},
		{AfterFinish: true, Event: asr.Event{Type: asr.Final, Text: text}},
	}}
}

// SayAndStop is Say with the vendor detecting the end of the utterance once
// after audio has been written.
func SayAndStop(text string, after time.Duration) Script {
	s := Say(text)
	s.Steps = slices.Insert(s.Steps, 1, Step{AfterAudio: after, Event: asr.Event{Type: asr.EndOfUtterance, Text: text}})
	return s
}

// Provider hands out the scripts in order, repeating the last one.
type Provider struct {
	mu       sync.Mutex
	scripts  []Script
	opened   int
	sessions []*Session
}

// New returns a provider. Without scripts it recognises nothing: Final is
// empty.
func New(scripts ...Script) *Provider {
	if len(scripts) == 0 {
		scripts = []Script{{Steps: []Step{{AfterFinish: true, Event: asr.Event{Type: asr.Final}}}}}
	}
	return &Provider{scripts: scripts}
}

func init() {
	// The settings are {"text": "..."}.
	asr.Register("fake", func(_ context.Context, c provider.Config, _ provider.Env) (asr.Provider, error) {
		var cfg struct {
			Text string `json:"text"`
		}
		if err := provider.DecodeSettings(c.Settings, &cfg); err != nil {
			return nil, err
		}
		return New(Say(cfg.Text)), nil
	})
}

// Sessions returns the sessions opened so far.
func (p *Provider) Sessions() []*Session {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.sessions)
}

// Open implements asr.Provider. Any language is accepted and recorded in the
// session's Options.
func (p *Provider) Open(ctx context.Context, opts asr.Options) (asr.Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, provider.ContextError("fake", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	script := p.scripts[min(p.opened, len(p.scripts)-1)]
	p.opened++
	if script.OpenErr != nil {
		return nil, script.OpenErr
	}
	s := &Session{Options: opts, stream: speech.NewStream[asr.Event](ctx, "fake", nil), changed: make(chan struct{}, 1)}
	p.sessions = append(p.sessions, s)
	go s.run(slices.Clone(script.Steps))
	return s, nil
}

// Session records what was written to it.
type Session struct {
	Options asr.Options

	stream  *speech.Stream[asr.Event]
	changed chan struct{}

	mu               sync.Mutex
	pcm              []int16
	finished, closed bool
}

func (s *Session) run(steps []Step) {
	for _, step := range steps {
		for {
			s.mu.Lock()
			ready := s.duration() >= step.AfterAudio && (!step.AfterFinish || s.finished)
			// Finish ends the wait for audio that can no longer come.
			skip := !ready && s.finished && !step.AfterFinish
			s.mu.Unlock()
			if ready || skip {
				break
			}
			select {
			case <-s.changed:
			case <-s.stream.Done():
				s.stream.End(speech.ErrClosed)
				return
			}
		}
		select {
		case <-time.After(step.Delay):
		case <-s.stream.Done():
			s.stream.End(speech.ErrClosed)
			return
		}
		if step.Err != nil {
			s.stream.End(step.Err)
			return
		}
		if !s.stream.Emit(step.Event) {
			s.stream.End(speech.ErrClosed)
			return
		}
		if step.Event.Type == asr.Final {
			s.stream.End(io.EOF)
			return
		}
	}
	<-s.stream.Done()
	s.stream.End(speech.ErrClosed)
}

func (s *Session) duration() time.Duration {
	return time.Duration(len(s.pcm)) * time.Second / asr.SampleRate
}

func (s *Session) notify() {
	select {
	case s.changed <- struct{}{}:
	default:
	}
}

// Write implements asr.Session.
func (s *Session) Write(pcm []int16) error {
	if err := s.stream.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished {
		return speech.ErrFinished
	}
	s.pcm = append(s.pcm, pcm...)
	s.notify()
	return nil
}

// Finish implements asr.Session.
func (s *Session) Finish() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished {
		return nil
	}
	if err := s.stream.Err(); err != nil {
		return err
	}
	s.finished = true
	s.notify()
	return nil
}

// Recv implements asr.Session.
func (s *Session) Recv() (asr.Event, error) { return s.stream.Recv() }

// Usage implements asr.Session.
func (s *Session) Usage() asr.Usage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return asr.Usage{Audio: s.duration()}
}

// Close implements asr.Session.
func (s *Session) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	return s.stream.Close()
}

// Audio returns everything written.
func (s *Session) Audio() []int16 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.pcm)
}

// Finished reports whether Finish was called.
func (s *Session) Finished() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.finished
}

// Closed reports whether Close was called.
func (s *Session) Closed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}
