// Package volc holds what the Doubao recognition and synthesis providers share:
// Volcengine credentials, the WebSocket handshake and error classification.
//
// Sources, read 2026-12-25:
//   - https://docs.volcengine.com/docs/6561/1354869 (headers, recognition codes)
//   - https://docs.volcengine.com/docs/doubao-voice/websocket-bidirectional-streaming-v3 (headers, synthesis codes)
//   - https://docs.volcengine.com/docs/doubao-voice/error-code-query-1 (quota and permission messages)
package volc

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

// Provider is the provider name in errors and registries.
const Provider = "doubao"

const (
	defaultConnectTimeout  = 5 * time.Second
	defaultResponseTimeout = 10 * time.Second
)

// Secret is the secret of a ProviderCredential: the access token of the old
// console, when the settings have an app_id, or else the new console's API key.
// It is redacted when formatted or logged.
type Secret string

// Format implements fmt.Formatter so that no verb prints the secret.
func (Secret) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, "[redacted]") }

// LogValue implements slog.LogValuer.
func (Secret) LogValue() slog.Value { return slog.StringValue("[redacted]") }

// Config is the part of a ProviderCredential common to both Doubao providers.
// The JSON fields are the settings.
type Config struct {
	// AppID is set for an application of the old console only.
	AppID  string `json:"app_id,omitempty"`
	Secret Secret `json:"-"`
	// ResourceID selects the model and billing item.
	ResourceID string `json:"resource_id,omitempty"`
	// Endpoint overrides the service URL. Plain ws is allowed for loopback only.
	Endpoint          string `json:"endpoint,omitempty"`
	ConnectTimeoutMS  int    `json:"connect_timeout_ms,omitempty"`
	ResponseTimeoutMS int    `json:"response_timeout_ms,omitempty"`
	// Egress guards the connection; nil means egress.Default. It cannot be set
	// from stored settings.
	Egress *egress.Guard `json:"-"`
}

// Prepare validates c and fills in the defaults.
func (c *Config) Prepare(resourceID, endpoint string) error {
	if c.Secret == "" {
		return errors.New("doubao: a secret is required: the access token (with app_id) or the API key")
	}
	for name, v := range map[string]string{
		"app_id": c.AppID, "the secret": string(c.Secret), "resource_id": c.ResourceID,
	} {
		if strings.ContainsAny(v, " \t\r\n") {
			return fmt.Errorf("doubao: %s contains whitespace", name)
		}
	}
	if c.ConnectTimeoutMS < 0 || c.ResponseTimeoutMS < 0 {
		return errors.New("doubao: timeouts must not be negative")
	}
	if c.ResourceID == "" {
		c.ResourceID = resourceID
	}
	if c.Endpoint == "" {
		c.Endpoint = endpoint
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Host == "" || (u.Scheme != "ws" && u.Scheme != "wss") || u.User != nil {
		return errors.New("doubao: endpoint must be a ws or wss URL without user info")
	}
	if ip := net.ParseIP(u.Hostname()); u.Scheme == "ws" && u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return errors.New("doubao: endpoint must use wss unless it is on the loopback interface")
	}
	return nil
}

// ConnectTimeout bounds the handshake.
func (c *Config) ConnectTimeout() time.Duration {
	return duration(c.ConnectTimeoutMS, defaultConnectTimeout)
}

// ResponseTimeout bounds each wait for the vendor.
func (c *Config) ResponseTimeout() time.Duration {
	return duration(c.ResponseTimeoutMS, defaultResponseTimeout)
}

func duration(ms int, def time.Duration) time.Duration {
	if ms == 0 {
		return def
	}
	return time.Duration(ms) * time.Millisecond
}

// Redact removes the secret from a text that came from outside.
func (c *Config) Redact(s string) string {
	return service.Clean(s, string(c.Secret))
}

// Cleaned returns err with its text cleaned: a connection that the vendor
// closes carries the vendor's words.
func (c *Config) Cleaned(err error) error {
	if websocket.CloseStatus(err) == -1 {
		return err
	}
	return cleaned{err, c.Redact(err.Error())}
}

type cleaned struct {
	cause error
	text  string
}

func (e cleaned) Error() string { return e.text }
func (e cleaned) Unwrap() error { return e.cause }

// Dial opens the WebSocket. The documents name the old-console application id
// header differently: X-Api-App-Key for recognition and X-Api-App-Id for
// synthesis, hence appIDHeader. It returns the vendor's log id.
func (c *Config) Dial(ctx context.Context, appIDHeader string, extra http.Header, lim Limits) (*websocket.Conn, string, error) {
	h := extra.Clone()
	if h == nil {
		h = http.Header{}
	}
	if c.AppID == "" {
		h.Set("X-Api-Key", string(c.Secret))
	} else {
		h.Set(appIDHeader, c.AppID)
		h.Set("X-Api-Access-Key", string(c.Secret))
	}
	h.Set("X-Api-Resource-Id", c.ResourceID)

	dctx, cancel := context.WithTimeout(egress.WithLimits(ctx, egress.Limits{Response: lim.Connection}), c.ConnectTimeout())
	defer cancel()
	conn, resp, err := websocket.Dial(dctx, c.Endpoint, &websocket.DialOptions{HTTPClient: c.Egress.Or().Client(), HTTPHeader: h})
	var logID string
	if resp != nil {
		logID = resp.Header.Get("X-Tt-Logid")
	}
	if err == nil {
		conn.SetReadLimit(lim.Message)
		return conn, logID, nil
	}
	if cerr := ctx.Err(); cerr != nil {
		return nil, "", provider.ContextError(Provider, cerr)
	}
	e := &provider.Error{Kind: provider.KindUnavailable, Provider: Provider, LogID: logID, Message: "connect failed"}
	switch {
	case egress.Refused(err):
		e.Kind, e.Err = provider.KindInvalidRequest, err
	case resp != nil && resp.StatusCode != http.StatusSwitchingProtocols:
		var body []byte
		if resp.Body != nil {
			body, _ = io.ReadAll(io.LimitReader(resp.Body, 512))
		}
		e.Status = resp.StatusCode
		e.Message = c.Redact(strings.TrimSpace(string(body)))
		if kind, ok := messageKind(e.Message); ok {
			e.Kind = kind
		} else {
			e.Kind = provider.KindForStatus(resp.StatusCode)
		}
	case dctx.Err() != nil:
		e.Kind, e.Err = provider.KindTimeout, context.DeadlineExceeded
	default:
		e.Err = err
	}
	return nil, "", e
}

// Limits bound what a connection may bring: one message, also after
// decompression, and everything together.
type Limits struct{ Message, Connection int64 }

// TooLarge reports whether a read failed because of a limit, and says which.
func (l Limits) TooLarge(err error) (string, bool) {
	var limit *egress.LimitError
	switch {
	case errors.As(err, &limit):
		return limit.Error(), true
	case errors.Is(err, websocket.ErrMessageTooBig):
		return (&egress.LimitError{What: "a message", Limit: l.Message}).Error(), true
	}
	return "", false
}

// messageKind recognises the documented messages that share a generic code.
func messageKind(message string) (provider.ErrorKind, bool) {
	m := strings.ToLower(message)
	switch {
	case strings.Contains(m, "quota exceeded"), strings.Contains(m, "concurrency"):
		return provider.KindRateLimited, true
	case strings.Contains(m, "permission denied"), strings.Contains(m, "access denied"),
		strings.Contains(m, "unauthorized"), strings.Contains(m, "not granted"):
		return provider.KindAuth, true
	}
	return 0, false
}

// Failure builds the error for a status code the vendor sent over an open
// connection: 45xxxxxx is the client's fault, 55xxxxxx the service's.
func (c *Config) Failure(code int, message, logID string) *provider.Error {
	message = c.Redact(message)
	kind, ok := messageKind(message)
	switch {
	case ok:
	case code == 45000081: // timed out waiting for the next packet
		kind = provider.KindTimeout
	case code == 55000031: // server busy
		kind = provider.KindOverloaded
	case code >= 40000000 && code < 50000000:
		kind = provider.KindInvalidRequest
	default:
		kind = provider.KindUnavailable
	}
	e := &provider.Error{Kind: kind, Provider: Provider, Message: message, LogID: logID}
	if code != 0 {
		e.Code = strconv.Itoa(code)
	}
	return e
}

// Gunzip decompresses a payload of at most limit bytes.
func Gunzip(b []byte, limit int64) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	out, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(out)) > limit {
		out, err = nil, &egress.LimitError{What: "a decompressed message", Limit: limit}
	}
	return out, err
}
