package service

import (
	"encoding/base64"
	"encoding/hex"
	"net/url"
	"strings"
)

// spellings are the forms a secret may come back in, without regard to case or
// spaces.
func spellings(secret string) []string {
	if strings.TrimSpace(secret) == "" {
		return nil
	}
	out := []string{secret, url.QueryEscape(secret), url.PathEscape(secret)}
	// Encodings of a very short secret would be found all over a sentence.
	if encoded := hex.EncodeToString([]byte(secret)); len(encoded) >= fragment {
		out = append(out, encoded)
	}
	// Encoded together with what stood before it, as in "Bearer <key>" or a
	// sign-in: the base64 depends on where in a group of three bytes it starts.
	for before := range 3 {
		for _, encoding := range []*base64.Encoding{base64.RawStdEncoding, base64.RawURLEncoding} {
			s := encoding.EncodeToString(append(make([]byte, before), secret...))
			// Leave out the characters that carry bytes of the neighbours.
			from, to := []int{0, 2, 3}[before], len(s)
			if (before+len(secret))%3 != 0 {
				to--
			}
			if to-from >= fragment {
				out = append(out, s[from:to])
			}
		}
	}
	return out
}

// loose drops the spaces of s and the case of its ASCII letters, and says where
// each byte that is left stood.
func loose(s string) (string, []int) {
	b, at := make([]byte, 0, len(s)), make([]int, 0, len(s))
	for i := range len(s) {
		c := s[i]
		switch {
		case c == ' ':
			continue
		case 'A' <= c && c <= 'Z':
			c += 'a' - 'A'
		}
		b, at = append(b, c), append(at, i)
	}
	return string(b), at
}
