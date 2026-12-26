package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ErrorKind classifies a failure.
type ErrorKind int

// Error kinds.
const (
	// KindUnavailable covers server errors, network failures and streams that
	// ended early.
	KindUnavailable ErrorKind = iota
	// KindAuth means the credential was rejected or lacks permission.
	KindAuth
	// KindRateLimited means a rate or concurrency limit, a used-up quota or an
	// unpaid balance.
	KindRateLimited
	// KindTimeout means a deadline passed or a stream stalled.
	KindTimeout
	// KindOverloaded means the vendor is out of capacity.
	KindOverloaded
	// KindInvalidRequest means the request or the configuration is wrong.
	KindInvalidRequest
	// KindBadResponse means the vendor sent something that cannot be used.
	KindBadResponse
	// KindUnsupportedLanguage means the provider, or the chosen voice, cannot
	// recognise or speak the requested language.
	KindUnsupportedLanguage
)

// Sentinels for errors.Is, one per ErrorKind. A cancelled context is not a
// failure of the provider and is reported as context.Canceled.
var (
	ErrUnavailable         = errors.New("provider: unavailable")
	ErrAuth                = errors.New("provider: bad credentials")
	ErrRateLimited         = errors.New("provider: rate limit or quota exceeded")
	ErrTimeout             = errors.New("provider: timeout")
	ErrOverloaded          = errors.New("provider: overloaded")
	ErrInvalidRequest      = errors.New("provider: invalid request")
	ErrBadResponse         = errors.New("provider: bad response")
	ErrUnsupportedLanguage = errors.New("provider: unsupported language")
)

var sentinels = [...]error{
	KindUnavailable:         ErrUnavailable,
	KindAuth:                ErrAuth,
	KindRateLimited:         ErrRateLimited,
	KindTimeout:             ErrTimeout,
	KindOverloaded:          ErrOverloaded,
	KindInvalidRequest:      ErrInvalidRequest,
	KindBadResponse:         ErrBadResponse,
	KindUnsupportedLanguage: ErrUnsupportedLanguage,
}

func (k ErrorKind) sentinel() error {
	if k < 0 || int(k) >= len(sentinels) {
		return ErrUnavailable
	}
	return sentinels[k]
}

// Error is a failure of a provider. It never contains the credential.
type Error struct {
	Kind     ErrorKind
	Provider string
	// Status is the HTTP status, or 0 if there was none.
	Status int
	// Code is the vendor's error code or type.
	Code    string
	Message string
	// LogID is the vendor's trace id of the request, for support.
	LogID string
	// Err is the underlying cause, if any.
	Err error
}

func (e *Error) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s", e.Kind.sentinel(), e.Provider)
	if e.Status != 0 {
		fmt.Fprintf(&b, ", status %d", e.Status)
	}
	if e.Code != "" {
		fmt.Fprintf(&b, ", code %s", e.Code)
	}
	b.WriteByte(')')
	// Errors are logged. About a rejected key a vendor may quote it, in a way
	// that cleaning does not recognise: our reason and its code are enough.
	rejected := e.Kind == KindAuth || e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden
	if !rejected && e.Message != "" {
		b.WriteString(": " + e.Message)
	}
	if !rejected && e.Err != nil {
		b.WriteString(": " + e.Err.Error())
	}
	if e.LogID != "" {
		b.WriteString(" [logid " + e.LogID + "]")
	}
	return b.String()
}

// Unwrap returns the underlying cause. An io.EOF is withheld: a broken
// connection must never match the io.EOF with which a session reports its
// normal end.
func (e *Error) Unwrap() error {
	if errors.Is(e.Err, io.EOF) {
		return nil
	}
	return e.Err
}

// Is matches the sentinel of the error's kind.
func (e *Error) Is(target error) bool { return target == e.Kind.sentinel() }

// Retryable reports whether the same request may succeed if tried again soon.
// Rate limits and quotas are excluded: back off or apologise.
func Retryable(err error) bool {
	return errors.Is(err, ErrUnavailable) || errors.Is(err, ErrTimeout) || errors.Is(err, ErrOverloaded)
}

// ContextError is what a provider reports when the caller's context ended: a
// passed deadline is a timeout, which still matches context.DeadlineExceeded,
// and anything else is returned unchanged.
func ContextError(providerName string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{Kind: KindTimeout, Provider: providerName, Err: err}
	}
	return err
}

// KindForStatus maps an HTTP status to an error kind.
func KindForStatus(status int) ErrorKind {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return KindAuth
	case http.StatusPaymentRequired, http.StatusTooManyRequests:
		return KindRateLimited
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		return KindTimeout
	case http.StatusServiceUnavailable, 529:
		return KindOverloaded
	}
	if status >= 400 && status < 500 {
		return KindInvalidRequest
	}
	return KindUnavailable
}
