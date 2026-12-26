package jpush

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

func TestSend(t *testing.T) {
	var got string
	status, reply := 200, `{"sendno":"0","msg_id":"1"}`
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v3/push", r.URL.Path)
		user, password, ok := r.BasicAuth()
		require.True(t, ok)
		require.Equal(t, []string{"app", "master"}, []string{user, password})
		b, _ := io.ReadAll(r.Body)
		got = string(b)
		w.Header().Set("X-Rate-Limit-Reset", "30")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	defer server.Close()
	s, err := New(Config{AppKey: "app", MasterSecret: "master", BaseURL: server.URL, Client: server.Client()})
	require.NoError(t, err)
	message := push.Message{Token: "rid", Title: "告警", Body: "泵房", Data: map[string]string{"kind": "alarm"}, TTL: time.Hour}
	require.Equal(t, push.Sent, s.Send(context.Background(), message).Status)
	require.JSONEq(t, `{"platform":["android"],"audience":{"registration_id":["rid"]},
		"notification":{"android":{"title":"告警","alert":"泵房","extras":{"kind":"alarm"}}},
		"options":{"time_to_live":3600}}`, got)

	for _, tc := range []struct {
		status int
		reply  string
		want   push.Status
		why    service.Reason
		after  time.Duration
	}{
		{400, `{"error":{"code":1011}}`, push.InvalidToken, service.Invalid, 0},
		{400, `{"error":{"code":1003}}`, push.Permanent, service.Invalid, 0},
		{401, `{"error":{"code":1004}}`, push.Permanent, service.WrongKey, 0},
		{403, `{"error":{"code":2003}}`, push.Permanent, service.NoPermission, 0},
		{429, `{"error":{"code":2002}}`, push.Retry, service.Quota, 30 * time.Second},
		{502, `<html>`, push.Retry, service.Unavailable, 0},
	} {
		status, reply = tc.status, tc.reply
		r := s.Send(context.Background(), message)
		require.Equal(t, tc.want, r.Status, tc.reply)
		require.Equal(t, tc.why, r.Reason, tc.reply)
		require.Equal(t, tc.after, r.RetryAfter, tc.reply)
	}
	_, err = New(Config{AppKey: "app"})
	require.Error(t, err)
}
