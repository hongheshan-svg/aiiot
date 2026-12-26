package openaicompat

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/internal/wire"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
)

func TestThinkingIsOffOnArk(t *testing.T) {
	disabled := map[string]any{"type": "disabled"}
	for _, c := range []struct {
		base, thinking string
		extra          map[string]any
		want           any
	}{
		{"https://ark.cn-beijing.volces.com/api/v3", "", nil, disabled},
		{"https://ark.cn-beijing.volces.com/api/v3", "auto", nil, disabled},
		{"https://ark.cn-beijing.volces.com/api/v3", "model", nil, nil},
		{"https://ark.cn-beijing.volces.com/api/v3", "", map[string]any{"thinking": "as written"}, "as written"},
		{"https://api.example.com/v1", "", nil, nil},
		{"https://api.example.com/v1", "off", nil, disabled},
		{"https://volces.com.example.net/v1", "", nil, nil},
	} {
		p, err := New(Config{BaseURL: c.base, Model: "m", Thinking: c.thinking, ExtraBody: c.extra}, nil)
		require.NoError(t, err)
		raw, err := p.body(llm.Request{}, wire.Names{})
		require.NoError(t, err)
		var body map[string]any
		require.NoError(t, json.Unmarshal(raw, &body))
		require.Equal(t, c.want, body["thinking"], "%s %q", c.base, c.thinking)
	}
	_, err := New(Config{BaseURL: "https://api.example.com/v1", Model: "m", Thinking: "maybe"}, nil)
	require.Error(t, err)
}

// Warm opens a connection with a request that carries no key, and not again
// right after.
func TestWarm(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		require.Equal(t, http.MethodHead, r.Method)
		require.Empty(t, r.Header.Get("Authorization"))
		body, _ := io.ReadAll(r.Body)
		require.Empty(t, body)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	p, err := New(Config{BaseURL: srv.URL, Model: "m", APIKey: "k", Egress: egress.AllowingPrivate()}, nil)
	require.NoError(t, err)
	p.Warm(t.Context())
	p.Warm(t.Context())
	require.EqualValues(t, 1, requests.Load())
}
