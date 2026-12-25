package llm_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/anthropic"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	_ "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/openaicompat"
)

func TestOpen(t *testing.T) {
	ctx := context.Background()
	for name, settings := range map[string]string{
		"anthropic":     `{"model":"claude-sonnet-5-6","effort":"medium"}`,
		"openai_compat": `{"base_url":"http://localhost:1/v1","model":"m","extra_body":{"thinking":{"type":"disabled"}}}`,
		"fake":          "",
	} {
		p, err := llm.Open(ctx, name, llm.Config{Settings: json.RawMessage(settings), Secret: "k"}, llm.Env{})
		require.NoError(t, err, name)
		require.NotNil(t, p, name)
	}

	// Unknown settings are mistakes, and stored settings cannot enable the
	// environment's credentials.
	for _, settings := range []string{`{"modle":"x"}`, `{"UseEnvironmentCredentials":true}`} {
		_, err := llm.Open(ctx, "anthropic", llm.Config{Settings: json.RawMessage(settings), Secret: "k"}, llm.Env{})
		require.ErrorContains(t, err, "unknown field")
	}
	_, err := llm.Open(ctx, "anthropic", llm.Config{}, llm.Env{})
	require.ErrorContains(t, err, "API key is required")
	_, err = llm.Open(ctx, "nope", llm.Config{}, llm.Env{})
	require.ErrorContains(t, err, "unknown driver")
}

func TestConfigNeverPrintsSecret(t *testing.T) {
	cfg := llm.Config{Settings: json.RawMessage(`{}`), Secret: "s3cret-value"}
	var log strings.Builder
	slog.New(slog.NewJSONHandler(&log, nil)).Info("x", "cfg", cfg, "ptr", &cfg)
	for _, s := range []string{fmt.Sprintf("%v %+v %#v %s", cfg, &cfg, cfg, cfg), log.String()} {
		require.NotContains(t, s, "s3cret-value")
	}
}

func TestErrorKinds(t *testing.T) {
	err := error(&llm.Error{Kind: llm.KindRateLimited, Provider: "x", Status: 429, Err: context.DeadlineExceeded})
	require.ErrorIs(t, err, llm.ErrRateLimited)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.False(t, errors.Is(err, llm.ErrAuth))
}
