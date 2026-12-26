// Package jpush sends to Android phones in China through JPush (Jiguang), an
// aggregator that hands a message to the channel of the phone's maker, after
// the documentation of its push API v3 (server overview, the push API and its
// error codes, read 2026-12-26). It has not run against JPush's servers.
//
// The token of a phone is the registration ID that JPush's SDK gives the app.
package jpush

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

const sendBase = "https://api.jpush.cn"

// Config is the settings and the secret of a set-up.
type Config struct {
	AppKey string `json:"app_key"`

	// MasterSecret signs in; BaseURL and Client are for tests.
	MasterSecret string       `json:"-"`
	BaseURL      string       `json:"-"`
	Client       *http.Client `json:"-"`
}

func init() {
	push.Register(push.JPush, func(_ context.Context, c push.Config, _ push.Env) (push.Sender, error) {
		var cfg Config
		if err := push.Settings(c.Settings, &cfg); err != nil {
			return nil, err
		}
		cfg.MasterSecret = c.Secret
		return New(cfg)
	})
	service.Describe(service.Provider{
		Name: push.JPush, Kinds: []service.Kind{service.Push}, Testable: true,
		Title:   service.T("极光推送", "JPush (Jiguang)"),
		Purpose: service.T("向国内的 Android 手机推送告警。", "Pushes alarms to Android phones in China."),
		Fields: []service.Field{
			{ID: "app_key", Type: service.String, Required: true, Name: service.T("AppKey", "AppKey")},
			{ID: service.SecretID, Type: service.String, Secret: true, Required: true,
				Name: service.T("Master Secret", "Master Secret")},
		},
	})
}

// Sender implements push.Sender.
type Sender struct{ cfg Config }

// New validates cfg.
func New(cfg Config) (*Sender, error) {
	if cfg.AppKey == "" || cfg.MasterSecret == "" {
		return nil, errors.New("jpush: app_key and the master secret are required")
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = sendBase
	}
	return &Sender{cfg}, nil
}

// Send implements push.Sender.
func (s *Sender) Send(ctx context.Context, m push.Message) push.Result {
	body := map[string]any{
		"platform": []string{"android"},
		"audience": map[string]any{"registration_id": []string{m.Token}},
		"notification": map[string]any{"android": map[string]any{
			"title": m.Title, "alert": m.Body, "extras": m.Data}},
	}
	if m.TTL > 0 {
		body["options"] = map[string]any{"time_to_live": int64(m.TTL / time.Second)}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return push.Result{Status: push.Permanent, Reason: service.Invalid}
	}
	ctx, cancel := context.WithTimeout(ctx, push.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.BaseURL+"/v3/push", bytes.NewReader(raw))
	if err != nil {
		return push.Result{Status: push.Permanent, Reason: service.Invalid}
	}
	req.SetBasicAuth(s.cfg.AppKey, s.cfg.MasterSecret)
	req.Header.Set("Content-Type", "application/json")
	client := s.cfg.Client
	if client == nil {
		client = egress.Default().Client()
	}
	status, header, reply, failed := push.Do(client, req)
	if failed != nil {
		return *failed
	}
	if status == http.StatusOK {
		return push.Result{Status: push.Sent}
	}
	return classify(status, header, reply)
}

func classify(status int, header http.Header, body []byte) push.Result {
	var reply struct {
		Error struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &reply)
	out := push.Result{Status: push.Permanent, Reason: service.Invalid, RetryAfter: push.RetryAfter(header)}
	if reply.Error.Code != 0 {
		out.Detail = strconv.Itoa(reply.Error.Code)
	}
	switch {
	case reply.Error.Code == 1011:
		// Nobody matches. JPush's error table also gives a registration ID of
		// another AppKey as a cause, so the phone is kept.
		out.Detail += " (no device of this AppKey has the registration ID: check the AppKey)"
	case status == http.StatusTooManyRequests || reply.Error.Code == 2002:
		out.Status, out.Reason = push.Retry, service.Quota
		if n, err := strconv.Atoi(header.Get("X-Rate-Limit-Reset")); err == nil && n > 0 {
			out.RetryAfter = time.Duration(n) * time.Second
		}
	case status >= 500:
		out.Status, out.Reason = push.Retry, service.Unavailable
	case status == http.StatusUnauthorized:
		out.Reason = service.WrongKey
	case status == http.StatusForbidden:
		out.Reason = service.NoPermission
	}
	return out
}
