package llm

import (
	"errors"
	"fmt"
	"strings"
)

// ErrorKind classifies a failed turn.
type ErrorKind int

// Error kinds.
const (
	// KindUnavailable covers server errors, network failures and streams that
	// ended early.
	KindUnavailable ErrorKind = iota
	// KindAuth means the credential was rejected or lacks permission.
	KindAuth
	// KindRateLimited means a rate limit, quota or unpaid balance.
	KindRateLimited
	// KindTimeout means a deadline passed or the stream stalled.
	KindTimeout
	// KindOverloaded means the vendor is out of capacity.
	KindOverloaded
	// KindInvalidRequest means the request or the configuration is wrong.
	KindInvalidRequest
	// KindBadResponse means the vendor sent something that cannot be used.
	KindBadResponse
)

// Sentinels for errors.Is, one per ErrorKind.
var (
	ErrUnavailable    = errors.New("llm: unavailable")
	ErrAuth           = errors.New("llm: bad credentials")
	ErrRateLimited    = errors.New("llm: rate limit or quota exceeded")
	ErrTimeout        = errors.New("llm: timeout")
	ErrOverloaded     = errors.New("llm: overloaded")
	ErrInvalidRequest = errors.New("llm: invalid request")
	ErrBadResponse    = errors.New("llm: bad response")
)

var sentinels = [...]error{
	KindUnavailable:    ErrUnavailable,
	KindAuth:           ErrAuth,
	KindRateLimited:    ErrRateLimited,
	KindTimeout:        ErrTimeout,
	KindOverloaded:     ErrOverloaded,
	KindInvalidRequest: ErrInvalidRequest,
	KindBadResponse:    ErrBadResponse,
}

func (k ErrorKind) sentinel() error {
	if k < 0 || int(k) >= len(sentinels) {
		return ErrUnavailable
	}
	return sentinels[k]
}

// Error is a failed turn. It never contains the credential.
type Error struct {
	Kind     ErrorKind
	Provider string
	// Status is the HTTP status, or 0 if there was none.
	Status int
	// Code is the vendor's error code or type.
	Code    string
	Message string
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
	if e.Message != "" {
		b.WriteString(": " + e.Message)
	} else if e.Err != nil {
		b.WriteString(": " + e.Err.Error())
	}
	return b.String()
}

// Unwrap returns the underlying cause.
func (e *Error) Unwrap() error { return e.Err }

// Is matches the sentinel of the error's kind.
func (e *Error) Is(target error) bool { return target == e.Kind.sentinel() }
