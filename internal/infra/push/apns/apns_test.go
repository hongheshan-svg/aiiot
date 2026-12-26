package apns

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

// signingKey makes a .p8 file.
func signingKey(t *testing.T) (string, *ecdsa.PublicKey) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(k)
	require.NoError(t, err)
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), &k.PublicKey
}

type standIn struct {
	mu      sync.Mutex
	replies []struct {
		status int
		reason string
	}
	requests []*http.Request
	bodies   []string
}

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, _ := io.ReadAll(r.Body)
	s.requests, s.bodies = append(s.requests, r), append(s.bodies, string(b))
	if len(s.replies) == 0 {
		return
	}
	next := s.replies[0]
	s.replies = s.replies[1:]
	w.WriteHeader(next.status)
	_ = json.NewEncoder(w).Encode(map[string]string{"reason": next.reason})
}

func (s *standIn) answer(status int, reason string) {
	s.replies = append(s.replies, struct {
		status int
		reason string
	}{status, reason})
}

func open(t *testing.T, now func() time.Time, key string) (*Sender, *standIn) {
	in := &standIn{}
	server := httptest.NewUnstartedServer(in)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)
	s, err := New(Config{TeamID: "TEAM123456", KeyID: "KEY1234567", Topic: "com.example.app", Key: key,
		BaseURL: server.URL, Client: server.Client(), Now: now})
	require.NoError(t, err)
	return s, in
}

var message = push.Message{Token: "abcdef0123", Title: "告警", Body: "泵房", Data: map[string]string{"kind": "alarm"},
	CollapseID: "one", TTL: time.Hour}

func TestSend(t *testing.T) {
	key, public := signingKey(t)
	now := time.Unix(1_800_000_000, 0)
	s, in := open(t, func() time.Time { return now }, key)
	require.Equal(t, push.Sent, s.Send(context.Background(), message).Status)
	r := in.requests[0]
	require.Equal(t, 2, r.ProtoMajor)
	require.Equal(t, "/3/device/abcdef0123", r.URL.Path)
	require.Equal(t, "com.example.app", r.Header.Get("apns-topic"))
	require.Equal(t, "alert", r.Header.Get("apns-push-type"))
	require.Equal(t, "10", r.Header.Get("apns-priority"))
	require.Equal(t, "1800003600", r.Header.Get("apns-expiration"))
	require.Equal(t, "one", r.Header.Get("apns-collapse-id"))
	require.JSONEq(t, `{"kind":"alarm","aps":{"alert":{"title":"告警","body":"泵房"},"sound":"default"}}`, in.bodies[0])

	token := strings.TrimPrefix(r.Header.Get("authorization"), "bearer ")
	parts := strings.Split(token, ".")
	require.Len(t, parts, 3)
	decode := func(i int) string {
		b, err := base64.RawURLEncoding.DecodeString(parts[i])
		require.NoError(t, err)
		return string(b)
	}
	require.JSONEq(t, `{"alg":"ES256","kid":"KEY1234567"}`, decode(0))
	require.JSONEq(t, `{"iss":"TEAM123456","iat":1800000000}`, decode(1))
	sum, sig := sha256.Sum256([]byte(parts[0]+"."+parts[1])), []byte(decode(2))
	require.Len(t, sig, 64)
	require.True(t, ecdsa.Verify(public, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])))

	// The token is kept, and renewed between twenty and sixty minutes.
	now = now.Add(39 * time.Minute)
	s.Send(context.Background(), message)
	require.Equal(t, r.Header.Get("authorization"), in.requests[1].Header.Get("authorization"))
	now = now.Add(2 * time.Minute)
	s.Send(context.Background(), message)
	require.NotEqual(t, r.Header.Get("authorization"), in.requests[2].Header.Get("authorization"))

	// An expired one is renewed once, if it is old enough.
	now = now.Add(21 * time.Minute)
	in.answer(403, "ExpiredProviderToken")
	require.Equal(t, push.Sent, s.Send(context.Background(), message).Status)
	require.NotEqual(t, in.requests[3].Header.Get("authorization"), in.requests[4].Header.Get("authorization"))
}

func TestResults(t *testing.T) {
	key, _ := signingKey(t)
	s, in := open(t, time.Now, key)
	for _, tc := range []struct {
		status int
		reason string
		want   push.Status
		why    service.Reason
	}{
		{410, "Unregistered", push.InvalidToken, service.Invalid},
		{400, "BadDeviceToken", push.InvalidToken, service.Invalid},
		{400, "DeviceTokenNotForTopic", push.InvalidToken, service.Invalid},
		{400, "BadTopic", push.Permanent, service.Invalid},
		{403, "InvalidProviderToken", push.Permanent, service.WrongKey},
		{429, "TooManyRequests", push.Retry, service.Quota},
		{500, "InternalServerError", push.Retry, service.Unavailable},
		{400, "something about abcdef0123", push.Permanent, service.Invalid},
	} {
		in.answer(tc.status, tc.reason)
		got := s.Send(context.Background(), message)
		require.Equal(t, tc.want, got.Status, tc.reason)
		require.Equal(t, tc.why, got.Reason, tc.reason)
		require.NotContains(t, got.Detail, "abcdef", "only Apple's words are kept")
	}
}

func TestKeysAndAddresses(t *testing.T) {
	key, _ := signingKey(t)
	// A form field removes the line breaks.
	_, err := parseKey(strings.ReplaceAll(key, "\n", " "))
	require.NoError(t, err)
	for _, bad := range []string{"", "not a key"} {
		_, err := New(Config{TeamID: "t", KeyID: "k", Topic: "x", Key: bad})
		require.Error(t, err)
	}
	// The guard of the process refuses an address of this machine.
	egress.SetPolicy(egress.Options{})
	s, err := New(Config{TeamID: "t", KeyID: "k", Topic: "x", Key: key, BaseURL: "https://127.0.0.1"})
	require.NoError(t, err)
	got := s.Send(context.Background(), message)
	require.Equal(t, push.Permanent, got.Status)
	require.Equal(t, service.WrongAddress, got.Reason)
}
