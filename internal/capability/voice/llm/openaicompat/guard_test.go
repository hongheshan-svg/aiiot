package openaicompat

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
)

// Without an allowance a base URL inside the server's network is not called.
func TestRefusesPrivateAddress(t *testing.T) {
	s := serve(t, stream(content("secret of the internal host"), done))
	p := newProvider(t, s, func(c *Config) { c.Egress = nil })
	_, err := p.Stream(context.Background(), ask("x"), nil)
	require.ErrorIs(t, err, provider.ErrInvalidRequest)
	require.ErrorIs(t, err, egress.ErrNotPublic)
	require.ErrorContains(t, err, egress.Setting)
	require.NotContains(t, err.Error(), testKey)
	require.False(t, provider.Retryable(err))
	s.mu.Lock()
	defer s.mu.Unlock()
	require.Empty(t, s.requests)
}

func TestReasoningIsOnlyASignOfLife(t *testing.T) {
	s := serve(t, stream(delta(`{"reasoning_content":"PONDERING"}`), delta(`{"reasoning_content":" more"}`),
		content("Hello."), finish("stop"), done))
	signals := 0
	var said []string
	req := ask("x")
	req.OnThinking = func() { signals++ }
	resp, err := newProvider(t, s).Stream(context.Background(), req, collect(&said))
	require.NoError(t, err)
	require.Equal(t, 2, signals)
	require.Equal(t, []string{"Hello."}, said)
	require.Equal(t, "Hello.", resp.Message.Text)
}
