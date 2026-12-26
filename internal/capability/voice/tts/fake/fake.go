// Package fake is a deterministic speech synthesiser for tests: the audio of a
// piece of text lasts in proportion to its length. Importing it registers
// "fake".
package fake

import (
	"context"
	"io"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speech"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
)

const (
	// DefaultPerChar is the audio length of one character.
	DefaultPerChar = 200 * time.Millisecond
	chunk          = 100 * time.Millisecond
	amplitude      = 1000
	toneHz         = 500
)

// Script is the behaviour of the fake's sessions.
type Script struct {
	// PerChar is the audio length of one character; zero means DefaultPerChar.
	PerChar time.Duration
	// Delay is waited before each segment, ChunkDelay before each audio event.
	Delay, ChunkDelay time.Duration
	// Jitter varies Delay by up to this much either way.
	Jitter time.Duration
	// OpenErr fails Open.
	OpenErr error
	// Err ends the session on reaching the piece with index FailAt.
	Err    error
	FailAt int
}

// Provider records its sessions.
type Provider struct {
	forget   bool // a configured provider keeps no sessions
	mu       sync.Mutex
	script   Script
	sessions []*Session
	account  *Account
}

// New returns a provider following script; the zero Script just speaks.
func New(script Script) *Provider {
	if script.PerChar == 0 {
		script.PerChar = DefaultPerChar
	}
	return &Provider{script: script, account: &Account{voices: map[string]*fakeVoice{}}}
}

func init() {
	// The settings are {"per_char_ms": 200, "delay_ms": 0}.
	tts.Register("fake", func(_ context.Context, c provider.Config, _ provider.Env) (tts.Provider, error) {
		var cfg struct {
			PerCharMS int `json:"per_char_ms"`
			DelayMS   int `json:"delay_ms"`
			JitterMS  int `json:"jitter_ms"`
			// Cloning: the name of the account, how long a voice takes,
			// and whether speaker ids have to be entered.
			CloneAccount string `json:"clone_account"`
			CloneMS      int    `json:"clone_ms"`
			CloneSlots   bool   `json:"clone_slots"`
			CloneFail    string `json:"clone_fail"`
			// CloneUnknown are speaker ids the account does not know.
			CloneUnknown []string `json:"clone_unknown"`
		}
		if err := provider.DecodeSettings(c.Settings, &cfg); err != nil {
			return nil, err
		}
		p := New(Script{
			PerChar: time.Duration(cfg.PerCharMS) * time.Millisecond,
			Delay:   time.Duration(cfg.DelayMS) * time.Millisecond,
			Jitter:  time.Duration(cfg.JitterMS) * time.Millisecond,
		})
		p.forget = true
		p.account = AccountNamed(cfg.CloneAccount)
		if cfg.CloneMS > 0 || cfg.CloneSlots || cfg.CloneFail != "" {
			unknown := map[string]bool{}
			for _, id := range cfg.CloneUnknown {
				unknown[id] = true
			}
			p.account.Set(CloneScript{Training: time.Duration(cfg.CloneMS) * time.Millisecond,
				Slots: cfg.CloneSlots, Fail: cfg.CloneFail, Unusable: unknown})
		}
		return p, nil
	})
}

// Sessions returns the sessions opened so far.
func (p *Provider) Sessions() []*Session {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.sessions)
}

// Open implements tts.Provider. Any voice and language are accepted and
// recorded in the session's Options.
func (p *Provider) Open(ctx context.Context, opts tts.Options) (tts.Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, provider.ContextError("fake", err)
	}
	if p.script.OpenErr != nil {
		return nil, p.script.OpenErr
	}
	if opts.SampleRate <= 0 {
		return nil, &provider.Error{Kind: provider.KindInvalidRequest, Provider: "fake", Message: "no sample rate"}
	}
	s := &Session{Options: opts, stream: speech.NewStream[tts.Event](ctx, "fake", nil), changed: make(chan struct{}, 1)}
	p.mu.Lock()
	if !p.forget {
		p.sessions = append(p.sessions, s)
	}
	p.mu.Unlock()
	go s.run(p.script)
	return s, nil
}

// Session records what was written to it.
type Session struct {
	Options tts.Options

	stream  *speech.Stream[tts.Event]
	changed chan struct{}

	mu               sync.Mutex
	texts            []string
	chars            int
	finished, closed bool
}

func (s *Session) run(script Script) {
	s.stream.End(s.speak(script))
}

func (s *Session) wait(d time.Duration) bool {
	select {
	case <-time.After(d):
		return true
	case <-s.stream.Done():
		return false
	}
}

func (s *Session) speak(script Script) error {
	for index := 0; ; {
		s.mu.Lock()
		var text string
		have, finished := index < len(s.texts), s.finished
		if have {
			text = s.texts[index]
		}
		s.mu.Unlock()
		if !have {
			if finished {
				return io.EOF
			}
			select {
			case <-s.changed:
				continue
			case <-s.stream.Done():
				return speech.ErrClosed
			}
		}
		delay := script.Delay
		if script.Jitter > 0 {
			delay = max(delay-script.Jitter+rand.N(2*script.Jitter), 0)
		}
		if !s.wait(delay) {
			return speech.ErrClosed
		}
		if script.Err != nil && index == script.FailAt {
			return script.Err
		}
		if !s.stream.Emit(tts.Event{Type: tts.Segment, Index: index, Text: text}) {
			return speech.ErrClosed
		}
		n := utf8.RuneCountInString(text)
		s.mu.Lock()
		s.chars += n
		s.mu.Unlock()

		total := samples(time.Duration(n)*script.PerChar, s.Options.SampleRate)
		step := max(samples(chunk, s.Options.SampleRate), 1)
		half := max(s.Options.SampleRate/toneHz/2, 1)
		for at := 0; at < total; at += step {
			pcm := make([]int16, min(step, total-at))
			for i := range pcm {
				pcm[i] = amplitude
				if (at+i)/half%2 == 1 {
					pcm[i] = -amplitude
				}
			}
			if !s.wait(script.ChunkDelay) || !s.stream.Emit(tts.Event{Type: tts.Audio, Index: index, PCM: pcm}) {
				return speech.ErrClosed
			}
		}
		index++
	}
}

func samples(d time.Duration, rate int) int {
	return int(int64(d) * int64(rate) / int64(time.Second))
}

func (s *Session) notify() {
	select {
	case s.changed <- struct{}{}:
	default:
	}
}

// Write implements tts.Session.
func (s *Session) Write(text string) error {
	if err := s.stream.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished {
		return speech.ErrFinished
	}
	if strings.TrimSpace(text) != "" {
		s.texts = append(s.texts, text)
		s.notify()
	}
	return nil
}

// Finish implements tts.Session.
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

// Recv implements tts.Session.
func (s *Session) Recv() (tts.Event, error) { return s.stream.Recv() }

// Usage implements tts.Session.
func (s *Session) Usage() tts.Usage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return tts.Usage{Characters: s.chars}
}

// Close implements tts.Session.
func (s *Session) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	return s.stream.Close()
}

// Texts returns the pieces written.
func (s *Session) Texts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.texts)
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
