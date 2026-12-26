package text

import (
	"slices"
	"strings"
	"unicode"
)

// SameMeaning reports whether two recognised texts say the same. Case, spacing
// around punctuation and the punctuation itself do not count; where words end,
// numbers, their signs, symbols and a stop after a negation do: "不要停" is not
// "不，要停". When in doubt they differ.
func SameMeaning(a, b string) bool { return slices.Equal(meaning(a), meaning(b)) }

// meaning splits into words, numbers and symbols.
func meaning(s string) []string {
	r := []rune(strings.ToLower(strings.ReplaceAll(s, "’", "'")))
	var out []string
	var word []rune
	stopped := false // punctuation follows a negation
	add := func(token string) {
		if stopped {
			out, stopped = append(out, ","), false
		}
		out = append(out, token)
	}
	flush := func() {
		if len(word) > 0 {
			add(string(word))
			word = word[:0]
		}
	}
	digitAt := func(i int) bool { return i >= 0 && i < len(r) && unicode.IsDigit(r[i]) }
	// digitNext skips spaces.
	digitNext := func(i int) bool {
		for i < len(r) && unicode.IsSpace(r[i]) {
			i++
		}
		return digitAt(i)
	}
	for i, c := range r {
		switch {
		case wide(c):
			flush()
			add(string(c))
		case unicode.IsLetter(c) || unicode.IsNumber(c) || unicode.IsMark(c) || c == '\'':
			word = append(word, c)
		case (c == '.' || c == ',') && digitAt(i-1) && digitAt(i+1):
			word = append(word, c)
		case unicode.IsSymbol(c) || strings.ContainsRune("%‰*/&#@", c) || (c == '-' || c == '−') && digitNext(i+1):
			flush()
			add(string(c))
		default:
			flush()
			// Only what comes after it makes it count: a final text ends in a
			// full stop where the text before it had none.
			stopped = stopped || unicode.IsPunct(c) && negated(out)
		}
	}
	flush()
	return out
}

// negated reports whether the text ends in a negation.
func negated(tokens []string) bool {
	n := len(tokens)
	if n == 0 {
		return false
	}
	switch tokens[n-1] {
	case "不", "别", "別", "没", "沒", "no", "not", "don't":
		return true
	}
	if n == 1 {
		return false
	}
	switch tokens[n-2] + tokens[n-1] {
	case "不要", "没有", "沒有":
		return true
	}
	return false
}
