package llm_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/anthropic"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/openaicompat"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
)

func TestOpen(t *testing.T) {
	ctx := context.Background()
	for name, settings := range map[string]string{
		"anthropic":     `{"model":"claude-sonnet-5-6","effort":"medium"}`,
		"openai_compat": `{"base_url":"http://localhost:1/v1","model":"m","extra_body":{"thinking":{"type":"disabled"}}}`,
		"fake":          "",
	} {
		p, err := llm.Open(ctx, name, provider.Config{Settings: json.RawMessage(settings), Secret: "k"}, provider.Env{})
		require.NoError(t, err, name)
		require.NotNil(t, p, name)
	}

	// Unknown settings are mistakes, and stored settings cannot enable the
	// environment's credentials.
	for _, settings := range []string{`{"modle":"x"}`, `{"UseEnvironmentCredentials":true}`} {
		_, err := llm.Open(ctx, "anthropic", provider.Config{Settings: json.RawMessage(settings), Secret: "k"}, provider.Env{})
		require.ErrorContains(t, err, "unknown field")
	}
	_, err := llm.Open(ctx, "anthropic", provider.Config{}, provider.Env{})
	require.ErrorContains(t, err, "API key is required")
	_, err = llm.Open(ctx, "nope", provider.Config{}, provider.Env{})
	require.ErrorContains(t, err, "unknown driver")
}
