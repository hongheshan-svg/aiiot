// Package text turns the stream of a language model into pieces that a speech
// synthesiser should say: it splits sentences, removes what cannot be read
// aloud and reads the mood from emoji. It knows nothing about the pipeline.
package text

import (
	"strings"
	"unicode"
)

// wide reports a script written without spaces between words, one character of
// which takes about as long to say as two or more Latin letters.
func wide(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Bopomofo)
}

// Width estimates how long text takes to say: 2 per CJK character, 1 per other
// letter or digit, nothing for the rest.
func Width(s string) int {
	n := 0
	for _, r := range s {
		n += runeWidth(r)
	}
	return n
}

func runeWidth(r rune) int {
	switch {
	case wide(r):
		return 2
	case unicode.IsLetter(r) || unicode.IsNumber(r):
		return 1
	}
	return 0
}

// Speakable reports whether there is anything to say in s.
func Speakable(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) })
}

// Normalize reduces s to lower-case letters and digits, for comparing what was
// heard with what was said.
func Normalize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// Join appends a piece to a text, with a space unless a CJK character or
// existing white space makes one unnecessary.
func Join(a, b string) string {
	if a == "" || b == "" {
		return a + b
	}
	last, first := []rune(a), []rune(b)[0]
	l := last[len(last)-1]
	if unicode.IsSpace(l) || unicode.IsSpace(first) || wide(l) || wide(first) || strings.ContainsRune("。！？，、；：…”’」』）》", l) {
		return a + b
	}
	return a + " " + b
}

// Prefix returns about the first part (0 to 1) of s, ending at a word.
func Prefix(s string, part float64) string {
	if part >= 1 {
		return s
	}
	limit := int(float64(Width(s)) * part)
	if limit <= 0 {
		return ""
	}
	n, end := 0, 0
	for i, r := range s {
		if n >= limit && (wide(r) || !unicode.IsLetter(r) && !unicode.IsNumber(r)) {
			end = i
			break
		}
		if wide(r) || unicode.IsSpace(r) {
			end = i // a place to cut if the limit falls inside the next word
		}
		n += runeWidth(r)
	}
	return strings.TrimSpace(s[:end])
}
