// Package apns sends to iPhones through the Apple Push Notification service,
// with token based authentication over HTTP/2, after Apple's documentation
// "Sending notification requests to APNs", "Establishing a token-based
// connection to APNs" and "Handling notification responses from APNs" (read
// 2026-12-26). It has not run against Apple's servers.
package apns

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

const (
	production = "https://api.push.apple.com"
	sandbox    = "https://api.sandbox.push.apple.com"

	// A provider token is refused when older than an hour, and may be renewed
	// at most every twenty minutes.
	tokenAge    = 40 * time.Minute
	renewAtMost = 20 * time.Minute

	maxCollapseID = 64
)

// Config is the settings and the key of a set-up.
type Config struct {
	TeamID      string `json:"team_id"`
	KeyID       string `json:"key_id"`
	Topic       string `json:"topic"`
	Environment string `json:"environment"`

	// Key is the signing key, the content of the .p8 file.
	Key string `json:"-"`
	// BaseURL, Client and Now are for tests.
	BaseURL string           `json:"-"`
	Client  *http.Client     `json:"-"`
	Now     func() time.Time `json:"-"`
}

func init() {
	push.Register(push.APNs, func(_ context.Context, c push.Config, _ push.Env) (push.Sender, error) {
		var cfg Config
		if err := push.Settings(c.Settings, &cfg); err != nil {
			return nil, err
		}
		cfg.Key = c.Secret
		return New(cfg)
	})
	service.Describe(service.Provider{
		Name: push.APNs, Kinds: []service.Kind{service.Push}, Testable: true,
		Title:   service.T("苹果推送（APNs）", "Apple Push Notification service"),
		Purpose: service.T("向 iPhone 推送告警。", "Pushes alarms to iPhones."),
		Fields: []service.Field{
			{ID: "team_id", Type: service.String, Required: true, Name: service.T("团队 ID", "Team ID")},
			{ID: "key_id", Type: service.String, Required: true, Name: service.T("密钥 ID", "Key ID")},
			{ID: "topic", Type: service.String, Required: true, Name: service.T("App 包名（Bundle ID）", "App bundle ID")},
			{ID: "environment", Type: service.Choice, Default: "production", Name: service.T("环境", "Environment"),
				Choices: []service.Option{
					{Value: "production", Name: service.T("正式", "Production")},
					{Value: "sandbox", Name: service.T("开发（沙盒）", "Development (sandbox)")},
				}},
			{ID: service.SecretID, Type: service.String, Secret: true, Required: true,
				Name: service.T("认证密钥（.p8 文件内容）", "Authentication key (content of the .p8 file)")},
		},
	})
}

// Sender implements push.Sender.
type Sender struct {
	cfg    Config
	key    *ecdsa.PrivateKey
	sum    [sha256.Size]byte
	client *http.Client
}

// parseKey reads a .p8 key, also one whose line breaks a form field removed.
func parseKey(s string) (*ecdsa.PrivateKey, error) {
	bad := errors.New("apns: the key is not the content of a .p8 file")
	s = strings.ReplaceAll(s, "-----BEGIN PRIVATE KEY-----", "")
	s = strings.ReplaceAll(s, "-----END PRIVATE KEY-----", "")
	der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(s), ""))
	if err != nil {
		return nil, bad
	}
	k, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, bad
	}
	ec, ok := k.(*ecdsa.PrivateKey)
	if !ok || ec.Curve != elliptic.P256() {
		return nil, bad
	}
	return ec, nil
}

// New validates cfg.
func New(cfg Config) (*Sender, error) {
	if cfg.TeamID == "" || cfg.KeyID == "" || cfg.Topic == "" {
		return nil, errors.New("apns: team_id, key_id and topic are required")
	}
	if strings.ContainsAny(cfg.Topic, " \r\n") {
		return nil, errors.New("apns: the topic is a bundle ID")
	}
	base := production
	switch cfg.Environment {
	case "", "production":
	case "sandbox":
		base = sandbox
	default:
		return nil, errors.New("apns: environment is production or sandbox")
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = base
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	key, err := parseKey(cfg.Key)
	if err != nil {
		return nil, err
	}
	s := &Sender{cfg: cfg, key: key, sum: sha256.Sum256([]byte(cfg.TeamID + "\x00" + cfg.KeyID + "\x00" + cfg.Key)),
		client: cfg.Client}
	return s, nil
}

// account is what is kept for one signing key: its provider token, and its own
// connections, because Apple refuses tokens of different keys on one.
type account struct {
	token  string
	issued time.Time
	guard  *egress.Guard
	client *http.Client
}

var (
	mu       sync.Mutex
	accounts = map[[sha256.Size]byte]*account{}
)

func (s *Sender) account() *account {
	a := accounts[s.sum]
	if a == nil {
		a = &account{}
		accounts[s.sum] = a
	}
	return a
}

// connection is the client of this key, under the policy of the process.
func (s *Sender) connection() *http.Client {
	if s.client != nil {
		return s.client
	}
	mu.Lock()
	defer mu.Unlock()
	a := s.account()
	if g := egress.Default(); a.guard != g {
		a.guard, a.client = g, g.Isolated().Client()
	}
	return a.client
}

// bearer is the provider token, renewed when it is old, or when the server says
// that it has expired and it may be renewed again.
func (s *Sender) bearer(expired bool) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	a, now := s.account(), s.cfg.Now()
	age := now.Sub(a.issued)
	if a.token != "" && age < tokenAge && (!expired || age < renewAtMost) {
		return a.token, nil
	}
	token, err := push.JWT(map[string]string{"alg": "ES256", "kid": s.cfg.KeyID},
		map[string]any{"iss": s.cfg.TeamID, "iat": now.Unix()},
		func(data []byte) ([]byte, error) {
			sum := sha256.Sum256(data)
			r, v, err := ecdsa.Sign(rand.Reader, s.key, sum[:])
			if err != nil {
				return nil, err
			}
			out := make([]byte, 64)
			r.FillBytes(out[:32])
			v.FillBytes(out[32:])
			return out, nil
		})
	if err != nil {
		return "", errors.New("apns: cannot sign")
	}
	a.token, a.issued = token, now
	return token, nil
}

// Send implements push.Sender.
func (s *Sender) Send(ctx context.Context, m push.Message) push.Result {
	payload := map[string]any{}
	for k, v := range m.Data {
		payload[k] = v
	}
	payload["aps"] = map[string]any{"alert": map[string]string{"title": m.Title, "body": m.Body}, "sound": "default"}
	raw, err := json.Marshal(payload)
	if err != nil {
		return push.Result{Status: push.Permanent, Reason: service.Invalid}
	}
	res, expired := s.send(ctx, m, raw, false)
	if expired {
		res, _ = s.send(ctx, m, raw, true)
	}
	return res
}

func (s *Sender) send(ctx context.Context, m push.Message, payload []byte, renew bool) (push.Result, bool) {
	token, err := s.bearer(renew)
	if err != nil {
		return push.Result{Status: push.Permanent, Reason: service.Invalid}, false
	}
	ctx, cancel := context.WithTimeout(ctx, push.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		s.cfg.BaseURL+"/3/device/"+url.PathEscape(m.Token), bytes.NewReader(payload))
	if err != nil {
		return push.Result{Status: push.Permanent, Reason: service.Invalid}, false
	}
	req.Header.Set("authorization", "bearer "+token)
	req.Header.Set("apns-topic", s.cfg.Topic)
	req.Header.Set("apns-push-type", "alert")
	req.Header.Set("apns-priority", "10")
	if m.TTL > 0 {
		req.Header.Set("apns-expiration", strconv.FormatInt(s.cfg.Now().Add(m.TTL).Unix(), 10))
	}
	if m.CollapseID != "" && len(m.CollapseID) <= maxCollapseID {
		req.Header.Set("apns-collapse-id", m.CollapseID)
	}
	status, header, body, failed := push.Do(s.connection(), req)
	if failed != nil {
		return *failed, false
	}
	if status == http.StatusOK {
		return push.Result{Status: push.Sent}, false
	}
	var reply struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(body, &reply)
	return classify(status, header, reply.Reason), reply.Reason == "ExpiredProviderToken" && !renew
}

// reasons are the words of Apple that are kept; others are dropped.
var reasons = map[string]bool{}

func init() {
	for _, r := range strings.Fields(`BadDeviceToken DeviceTokenNotForTopic BadTopic MissingTopic TopicDisallowed
		BadCollapseId BadExpirationDate BadMessageId BadPriority InvalidPushType DuplicateHeaders MissingDeviceToken
		PayloadEmpty IdleTimeout BadCertificate BadCertificateEnvironment ExpiredProviderToken InvalidProviderToken
		MissingProviderToken UnrelatedKeyIdInToken BadEnvironmentKeyIdInToken Forbidden BadPath MethodNotAllowed
		Unregistered ExpiredToken PayloadTooLarge TooManyRequests TooManyProviderTokenUpdates InternalServerError
		ServiceUnavailable Shutdown`) {
		reasons[r] = true
	}
}

func classify(status int, header http.Header, reason string) push.Result {
	out := push.Result{Status: push.Permanent, Reason: service.Invalid, RetryAfter: push.RetryAfter(header)}
	if reasons[reason] {
		out.Detail = reason
	}
	switch {
	// Only this says that the installation is gone.
	case status == http.StatusGone:
		out.Status = push.InvalidToken
	// As likely a wrong set-up as a wrong token, and then true of every phone.
	case reason == "BadDeviceToken" || reason == "DeviceTokenNotForTopic":
		out.Detail = reason + " (check the environment, production or sandbox, and the Bundle ID)"
	case status == http.StatusTooManyRequests:
		out.Status, out.Reason = push.Retry, service.Quota
		if reason == "TooManyProviderTokenUpdates" {
			out.RetryAfter = max(out.RetryAfter, renewAtMost)
		}
	case status >= 500:
		// Apple: "after 15 minutes, you can retry". Critical alarms are tried
		// sooner by the caller.
		out.Status, out.Reason = push.Retry, service.Unavailable
		out.RetryAfter = max(out.RetryAfter, 15*time.Minute)
	case reason == "ExpiredProviderToken" || reason == "IdleTimeout":
		out.Status = push.Retry
	case status == http.StatusForbidden:
		out.Reason = service.WrongKey
	}
	return out
}
