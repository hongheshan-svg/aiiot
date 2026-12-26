package service

import (
	"strings"
	"unicode"
)

// Reason is why a call to a service failed, in terms an operator can act on.
type Reason string

// The reasons.
const (
	WrongKey     Reason = "wrong_key"
	NoPermission Reason = "no_permission" // no permission for this model or resource
	WrongAddress Reason = "wrong_address"
	Quota        Reason = "quota"
	Network      Reason = "network"
	Timeout      Reason = "timeout"
	Unavailable  Reason = "unavailable" // the service failed or is busy
	Invalid      Reason = "invalid"     // the settings or the request are wrong
	BadResponse  Reason = "bad_response"
	Unsupported  Reason = "unsupported" // for example a language or a voice
	Unknown      Reason = "failed"
	// NotConfigured: nothing is set up that could be called.
	NotConfigured Reason = "not_configured"
)

// Failure is a classified failure of a service that is not a voice vendor.
type Failure struct {
	Reason Reason
	// Message is what the service said, if anything. It is not cleaned: whoever
	// shows it calls Clean.
	Message string
	Err     error
}

func (f *Failure) Error() string {
	s := "service: " + string(f.Reason)
	if f.Err != nil {
		s += ": " + f.Err.Error()
	}
	return s
}

// Unwrap returns the cause.
func (f *Failure) Unwrap() error { return f.Err }

const (
	maxVendorText = 200
	// fragment is the shortest piece of a secret that is looked for: vendors
	// quote parts of a key.
	fragment = 6
)

// Clean makes a service's own words fit to show: the secrets, their other
// spellings and any piece of them replaced, control characters gone, and no
// longer than a sentence or two.
func Clean(message string, secrets ...string) string {
	message = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(message, ""))
	message = strings.Join(strings.Fields(message), " ")
	hidden := make([]bool, len(message))
	// Looked for with spaces and case set aside: a key may come back spelled
	// out or in groups.
	text, at := loose(message)
	mark := func(part string) {
		for from := 0; part != ""; {
			i := strings.Index(text[from:], part)
			if i < 0 {
				return
			}
			start, end := at[from+i], at[from+i+len(part)-1]
			for j := start; j <= end; j++ {
				hidden[j] = true
			}
			from += i + 1
		}
	}
	for _, secret := range secrets {
		for _, spelled := range spellings(secret) {
			s, _ := loose(spelled)
			if len(s) <= fragment {
				mark(s)
				continue
			}
			for i := 0; i+fragment <= len(s); i++ {
				mark(s[i : i+fragment])
			}
		}
	}
	var b strings.Builder
	for i := 0; i < len(message); i++ {
		if !hidden[i] {
			b.WriteByte(message[i])
		} else if i == 0 || !hidden[i-1] {
			b.WriteString("[redacted]")
		}
	}
	out := []rune(strings.ToValidUTF8(b.String(), ""))
	if len(out) > maxVendorText {
		return string(out[:maxVendorText]) + "…"
	}
	return string(out)
}
