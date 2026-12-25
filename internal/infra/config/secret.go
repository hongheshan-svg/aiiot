package config

import (
	"fmt"
	"io"
	"net/url"
	"strings"
)

const redacted = "[REDACTED]"

// Secret is a string that never prints itself: every fmt verb, slog, JSON and
// YAML render it as "[REDACTED]" (or as empty when it is empty). Call Reveal
// at the single point where the real value is needed.
type Secret string

// Reveal returns the real value.
func (s Secret) Reveal() string { return string(s) }

// String returns the redacted form.
func (s Secret) String() string {
	if s == "" {
		return ""
	}
	return redacted
}

// Format implements fmt.Formatter so that no verb can print the value.
func (s Secret) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, s.String()) }

// MarshalText makes JSON and YAML encoders emit the redacted form.
func (s Secret) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// DSN is a connection string or URL that may embed credentials. It prints with
// user info and query parameters removed, or as "[REDACTED]" when its shape is
// not understood. Call Reveal to get the usable value.
type DSN string

// Reveal returns the real value.
func (d DSN) Reveal() string { return string(d) }

// String returns the redacted form.
func (d DSN) String() string {
	s := string(d)
	if path, _, _ := strings.Cut(s, "?"); strings.HasPrefix(s, "file:") && !strings.Contains(path, "@") {
		return path
	}
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || u.Host == "" {
			return redacted
		}
		out := u.Scheme + "://"
		if u.User != nil { // may be user:password, or a bare NATS token
			out += "REDACTED@"
		}
		return out + u.Host + u.EscapedPath()
	}
	// A plain path or host:port carries no credentials; anything with these
	// characters may ("password=...", "user:pw@host").
	if strings.ContainsAny(s, "=@") {
		return redacted
	}
	return s
}

// Format implements fmt.Formatter so that no verb can print the credentials.
func (d DSN) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, d.String()) }

// MarshalText makes JSON and YAML encoders emit the redacted form.
func (d DSN) MarshalText() ([]byte, error) { return []byte(d.String()), nil }
