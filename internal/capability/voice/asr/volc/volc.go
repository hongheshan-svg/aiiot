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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/speech"
)

// Provider is the provider name in errors and registries.
const Provider = "doubao"

const (
	defaultConnectTimeout  = 5 * time.Second
	defaultResponseTimeout = 10 * time.Second
	maxMessage             = 16 << 20
)

// Config is the part of a ProviderCredential common to both Doubao providers.
// Either APIKey (new console) or AppID with AccessToken (old console) is
// required.
type Config struct {
	AppID       string `json:"app_id,omitempty"`
	AccessToken string `json:"access_token,omitempty"`
	APIKey      string `json:"api_key,omitempty"`
	// ResourceID selects the model and billing item.
	ResourceID string `json:"resource_id,omitempty"`
	// Endpoint overrides the service URL. Plain ws is allowed for loopback only.
	Endpoint          string `json:"endpoint,omitempty"`
	ConnectTimeoutMS  int    `json:"connect_timeout_ms,omitempty"`
	ResponseTimeoutMS int    `json:"response_timeout_ms,omitempty"`
}

// Decode strictly decodes a credential. Its errors never quote values.
func Decode(raw json.RawMessage, dst any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return errors.New("doubao: empty configuration")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	var typ *json.UnmarshalTypeError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &typ):
		return fmt.Errorf("doubao: configuration field %q has the wrong type, want %s", typ.Field, typ.Type)
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		return fmt.Errorf("doubao: configuration has an %s", strings.TrimPrefix(err.Error(), "json: "))
	}
	return errors.New("doubao: configuration is not a valid JSON object")
}

// Prepare validates c and fills in the defaults.
func (c *Config) Prepare(resourceID, endpoint string) error {
	switch {
	case c.APIKey != "" && (c.AppID != "" || c.AccessToken != ""):
		return errors.New("doubao: set either api_key or app_id with access_token, not both")
	case c.APIKey == "" && c.AppID == "" && c.AccessToken == "":
		return errors.New("doubao: credentials missing: set app_id and access_token, or api_key")
	case c.APIKey == "" && c.AppID == "":
		return errors.New("doubao: app_id is required with access_token")
	case c.APIKey == "" && c.AccessToken == "":
		return errors.New("doubao: access_token is required with app_id")
	}
	for name, v := range map[string]string{
		"app_id": c.AppID, "access_token": c.AccessToken, "api_key": c.APIKey, "resource_id": c.ResourceID,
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

// Redact removes the secrets from a text that came from outside.
func (c *Config) Redact(s string) string {
	for _, secret := range []string{c.AccessToken, c.APIKey} {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, "[redacted]")
		}
	}
	return s
}

// Dial opens the WebSocket. The documents name the old-console application id
// header differently: X-Api-App-Key for recognition and X-Api-App-Id for
// synthesis, hence appIDHeader. It returns the vendor's log id.
func (c *Config) Dial(ctx context.Context, appIDHeader string, extra http.Header) (*websocket.Conn, string, error) {
	h := extra.Clone()
	if h == nil {
		h = http.Header{}
	}
	if c.APIKey != "" {
		h.Set("X-Api-Key", c.APIKey)
	} else {
		h.Set(appIDHeader, c.AppID)
		h.Set("X-Api-Access-Key", c.AccessToken)
	}
	h.Set("X-Api-Resource-Id", c.ResourceID)

	dctx, cancel := context.WithTimeout(ctx, c.ConnectTimeout())
	defer cancel()
	conn, resp, err := websocket.Dial(dctx, c.Endpoint, &websocket.DialOptions{HTTPHeader: h})
	var logID string
	if resp != nil {
		logID = resp.Header.Get("X-Tt-Logid")
	}
	if err == nil {
		conn.SetReadLimit(maxMessage)
		return conn, logID, nil
	}
	if cerr := ctx.Err(); cerr != nil {
		return nil, "", cerr
	}
	e := &speech.Error{Kind: speech.ErrUnavailable, Provider: Provider, LogID: logID, Message: "connect failed"}
	switch {
	case resp != nil && resp.StatusCode != http.StatusSwitchingProtocols:
		var body []byte
		if resp.Body != nil {
			body, _ = io.ReadAll(io.LimitReader(resp.Body, 512))
		}
		e.Code = resp.StatusCode
		e.Message = c.Redact(strings.TrimSpace(string(body)))
		e.Kind = httpKind(resp.StatusCode, e.Message)
	case dctx.Err() != nil:
		e.Kind, e.Err = speech.ErrTimeout, context.DeadlineExceeded
	default:
		e.Err = err
	}
	return nil, "", e
}

func httpKind(status int, body string) error {
	if k := messageKind(body); k != nil {
		return k
	}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return speech.ErrAuth
	case status == http.StatusTooManyRequests:
		return speech.ErrQuota
	case status == http.StatusRequestTimeout || status == http.StatusGatewayTimeout:
		return speech.ErrTimeout
	case status >= 400 && status < 500:
		return speech.ErrRequest
	}
	return speech.ErrUnavailable
}

// messageKind recognises the documented messages that share a generic code.
func messageKind(message string) error {
	m := strings.ToLower(message)
	switch {
	case strings.Contains(m, "quota exceeded"), strings.Contains(m, "concurrency"):
		return speech.ErrQuota
	case strings.Contains(m, "permission denied"), strings.Contains(m, "access denied"),
		strings.Contains(m, "unauthorized"), strings.Contains(m, "not granted"):
		return speech.ErrAuth
	}
	return nil
}

// Failure builds the error for a status code the vendor sent over an open
// connection: 45xxxxxx is the client's fault, 55xxxxxx the service's.
func (c *Config) Failure(code int, message, logID string) *speech.Error {
	message = c.Redact(message)
	kind := messageKind(message)
	switch {
	case kind != nil:
	case code == 45000081: // timed out waiting for the next packet
		kind = speech.ErrTimeout
	case code >= 40000000 && code < 50000000:
		kind = speech.ErrRequest
	default:
		kind = speech.ErrUnavailable
	}
	return &speech.Error{Kind: kind, Provider: Provider, Code: code, Message: message, LogID: logID}
}

// Gunzip decompresses a payload, refusing absurd sizes.
func Gunzip(b []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	out, err := io.ReadAll(io.LimitReader(r, maxMessage+1))
	if err == nil && len(out) > maxMessage {
		err = errors.New("doubao: payload too large")
	}
	return out, err
}
