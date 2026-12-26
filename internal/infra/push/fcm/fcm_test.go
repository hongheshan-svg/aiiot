package fcm

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

type standIn struct {
	mu       sync.Mutex
	t        *testing.T
	public   *rsa.PublicKey
	signIns  int
	status   int
	reply    string
	messages []string
}

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.URL.Path == "/token" {
		s.signIns++
		require.Equal(s.t, "urn:ietf:params:oauth:grant-type:jwt-bearer", r.PostFormValue("grant_type"))
		parts := strings.Split(r.PostFormValue("assertion"), ".")
		sig, err := base64.RawURLEncoding.DecodeString(parts[2])
		require.NoError(s.t, err)
		sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
		require.NoError(s.t, rsa.VerifyPKCS1v15(s.public, crypto.SHA256, sum[:], sig))
		claims, err := base64.RawURLEncoding.DecodeString(parts[1])
		require.NoError(s.t, err)
		require.JSONEq(s.t, `{"iss":"push@example.iam.gserviceaccount.com","aud":"https://oauth2.googleapis.com/token",
			"scope":"https://www.googleapis.com/auth/firebase.messaging","iat":1800000000,"exp":1800003600}`, string(claims))
		_, _ = io.WriteString(w, `{"access_token":"granted","token_type":"Bearer","expires_in":3600}`)
		return
	}
	require.Equal(s.t, "/v1/projects/example-project/messages:send", r.URL.Path)
	require.Equal(s.t, "Bearer granted", r.Header.Get("Authorization"))
	b, _ := io.ReadAll(r.Body)
	s.messages = append(s.messages, string(b))
	if s.status != 0 {
		w.WriteHeader(s.status)
		_, _ = io.WriteString(w, s.reply)
	}
}

func open(t *testing.T) (*Sender, *standIn) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(k)
	require.NoError(t, err)
	key, err := json.Marshal(map[string]string{"type": "service_account", "project_id": "example-project",
		"client_email": "push@example.iam.gserviceaccount.com", "private_key_id": "kid",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		// Where to sign in is not for the file to say.
		"token_uri": "https://elsewhere.example.com"})
	require.NoError(t, err)
	in := &standIn{t: t, public: &k.PublicKey}
	server := httptest.NewTLSServer(in)
	t.Cleanup(server.Close)
	s, err := New(Config{Key: string(key), SendURL: server.URL, TokenURL: server.URL + "/token", Client: server.Client(),
		Now: func() time.Time { return time.Unix(1_800_000_000, 0) }})
	require.NoError(t, err)
	return s, in
}

var message = push.Message{Token: "device-token", Title: "Alarm", Body: "Pump", Data: map[string]string{"kind": "alarm"},
	TTL: time.Hour}

func TestSend(t *testing.T) {
	s, in := open(t)
	for range 2 {
		require.Equal(t, push.Sent, s.Send(context.Background(), message).Status)
	}
	require.Equal(t, 1, in.signIns, "the access token is kept")
	require.JSONEq(t, `{"message":{"token":"device-token","notification":{"title":"Alarm","body":"Pump"},
		"data":{"kind":"alarm"},"android":{"priority":"HIGH","ttl":"3600s"}}}`, in.messages[0])
}

func TestResults(t *testing.T) {
	s, in := open(t)
	reply := func(code, message string) string {
		return `{"error":{"message":"` + message + `","details":[{"errorCode":"` + code + `"}]}}`
	}
	for _, tc := range []struct {
		status int
		reply  string
		want   push.Status
		why    service.Reason
	}{
		{404, reply("UNREGISTERED", "gone"), push.InvalidToken, service.Invalid},
		{400, reply("INVALID_ARGUMENT", "The registration token is not a valid FCM registration token"), push.InvalidToken, service.Invalid},
		{400, reply("INVALID_ARGUMENT", "bad ttl"), push.Permanent, service.Invalid},
		{403, reply("SENDER_ID_MISMATCH", "x"), push.Permanent, service.NoPermission},
		{429, reply("QUOTA_EXCEEDED", "x"), push.Retry, service.Quota},
		{503, reply("UNAVAILABLE", "x"), push.Retry, service.Unavailable},
		{401, reply("THIRD_PARTY_AUTH_ERROR", "x"), push.Permanent, service.WrongKey},
		{401, "{}", push.Retry, service.WrongKey},
	} {
		in.status, in.reply = tc.status, tc.reply
		got := s.Send(context.Background(), message)
		require.Equal(t, tc.want, got.Status, tc.reply)
		require.Equal(t, tc.why, got.Reason, tc.reply)
	}
}

func TestBadKeys(t *testing.T) {
	for _, bad := range []string{"", "{}", `{"project_id":"p","client_email":"a@b","private_key":"x"}`} {
		_, err := New(Config{Key: bad})
		require.Error(t, err)
	}
}
