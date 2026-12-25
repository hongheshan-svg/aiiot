// Package wire holds what the HTTP providers share.
package wire

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
)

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
func NewWatch(parent context.Context, provider string, idle time.Duration) *Watch {
	ctx, cancel := context.WithCancelCause(parent)
	return &Watch{
		Ctx: ctx, parent: parent, provider: provider, idle: idle, cancel: cancel,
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
		return &llm.Error{Kind: llm.KindTimeout, Provider: w.provider, Err: err}
	case err != nil:
		return err
	case context.Cause(w.Ctx) == errIdle:
		return &llm.Error{Kind: llm.KindTimeout, Provider: w.provider, Err: errIdle}
	}
	return nil
}

// Transport classifies a failure that carries no vendor response.
func (w *Watch) Transport(err error) error {
	if stop := w.Interrupted(); stop != nil {
		return stop
	}
	kind := llm.KindUnavailable
	var netErr net.Error
	var syntax *json.SyntaxError
	var typ *json.UnmarshalTypeError
	switch {
	case errors.As(err, &netErr) && netErr.Timeout():
		kind = llm.KindTimeout
	case errors.As(err, &syntax), errors.As(err, &typ):
		kind = llm.KindBadResponse
	}
	return &llm.Error{Kind: kind, Provider: w.provider, Err: err}
}

// KindForStatus maps an HTTP status to an error kind.
func KindForStatus(status int) llm.ErrorKind {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return llm.KindAuth
	case http.StatusPaymentRequired, http.StatusTooManyRequests:
		return llm.KindRateLimited
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		return llm.KindTimeout
	case http.StatusServiceUnavailable, 529:
		return llm.KindOverloaded
	}
	if status >= 400 && status < 500 {
		return llm.KindInvalidRequest
	}
	return llm.KindUnavailable
}

// Redact removes the secret from text that came from outside, for the case
// where a server or proxy echoes it.
func Redact(s, secret string) string {
	if secret == "" {
		return s
	}
	return strings.ReplaceAll(s, secret, "[redacted]")
}

// DecodeSettings decodes a provider's JSON settings, rejecting unknown fields.
func DecodeSettings(raw json.RawMessage, dst any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("decode settings: %w", err)
	}
	return nil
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
