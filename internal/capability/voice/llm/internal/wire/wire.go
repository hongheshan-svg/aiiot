// Package wire holds what the HTTP providers share.
package wire

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
)

// What one model turn may hold. A spoken reply is a few sentences; the stream is
// far larger, with its framing and the reasoning of a model that thinks.
const (
	MaxStream    = 16 << 20 // bytes of the whole response
	MaxEvent     = 1 << 20  // bytes of one event of the stream
	MaxText      = 256 << 10
	MaxArguments = 256 << 10 // of all tool calls of a turn together
	MaxCalls     = 64
	MaxReasoning = 1 << 20 // kept of a turn's reasoning, to be replayed in its tool loop
)

// Limits are the limits of a model request.
var Limits = egress.Limits{Response: MaxStream, Event: MaxEvent}

// Exceeded is the error for one of the limits above. unit is what limit
// counts; empty means bytes.
func Exceeded(name, what string, limit int, unit string) error {
	return &provider.Error{Kind: provider.KindBadResponse, Provider: name, Err: &egress.LimitError{What: what, Limit: int64(limit), Unit: unit}}
}

// DefaultIdleTimeout bounds the silence tolerated from a vendor.
const DefaultIdleTimeout = 30 * time.Second

var errIdle = errors.New("no data from the model within the idle timeout")

// Watch cancels a turn when the vendor goes silent. The clock does not run
// while the caller's own callback does.
type Watch struct {
	Ctx      context.Context
	parent   context.Context
	provider string
	idle     time.Duration
	timer    *time.Timer
	cancel   context.CancelCauseFunc
}

// NewWatch starts the clock. Call Stop when the turn is over.
func NewWatch(parent context.Context, name string, idle time.Duration) *Watch {
	ctx, cancel := context.WithCancelCause(parent)
	return &Watch{
		Ctx: ctx, parent: parent, provider: name, idle: idle, cancel: cancel,
		timer: time.AfterFunc(idle, func() { cancel(errIdle) }),
	}
}

// Kick restarts the clock after data arrived.
func (w *Watch) Kick() { w.timer.Reset(w.idle) }

// Stop releases the watch.
func (w *Watch) Stop() {
	w.timer.Stop()
	w.cancel(nil)
}

// Deliver hands a delta to the caller, unless the turn is already over.
func (w *Watch) Deliver(onText func(string) error, delta string) error {
	if err := w.Interrupted(); err != nil {
		return err
	}
	if onText == nil || delta == "" {
		return nil
	}
	w.timer.Stop()
	defer w.Kick()
	if err := onText(delta); err != nil {
		return err
	}
	return w.Interrupted()
}

// Interrupted returns the error to report if the turn was cancelled or stalled,
// and nil otherwise.
func (w *Watch) Interrupted() error {
	switch err := w.parent.Err(); {
	case errors.Is(err, context.DeadlineExceeded):
		return &provider.Error{Kind: provider.KindTimeout, Provider: w.provider, Err: err}
	case err != nil:
		return err
	case context.Cause(w.Ctx) == errIdle:
		return &provider.Error{Kind: provider.KindTimeout, Provider: w.provider, Err: errIdle}
	}
	return nil
}

// Transport classifies a failure that carries no vendor response.
func (w *Watch) Transport(err error) error {
	if stop := w.Interrupted(); stop != nil {
		return stop
	}
	kind := provider.KindUnavailable
	var netErr net.Error
	var syntax *json.SyntaxError
	var typ *json.UnmarshalTypeError
	switch {
	case egress.Refused(err):
		kind = provider.KindInvalidRequest
	case errors.Is(err, egress.ErrTooLarge):
		kind = provider.KindBadResponse
	case errors.As(err, &netErr) && netErr.Timeout():
		kind = provider.KindTimeout
	case errors.As(err, &syntax), errors.As(err, &typ):
		kind = provider.KindBadResponse
	}
	return &provider.Error{Kind: kind, Provider: w.provider, Err: err}
}

// Redact removes the secret from text that came from outside, for the case
// where a server or proxy echoes it.
func Redact(s, secret string) string {
	if secret == "" {
		return s
	}
	return strings.ReplaceAll(s, secret, "[redacted]")
}

// Schema returns a tool's input schema as a JSON object with a "type".
func Schema(raw json.RawMessage) (json.RawMessage, error) {
	obj := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, fmt.Errorf("input schema is not a JSON object: %w", err)
		}
		if obj == nil {
			obj = map[string]json.RawMessage{}
		}
	}
	if _, ok := obj["type"]; !ok {
		obj["type"] = json.RawMessage(`"object"`)
	}
	return json.Marshal(obj)
}

// Arguments returns tool-call arguments as a JSON object; empty means {}.
func Arguments(raw []byte) (json.RawMessage, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return json.RawMessage(`{}`), true
	}
	if raw[0] != '{' || !json.Valid(raw) {
		return nil, false
	}
	return json.RawMessage(raw), true
}
