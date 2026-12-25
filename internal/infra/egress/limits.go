package egress

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// What a server sends is held in memory in part: events, error bodies, the
// message assembled from a stream. The guard's transport bounds all of it, so
// that no library, whatever it reads on its own, can be made to hold more.

// The limits of a request that sets none, and the largest headers of any.
const (
	DefaultMaxResponse  = 32 << 20
	DefaultMaxErrorBody = 64 << 10
	maxHeaderBytes      = 256 << 10
)

// Limits bound the response of one request. A zero field keeps the default.
type Limits struct {
	// Response is the longest body, after decompression, or for a connection
	// that was upgraded to a WebSocket everything received on it.
	Response int64
	// Event is the longest event of a server-sent event stream: everything
	// between two empty lines. Zero sets no limit besides Response.
	Event int64
	// ErrorBody is the longest body of a response that is not a success.
	ErrorBody int64
	// OnExceeded, which may be nil, is told of an exceeded limit, for a caller
	// whose library keeps the error of a read to itself. It runs on the
	// goroutine that reads.
	OnExceeded func(*LimitError)
}

type limitsKey struct{}

// WithLimits returns a context whose requests through a guard have these
// limits.
func WithLimits(ctx context.Context, l Limits) context.Context {
	return context.WithValue(ctx, limitsKey{}, l)
}

// ErrTooLarge matches a *LimitError.
var ErrTooLarge = errors.New("egress: the response is larger than the limit")

// LimitError says which limit a response exceeded, and nothing of what it held.
type LimitError struct {
	What  string
	Limit int64
	Unit  string // of Limit; empty means bytes
}

func (e *LimitError) Error() string {
	unit := e.Unit
	if unit == "" {
		unit = "bytes"
	}
	return fmt.Sprintf("egress: %s is over the limit of %d %s", e.What, e.Limit, unit)
}

// Is matches ErrTooLarge.
func (e *LimitError) Is(target error) bool { return target == ErrTooLarge }

type limiter struct{ base *http.Transport }

func (l limiter) CloseIdleConnections() { l.base.CloseIdleConnections() }

func (l limiter) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := l.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	lim, _ := req.Context().Value(limitsKey{}).(Limits)
	if lim.Response <= 0 {
		lim.Response = DefaultMaxResponse
	}
	if lim.ErrorBody <= 0 {
		lim.ErrorBody = DefaultMaxErrorBody
	}
	body := &limited{ReadCloser: res.Body, left: lim.Response, limit: LimitError{What: "the response body", Limit: lim.Response}, report: lim.OnExceeded}
	switch {
	case res.StatusCode == http.StatusSwitchingProtocols:
		// The body is the connection, which the caller writes to as well.
		if rw, ok := res.Body.(io.ReadWriteCloser); ok {
			body.limit.What = "what the server sent on the connection"
			res.Body = &upgraded{limited: body, Writer: rw}
			return res, nil
		}
	case res.StatusCode < 200 || res.StatusCode >= 300:
		body.left, body.limit = lim.ErrorBody, LimitError{What: "the body of the error response", Limit: lim.ErrorBody}
	case lim.Event > 0:
		body.event = lim.Event
	}
	res.Body = body
	return res, nil
}

type upgraded struct {
	*limited
	io.Writer
}

type limited struct {
	io.ReadCloser
	left  int64
	limit LimitError

	report func(*LimitError)

	event     int64 // longest event; 0: no events
	eventSize int64
	lineSize  int64
}

func (b *limited) Read(p []byte) (int, error) {
	if b.left < 0 {
		return 0, &b.limit
	}
	// One byte beyond the limit tells a body that ends there from a longer one.
	if int64(len(p)) > b.left+1 {
		p = p[:b.left+1]
	}
	n, err := b.ReadCloser.Read(p)
	if int64(n) > b.left {
		return b.exceeded(int(b.left))
	}
	b.left -= int64(n)
	if b.event > 0 {
		for i, c := range p[:n] {
			b.eventSize++
			switch c {
			case '\n':
				if b.lineSize == 0 {
					b.eventSize = 0
				}
				b.lineSize = 0
			case '\r':
			default:
				b.lineSize++
			}
			if b.eventSize > b.event {
				b.limit = LimitError{What: "an event of the stream", Limit: b.event}
				return b.exceeded(i)
			}
		}
	}
	return n, err
}

// exceeded ends the body after n more bytes.
func (b *limited) exceeded(n int) (int, error) {
	b.left = -1
	if b.report != nil {
		b.report(&b.limit)
	}
	return n, &b.limit
}
