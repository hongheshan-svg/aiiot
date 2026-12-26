// Package wakecheck looks a second time, on the server, at the audio in which
// a toy heard its wake word. The verdict is only counted: it never stops a
// wake-up and nothing waits for it.
package wakecheck

import (
	"context"
	"errors"
	"io"
	"strings"
	"unicode"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
)

// Request is one wake-up to look at.
type Request struct {
	// PCM is mono audio at asr.SampleRate that ends with the wake word.
	PCM []int16
	// Phrase is what the device says it listens for.
	Phrase   string
	Language string
	// ASR is the recogniser configured for the conversation; a Checker that
	// does without ignores it.
	ASR asr.Provider
}

// Result is the verdict.
type Result struct {
	Accepted bool
	// Recognition is what a vendor bills for the check.
	Recognition asr.Usage
}

// Checker is safe for concurrent use. Its Result carries the usage even when it
// returns an error.
type Checker interface {
	Check(ctx context.Context, r Request) (Result, error)
}

var errNothingToCompare = errors.New("wakecheck: no phrase or no recogniser")

// Recognized accepts a wake-up if the recogniser hears the phrase in the audio.
// It compares letters, not sounds: a homophone counts as another word, except
// that one letter in four may differ. So its rejections are a hint and no
// more, least of all for one short word said by a child.
type Recognized struct{}

// Check implements Checker.
func (Recognized) Check(ctx context.Context, r Request) (Result, error) {
	var out Result
	phrase := letters(r.Phrase)
	if len(phrase) == 0 || r.ASR == nil || len(r.PCM) == 0 {
		return out, errNothingToCompare
	}
	s, err := r.ASR.Open(ctx, asr.Options{Language: r.Language})
	if err != nil {
		return out, err
	}
	defer s.Close()
	// Beside reading: a vendor may answer before it has taken all the audio.
	written := make(chan error, 1)
	go func() {
		err := s.Write(r.PCM)
		if err == nil {
			err = s.Finish()
		}
		written <- err
	}()
	heard := ""
	for {
		ev, err := s.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			out.Recognition = s.Usage()
			_ = s.Close()
			<-written
			return out, err
		}
		if ev.Text != "" {
			heard = ev.Text
		}
		if ev.Type == asr.Final {
			break
		}
	}
	<-written
	out.Recognition = s.Usage()
	out.Accepted = contains(letters(heard), phrase)
	return out, nil
}

// letters keeps what is pronounced, in lower case.
func letters(s string) []rune {
	return []rune(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s))
}

// contains reports whether some part of text is phrase with at most one edit in
// four letters.
func contains(text, phrase []rune) bool {
	allowed := len(phrase) / 4
	// The edit distance of phrase to the best substring of text: the first row
	// is zero, so that a match may start anywhere.
	row := make([]int, len(text)+1)
	for i, p := range phrase {
		diagonal := row[0]
		row[0] = i + 1
		for j, t := range text {
			cost := diagonal
			if p != t {
				cost++
			}
			diagonal = row[j+1]
			row[j+1] = min(cost, diagonal+1, row[j]+1)
		}
	}
	best := row[0]
	for _, v := range row {
		best = min(best, v)
	}
	return best <= allowed
}
