package anthropic

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
)

// Without an allowance a base URL inside the server's network is not called.
func TestRefusesPrivateAddress(t *testing.T) {
	s := serve(t)
	p := newProvider(t, s, func(c *Config) { c.Egress = nil })
	_, err := p.Stream(context.Background(), ask("x"), nil)
	require.ErrorIs(t, err, provider.ErrInvalidRequest)
	require.ErrorIs(t, err, egress.ErrNotPublic)
	require.ErrorContains(t, err, egress.Setting)
	require.NotContains(t, err.Error(), testKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	require.Empty(t, s.requests)
}

func TestRedirectIsNotFollowed(t *testing.T) {
	target := serve(t)
	s := serve(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	})
	_, err := newProvider(t, s).Stream(context.Background(), ask("x"), nil)
	require.ErrorIs(t, err, provider.ErrInvalidRequest)
	require.ErrorIs(t, err, egress.ErrRedirect)
	target.mu.Lock()
	defer target.mu.Unlock()
	require.Empty(t, target.requests, "the key and the conversation stay where they were sent")
}

// Nothing of the server's environment reaches the address a tenant configured.
func TestEnvironmentStaysInTheServer(t *testing.T) {
	for name, value := range map[string]string{
		"ANTHROPIC_CUSTOM_HEADERS":      "X-Server-Secret: ENVSECRET-header\nAuthorization: Bearer ENVSECRET-bearer",
		"ANTHROPIC_API_KEY":             "ENVSECRET-key",
		"ANTHROPIC_AUTH_TOKEN":          "ENVSECRET-token",
		"ANTHROPIC_WEBHOOK_SIGNING_KEY": "ENVSECRET-webhook",
		"ANTHROPIC_BASE_URL":            "http://127.0.0.1:1",
		"ANTHROPIC_PROFILE":             "ENVSECRET-profile",
	} {
		t.Setenv(name, value)
	}
	s := serve(t, stream(seq(start, textBlock(0, "Hi."), ended("end_turn"), stop)...))
	_, err := newProvider(t, s).Stream(context.Background(), ask("x"), nil)
	require.NoError(t, err)
	header := s.request(0).Header
	require.Equal(t, "Bearer "+testKey, header.Get("Authorization"))
	require.Empty(t, header.Get("X-Api-Key"))
	require.NotContains(t, strings.ToLower(fmt.Sprint(header)), "envsecret")
}

func TestThinkingIsOnlyASignOfLife(t *testing.T) {
	s := serve(t, stream(seq(start,
		blockStart(0, `{"type":"thinking","thinking":"","signature":""}`),
		blockDelta(0, `{"type":"thinking_delta","thinking":"PONDERING"}`),
		blockDelta(0, `{"type":"signature_delta","signature":"sig"}`),
		blockStop(0),
		textBlock(1, "Hello."), ended("end_turn"), stop)...))
	signals := 0
	var said strings.Builder
	req := ask("x")
	req.OnThinking = func() { signals++ }
	resp, err := newProvider(t, s).Stream(context.Background(), req, func(d string) error { said.WriteString(d); return nil })
	require.NoError(t, err)
	require.Equal(t, 3, signals)
	require.Equal(t, "Hello.", said.String())
	require.Equal(t, "Hello.", resp.Message.Text)
}
