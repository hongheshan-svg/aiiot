package text

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	image    = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	link     = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	address  = regexp.MustCompile(`(?i)<?\b(?:https?://|www\.)[^\s，。！？；、）》」]+`)
	tag      = regexp.MustCompile(`</?[a-zA-Z][^<>]*>`)
	prefix   = regexp.MustCompile(`^(?:#{1,6}\s+|>\s*|[-*+•·]\s+)+`)
	times    = regexp.MustCompile(`(\d)\s*\*\s*(\d)`)
	ellipsis = regexp.MustCompile(`\.{3,}`)
)

// Cleaner removes from pieces what should not be read aloud: Markdown, code
// blocks, addresses and emoji. It takes the pieces of one text in order,
// because a code block spans several. The zero value is ready to use.
type Cleaner struct{ code bool }

// Clean returns the speakable part of a piece, or "".
func (c *Cleaner) Clean(piece string) string {
	piece = strings.TrimSpace(piece)
	if strings.HasPrefix(piece, "```") || strings.HasPrefix(piece, "~~~") {
		// An opening and closing fence on one line cancel out.
		if strings.Count(piece, piece[:3])%2 == 1 {
			c.code = !c.code
		}
		return ""
	}
	if c.code {
		return ""
	}
	s := image.ReplaceAllString(piece, " ")
	s = link.ReplaceAllString(s, "$1")
	s = address.ReplaceAllString(s, " ")
	s = tag.ReplaceAllString(s, " ")
	s = prefix.ReplaceAllString(s, "")
	s = times.ReplaceAllString(s, "$1 × $2")
	s = ellipsis.ReplaceAllString(s, "…")
	s = strings.ReplaceAll(s, "~~", "")
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '*' || r == '`' || invisible(r):
			return -1
		case r == '_' || r == '|' || r == '\\' || pictograph(r) || unicode.IsSpace(r):
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimLeft(s, ` "'”’)）」』】》,，。.!?！？、;；:：`)
	// The spaces that emoji leave before punctuation.
	for _, p := range []string{"!", "?", ".", ",", "！", "？", "。", "，"} {
		s = strings.ReplaceAll(s, " "+p, p)
	}
	if !Speakable(s) {
		return ""
	}
	return s
}

// invisible are the characters that modify emoji.
func invisible(r rune) bool {
	return r == 0x200D || r == 0x20E3 || r >= 0xFE00 && r <= 0xFE0F || r >= 0x1F3FB && r <= 0x1F3FF || r >= 0xE0020 && r <= 0xE007F
}

// pictograph reports emoji, dingbats and arrows, but not signs that have a
// reading, such as ℃.
func pictograph(r rune) bool {
	switch {
	case r >= 0x1F000 && r <= 0x1FAFF, r >= 0x2600 && r <= 0x27BF, r >= 0x2B00 && r <= 0x2BFF,
		r >= 0x2190 && r <= 0x21FF, r >= 0x2300 && r <= 0x23FF, r >= 0x25A0 && r <= 0x25FF, r == 0x3030, r == 0x303D:
		return true
	}
	return false
}
