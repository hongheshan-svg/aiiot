package text

import (
	"slices"
	"strings"
	"unicode"
)

// SameMeaning reports whether two recognised texts say the same. Case, spacing
// around punctuation and the punctuation itself do not count; where words end,
// numbers, their signs and symbols do. When in doubt they differ.
func SameMeaning(a, b string) bool { return slices.Equal(meaning(a), meaning(b)) }

// meaning splits into words, numbers and symbols.
func meaning(s string) []string {
	r := []rune(strings.ToLower(strings.ReplaceAll(s, "’", "'")))
	var out []string
	var word []rune
	flush := func() {
		if len(word) > 0 {
			out = append(out, string(word))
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
			out = append(out, string(c))
		case unicode.IsLetter(c) || unicode.IsNumber(c) || unicode.IsMark(c) || c == '\'':
			word = append(word, c)
		case (c == '.' || c == ',') && digitAt(i-1) && digitAt(i+1):
			word = append(word, c)
		case unicode.IsSymbol(c) || strings.ContainsRune("%‰*/&#@", c) || (c == '-' || c == '−') && digitNext(i+1):
			flush()
			out = append(out, string(c))
		default:
			flush()
		}
	}
	flush()
	return out
}
