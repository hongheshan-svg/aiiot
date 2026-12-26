// Package fcm sends to Android phones through Firebase Cloud Messaging, HTTP
// v1, signing in as a service account without libraries, after Google's
// documentation "Send messages using the FCM HTTP v1 API", the reference of
// projects.messages and its error codes, and "Using OAuth 2.0 for server to
// server applications" (read 2026-12-26). It has not run against Google's
// servers.
package fcm

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

const (
	sendBase  = "https://fcm.googleapis.com"
	tokenURL  = "https://oauth2.googleapis.com/token"
	scope     = "https://www.googleapis.com/auth/firebase.messaging"
	grantType = "urn:ietf:params:oauth:grant-type:jwt-bearer"
	// margin is how long before its end an access token is renewed.
	margin = 5 * time.Minute
)

// Config is the key of a set-up; the other members are for tests.
type Config struct {
	// Key is the JSON file of a service account.
	Key      string
	SendURL  string
	TokenURL string
	Client   *http.Client
	Now      func() time.Time
}

func init() {
	push.Register(push.FCM, func(_ context.Context, c push.Config, _ push.Env) (push.Sender, error) {
		if err := push.Settings(c.Settings, &struct{}{}); err != nil {
			return nil, err
		}
		return New(Config{Key: c.Secret})
	})
	service.Describe(service.Provider{
		Name: push.FCM, Kinds: []service.Kind{service.Push}, Testable: true,
		Title:   service.T("谷歌推送（FCM）", "Firebase Cloud Messaging"),
		Purpose: service.T("向海外的 Android 手机推送告警。", "Pushes alarms to Android phones outside China."),
		Fields: []service.Field{
			{ID: service.SecretID, Type: service.String, Secret: true, Required: true,
				Name: service.T("服务账号密钥（JSON 文件内容）", "Service account key (content of the JSON file)")},
		},
	})
}

type account struct {
	ProjectID    string `json:"project_id"`
	ClientEmail  string `json:"client_email"`
	PrivateKey   string `json:"private_key"`
	PrivateKeyID string `json:"private_key_id"`
}

// Sender implements push.Sender.
type Sender struct {
	cfg     Config
	account account
	key     *rsa.PrivateKey
	sum     [sha256.Size]byte
}

var projectID = regexp.MustCompile(`^[a-z0-9][a-z0-9.:-]{0,62}$`)

// New validates cfg.
func New(cfg Config) (*Sender, error) {
	bad := errors.New("fcm: the key is not the JSON file of a service account")
	s := &Sender{sum: sha256.Sum256([]byte(cfg.Key))}
	if json.Unmarshal([]byte(cfg.Key), &s.account) != nil || !projectID.MatchString(s.account.ProjectID) ||
		s.account.ClientEmail == "" {
		return nil, bad
	}
	block, _ := pem.Decode([]byte(s.account.PrivateKey))
	if block == nil {
		return nil, bad
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, bad
	}
	var ok bool
	if s.key, ok = k.(*rsa.PrivateKey); !ok {
		return nil, bad
	}
	if cfg.SendURL == "" {
		cfg.SendURL = sendBase
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = tokenURL
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	s.cfg = cfg
	return s, nil
}

func (s *Sender) client() *http.Client {
	if s.cfg.Client != nil {
		return s.cfg.Client
	}
	return egress.Default().Client()
}

type access struct {
	token   string
	expires time.Time
}

var (
	mu     sync.Mutex
	tokens = map[[sha256.Size]byte]access{}
)

// accessToken signs in, or returns what an earlier sign-in gave.
func (s *Sender) accessToken(ctx context.Context) (string, *push.Result) {
	now := s.cfg.Now()
	mu.Lock()
	have := tokens[s.sum]
	mu.Unlock()
	if have.token != "" && now.Add(margin).Before(have.expires) {
		return have.token, nil
	}
	fail := func(status push.Status, reason service.Reason, detail string) *push.Result {
		return &push.Result{Status: status, Reason: reason, Detail: detail}
	}
	header := map[string]string{"alg": "RS256", "typ": "JWT"}
	if s.account.PrivateKeyID != "" {
		header["kid"] = s.account.PrivateKeyID
	}
	assertion, err := push.JWT(header, map[string]any{"iss": s.account.ClientEmail, "scope": scope, "aud": tokenURL,
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix()}, func(data []byte) ([]byte, error) {
		sum := sha256.Sum256(data)
		return rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, sum[:])
	})
	if err != nil {
		return "", fail(push.Permanent, service.Invalid, "")
	}
	form := url.Values{"grant_type": {grantType}, "assertion": {assertion}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.TokenURL, strings.NewReader(form))
	if err != nil {
		return "", fail(push.Permanent, service.Invalid, "")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, h, body, failed := push.Do(s.client(), req)
	if failed != nil {
		return "", failed
	}
	var reply struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error"`
	}
	_ = json.Unmarshal(body, &reply)
	switch {
	case status == http.StatusTooManyRequests || status >= 500:
		return "", &push.Result{Status: push.Retry, Reason: service.Unavailable, RetryAfter: push.RetryAfter(h)}
	case status != http.StatusOK || reply.AccessToken == "":
		detail := ""
		if reply.Error == "invalid_grant" || reply.Error == "invalid_client" {
			detail = reply.Error
		}
		return "", fail(push.Permanent, service.WrongKey, detail)
	}
	mu.Lock()
	tokens[s.sum] = access{reply.AccessToken, now.Add(time.Duration(reply.ExpiresIn) * time.Second)}
	mu.Unlock()
	return reply.AccessToken, nil
}

// Send implements push.Sender.
func (s *Sender) Send(ctx context.Context, m push.Message) push.Result {
	ctx, cancel := context.WithTimeout(ctx, push.Timeout)
	defer cancel()
	token, failed := s.accessToken(ctx)
	if failed != nil {
		return *failed
	}
	android := map[string]any{"priority": "HIGH"}
	if m.TTL > 0 {
		android["ttl"] = strconv.FormatInt(int64(m.TTL/time.Second), 10) + "s"
	}
	raw, err := json.Marshal(map[string]any{"message": map[string]any{"token": m.Token,
		"notification": map[string]string{"title": m.Title, "body": m.Body}, "data": m.Data, "android": android}})
	if err != nil {
		return push.Result{Status: push.Permanent, Reason: service.Invalid}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		s.cfg.SendURL+"/v1/projects/"+s.account.ProjectID+"/messages:send", bytes.NewReader(raw))
	if err != nil {
		return push.Result{Status: push.Permanent, Reason: service.Invalid}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	status, header, body, failed := push.Do(s.client(), req)
	if failed != nil {
		return *failed
	}
	if status == http.StatusOK {
		return push.Result{Status: push.Sent}
	}
	if status == http.StatusUnauthorized {
		mu.Lock()
		delete(tokens, s.sum)
		mu.Unlock()
	}
	return classify(status, header, body)
}

var codes = map[string]bool{"UNSPECIFIED_ERROR": true, "INVALID_ARGUMENT": true, "UNREGISTERED": true,
	"SENDER_ID_MISMATCH": true, "QUOTA_EXCEEDED": true, "UNAVAILABLE": true, "INTERNAL": true,
	"THIRD_PARTY_AUTH_ERROR": true}

func classify(status int, header http.Header, body []byte) push.Result {
	var reply struct {
		Error struct {
			Message string `json:"message"`
			Details []struct {
				ErrorCode string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &reply)
	out := push.Result{Status: push.Permanent, Reason: service.Invalid, RetryAfter: push.RetryAfter(header)}
	for _, d := range reply.Error.Details {
		if codes[d.ErrorCode] {
			out.Detail = d.ErrorCode
		}
	}
	switch {
	case out.Detail == "UNREGISTERED",
		// The same code stands for any bad request; only one about the token
		// condemns it.
		out.Detail == "INVALID_ARGUMENT" && strings.Contains(reply.Error.Message, "registration token"):
		out.Status = push.InvalidToken
	case status == http.StatusTooManyRequests:
		out.Status, out.Reason = push.Retry, service.Quota
		out.RetryAfter = max(out.RetryAfter, time.Minute)
	case status >= 500:
		out.Status, out.Reason = push.Retry, service.Unavailable
	case status == http.StatusUnauthorized && out.Detail != "THIRD_PARTY_AUTH_ERROR":
		// The access token was refused; the next try signs in again.
		out.Status, out.Reason = push.Retry, service.WrongKey
	case status == http.StatusUnauthorized:
		out.Reason = service.WrongKey
	case status == http.StatusForbidden:
		out.Reason = service.NoPermission
	}
	return out
}
