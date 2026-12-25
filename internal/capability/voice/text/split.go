package text

import (
	"slices"
	"strings"
	"unicode"
)

// Limits in units of Width.
const (
	// minWidth joins fragments such as "Oh!" with what follows, because many
	// tiny requests make speech choppy.
	minWidth = 10
	// firstClause lets the first piece end at a comma: the child waits for it.
	firstClause = 14
	// clauseWidth is how much must stand before a comma that a long sentence
	// may be cut at.
	clauseWidth = 24
	// maxWidth cuts a sentence that does not end. It bounds the audio of one
	// piece to roughly 20 seconds.
	maxWidth = 160
)

// Splitter cuts a stream of text into pieces to be spoken. The first piece is
// released as early as possible, later ones are whole sentences. Line breaks
// always end a piece. The zero value is ready to use.
type Splitter struct {
	buf     []rune
	started bool
}

// Write adds text and returns the pieces that are now complete.
func (s *Splitter) Write(delta string) []string {
	s.buf = append(s.buf, []rune(delta)...)
	return s.take(false)
}

// Flush returns what is left at the end of the text.
func (s *Splitter) Flush() []string {
	out := s.take(true)
	s.buf = nil
	return out
}

func (s *Splitter) take(final bool) []string {
	var out []string
	for {
		// Punctuation that trails the previous piece belongs to nothing.
		drop := 0
		for drop < len(s.buf) && (unicode.IsSpace(s.buf[drop]) || closer(s.buf[drop]) || immediateEnd(s.buf[drop])) {
			drop++
		}
		s.buf = s.buf[drop:]
		end := s.end(final)
		if end <= 0 {
			return out
		}
		piece := strings.TrimSpace(string(s.buf[:end]))
		s.buf = slices.Clone(s.buf[end:])
		if piece != "" {
			out = append(out, piece)
			s.started = s.started || Speakable(piece)
		}
	}
}

// end returns the length of the next piece, or 0 when more text is needed.
func (s *Splitter) end(final bool) int {
	width, clause, space := 0, 0, 0
	for i, r := range s.buf {
		last := i == len(s.buf)-1
		var next rune
		if !last {
			next = s.buf[i+1]
		}
		width += runeWidth(r)
		switch {
		case r == '\n':
			return i + 1
		case unicode.IsSpace(r):
			space = i + 1
		case sentenceEnd(s.buf, i, next, last, final):
			if !s.started && width > 0 || width >= minWidth {
				return s.closers(i + 1)
			}
		case clauseEnd(s.buf, i, next, last):
			if width >= clauseWidth {
				clause = i + 1
			}
			if !s.started && width >= firstClause && r != '、' {
				return s.closers(i + 1)
			}
		}
		if width > maxWidth {
			switch {
			case clause > 0:
				return clause
			case space > 0:
				return space
			}
			return i + 1
		}
	}
	if final {
		return len(s.buf)
	}
	return 0
}

// closers extends a piece over closing quotes and repeated marks: ?!, 。”.
func (s *Splitter) closers(end int) int {
	for end < len(s.buf) && (closer(s.buf[end]) || immediateEnd(s.buf[end]) || strings.ContainsRune(".!?", s.buf[end])) {
		end++
	}
	return end
}

func closer(r rune) bool { return strings.ContainsRune(`"'”’)）」』】》〉]*_`, r) }

// immediateEnd are marks that end a sentence whatever follows.
func immediateEnd(r rune) bool { return strings.ContainsRune("。！？｡؟۔।॥", r) }

func sentenceEnd(buf []rune, i int, next rune, last, final bool) bool {
	r := buf[i]
	if immediateEnd(r) {
		return true
	}
	if r != '.' && r != '!' && r != '?' {
		return false
	}
	if last && !final {
		return false // "3." may become "3.5", and a quote may follow
	}
	if !last && !unicode.IsSpace(next) && !closer(next) && !wide(next) {
		return false // decimals, URLs, file names, ellipses
	}
	return r != '.' || !abbreviation(buf[:i])
}

func clauseEnd(buf []rune, i int, next rune, last bool) bool {
	switch buf[i] {
	case '，', '、', '；', '：', '…', '—', '،', '؛':
		return true
	case ',', ';', ':':
		return !last && (unicode.IsSpace(next) || wide(next)) // not 1,000 or 12:30
	}
	return false
}

var abbreviations = map[string]bool{
	"mr": true, "mrs": true, "ms": true, "dr": true, "prof": true, "sr": true, "jr": true, "st": true, "mt": true,
	"vs": true, "etc": true, "approx": true, "dept": true, "fig": true, "inc": true, "ltd": true,
	"jan": true, "feb": true, "aug": true, "sept": true, "oct": true, "nov": true, "dec": true,
	"sra": true, "dra": true, "mme": true, "mlle": true, "bzw": true, "usw": true, "ca": true, "nr": true,
}

// abbreviation reports whether the full stop after before does not end a
// sentence: "Dr.", "e.g.", "J. K.", and the number of a list item.
func abbreviation(before []rune) bool {
	start := len(before)
	for start > 0 && !unicode.IsSpace(before[start-1]) && !strings.ContainsRune("(（\"“", before[start-1]) {
		start--
	}
	word := string(before[start:])
	if word == "" {
		return false
	}
	if strings.TrimLeft(word, "*_#-") == "" {
		return false
	}
	if len(word) <= 3 && strings.Trim(word, "0123456789") == "" {
		return strings.TrimSpace(strings.Trim(string(before[:start]), "*_#- ")) == ""
	}
	letters := []rune(word)
	if len(letters) == 1 {
		return unicode.IsLetter(letters[0]) && letters[0] != 'I' && !wide(letters[0])
	}
	if strings.Contains(word, ".") { // e.g. a.m. U.S.
		return strings.IndexFunc(word, unicode.IsDigit) < 0 && !strings.Contains(word, "..")
	}
	return abbreviations[strings.ToLower(word)]
}
