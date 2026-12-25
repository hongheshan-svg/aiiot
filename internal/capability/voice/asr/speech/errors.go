// Package speech holds what speech recognition and synthesis share: the typed
// errors a provider reports and the event stream behind their sessions. It
// lives below asr because both asr and tts use it.
package speech

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// The kinds of provider failure. Match them with errors.Is. Cancellation is not
// among them: a session whose context ends reports the context's error.
var (
	// ErrAuth means the vendor rejected the credentials or the access to a
	// resource or voice. Retrying cannot help.
	ErrAuth = errors.New("speech: not authorised by the vendor")
	// ErrQuota means a quota is used up or a rate or concurrency limit hit.
	ErrQuota = errors.New("speech: quota or rate limit exceeded")
	// ErrTimeout means the vendor, or the audio sent to it, took too long.
	ErrTimeout = errors.New("speech: timeout")
	// ErrUnavailable means the vendor is unreachable, broke the connection or
	// failed internally.
	ErrUnavailable = errors.New("speech: vendor unavailable")
	// ErrRequest means the request itself is wrong: a bad parameter, voice or
	// audio format. Retrying the same request cannot help.
	ErrRequest = errors.New("speech: invalid request")

	// ErrClosed is returned by a session after Close.
	ErrClosed = errors.New("speech: session closed")
	// ErrFinished is returned by Write after Finish.
	ErrFinished = errors.New("speech: write after Finish")
)

// Error describes one provider failure. It never carries secrets.
type Error struct {
	// Kind is one of the Err* kinds above.
	Kind error
	// Provider names the provider, for example "doubao".
	Provider string
	// Code is the vendor's status code, or an HTTP status; zero if none.
	Code int
	// Message is the vendor's or the client's description.
	Message string
	// LogID is the vendor's request trace id, for support requests.
	LogID string
	// Err is the underlying error, if any.
	Err error
}

func (e *Error) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %v", e.Provider, e.Kind)
	if e.Code != 0 {
		fmt.Fprintf(&b, " (code %d)", e.Code)
	}
	if e.Message != "" {
		b.WriteString(": " + e.Message)
	}
	if e.Err != nil {
		b.WriteString(": " + e.Err.Error())
	}
	if e.LogID != "" {
		b.WriteString(" [logid " + e.LogID + "]")
	}
	return b.String()
}

// Unwrap exposes both the kind and the underlying error to errors.Is and As.
// An underlying io.EOF is withheld: a broken connection must never match the
// io.EOF with which a session reports its normal end.
func (e *Error) Unwrap() []error {
	if e.Err == nil || errors.Is(e.Err, io.EOF) {
		return []error{e.Kind}
	}
	return []error{e.Kind, e.Err}
}

// Retryable reports whether the same request may succeed if tried again soon.
// Quota errors are excluded: back off or apologise.
func Retryable(err error) bool {
	return errors.Is(err, ErrTimeout) || errors.Is(err, ErrUnavailable)
}
