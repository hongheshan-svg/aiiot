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
	// AfterSound waits until something other than silence has been written. A
	// session that is finished without any skips the step.
	AfterSound bool
	// Quiet, with AfterSound, also waits for this much silence after it.
	Quiet time.Duration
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
	// Deaf makes a session that was given silence only end with an empty text.
	Deaf bool
	// Live, when set, replaces the steps.
	Live *Live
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

// Hear recognises text only in audio that has sound in it, and ends the
// utterance after a pause, as a vendor would. It stands in for one when real
// devices or the simulator talk to the fake.
func Hear(text string) Script {
	return Script{Deaf: true, Steps: []Step{
		{AfterSound: true, Event: asr.Event{Type: asr.Partial, Text: text}},
		{AfterSound: true, Quiet: pause, Event: asr.Event{Type: asr.EndOfUtterance, Text: text}},
		{AfterFinish: true, Event: asr.Event{Type: asr.Final, Text: text}},
	}}
}

const (
	pause = 600 * time.Millisecond
	// loud is the amplitude above which a sample is sound.
	loud = 1000
)

// Provider hands out the scripts in order, repeating the last one.
type Provider struct {
	// forget is set for a configured provider, which lives as long as the
	// server and has no test to show its sessions to.
	forget   bool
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
	// The settings are {"text": "...", "in_sound": false}. With in_sound the
	// text is only heard in sound, see Hear. With "parts" the session is Live,
	// with lag_ms, end_window_ms, final_delay_ms and jitter_ms.
	asr.Register("fake", "Test recogniser", func(_ context.Context, c provider.Config, _ provider.Env) (asr.Provider, error) {
		var cfg struct {
			Text    string `json:"text"`
			InSound bool   `json:"in_sound"`

			Parts        []string `json:"parts"`
			LagMS        int      `json:"lag_ms"`
			EndWindowMS  int      `json:"end_window_ms"`
			FinalDelayMS int      `json:"final_delay_ms"`
			JitterMS     int      `json:"jitter_ms"`
		}
		if err := provider.DecodeSettings(c.Settings, &cfg); err != nil {
			return nil, err
		}
		if len(cfg.Parts) > 0 {
			ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
			return forgetful(New(Script{Live: &Live{Parts: cfg.Parts, Lag: ms(cfg.LagMS), EndWindow: ms(cfg.EndWindowMS),
				FinalDelay: ms(cfg.FinalDelayMS), Jitter: ms(cfg.JitterMS)}})), nil
		}
		if cfg.InSound {
			return forgetful(New(Hear(cfg.Text))), nil
		}
		return forgetful(New(Say(cfg.Text))), nil
	})
}

func forgetful(p *Provider) *Provider {
	p.forget = true
	return p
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
	if !p.forget {
		p.sessions = append(p.sessions, s)
	}
	script.Steps = slices.Clone(script.Steps)
	if script.Live != nil {
		go s.runLive(*script.Live)
	} else {
		go s.run(script)
	}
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
	heard            bool // some sound has been written
	quiet            int  // silent samples since the last sound
	stretches        int  // of sound, separated by pauses
}

func (s *Session) run(script Script) {
steps:
	for _, step := range script.Steps {
		for {
			s.mu.Lock()
			if step.AfterSound && s.finished && !s.heard {
				s.mu.Unlock()
				continue steps
			}
			ready := s.duration() >= step.AfterAudio && (!step.AfterFinish || s.finished) &&
				(!step.AfterSound || s.heard && samples(s.quiet) >= step.Quiet)
			if script.Deaf && !s.heard && step.Event.Type == asr.Final {
				step.Event.Text = ""
			}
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

func (s *Session) duration() time.Duration { return samples(len(s.pcm)) }

func samples(n int) time.Duration { return time.Duration(n) * time.Second / asr.SampleRate }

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
	for _, v := range pcm {
		if v > loud || v < -loud {
			if !s.heard || samples(s.quiet) >= pauseBetween {
				s.stretches++
			}
			s.heard, s.quiet = true, 0
		} else {
			s.quiet++
		}
	}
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
