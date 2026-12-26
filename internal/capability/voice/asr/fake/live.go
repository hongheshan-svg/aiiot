package fake

import (
	"io"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speech"
)

// Live makes a session behave like a recogniser that sends text as it goes, for
// measuring latency: the text grows with each stretch of sound, its last words
// come Lag after the sound, the end of the utterance after EndWindow of silence
// and the final text FinalDelay after Finish.
type Live struct {
	// Parts is what is heard: one more of them with each stretch of sound, of
	// which the first half is there at once.
	Parts      []string
	Lag        time.Duration
	EndWindow  time.Duration
	FinalDelay time.Duration
	// Jitter varies Lag and FinalDelay by up to this much either way.
	Jitter time.Duration
}

// pauseBetween is the silence that separates two stretches of sound.
const pauseBetween = 200 * time.Millisecond

func vary(d, jitter time.Duration) time.Duration {
	if jitter <= 0 {
		return d
	}
	return max(d-jitter+rand.N(2*jitter), 0)
}

func (s *Session) runLive(l Live) {
	lag, final := vary(l.Lag, l.Jitter), vary(l.FinalDelay, l.Jitter)
	text, stretch, full, ended := "", 0, 0, 0
	// heard is the text of the first n stretches.
	heard := func(n int) string { return strings.Join(l.Parts[:min(n, len(l.Parts))], "") }
	emit := func(t asr.EventType, said string) bool {
		text = said
		return s.stream.Emit(asr.Event{Type: t, Text: said})
	}
	for {
		s.mu.Lock()
		n, quiet, finished, spoke := s.stretches, samples(s.quiet), s.finished, s.heard
		s.mu.Unlock()
		ok := true
		switch {
		case finished:
			select {
			case <-time.After(final):
			case <-s.stream.Done():
				s.stream.End(speech.ErrClosed)
				return
			}
			said := ""
			if spoke {
				said = heard(n)
			}
			emit(asr.Event{Type: asr.Final}.Type, said)
			s.stream.End(io.EOF)
			return
		case n > stretch:
			stretch = n
			part := []rune(heard(n))[len([]rune(heard(n-1))):]
			ok = emit(asr.Partial, heard(n-1)+string(part[:(len(part)+1)/2]))
		case stretch > full && quiet >= lag:
			full = stretch
			if heard(full) != text {
				ok = emit(asr.Partial, heard(full))
			}
		case full > ended && quiet >= l.EndWindow:
			ended = full
			ok = emit(asr.EndOfUtterance, text)
		default:
			select {
			case <-s.changed:
			case <-s.stream.Done():
				s.stream.End(speech.ErrClosed)
				return
			}
		}
		if !ok {
			s.stream.End(speech.ErrClosed)
			return
		}
	}
}
