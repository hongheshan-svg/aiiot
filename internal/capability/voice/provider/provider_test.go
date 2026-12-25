package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestConfigNeverPrintsSecret(t *testing.T) {
	cfg := Config{Settings: json.RawMessage(`{}`), Secret: "s3cret-value"}
	var log strings.Builder
	slog.New(slog.NewJSONHandler(&log, nil)).Info("x", "cfg", cfg, "ptr", &cfg)
	for _, s := range []string{fmt.Sprintf("%v %+v %#v %s", cfg, &cfg, cfg, cfg), log.String()} {
		require.NotContains(t, s, "s3cret-value")
	}
}

func TestDecodeSettings(t *testing.T) {
	var dst struct {
		N int `json:"n"`
	}
	require.NoError(t, DecodeSettings(nil, &dst))
	require.NoError(t, DecodeSettings(json.RawMessage(`{"n":2}`), &dst))
	require.Equal(t, 2, dst.N)
	for settings, want := range map[string]string{
		`{`:                 "not a valid JSON object",
		`{"n":"s3cret"}`:    `field "n" has the wrong type`,
		`{"nope":"s3cret"}`: `unknown field "nope"`,
	} {
		err := DecodeSettings(json.RawMessage(settings), &dst)
		require.ErrorContains(t, err, want)
		require.NotContains(t, err.Error(), "s3cret")
	}
}

func TestErrorKinds(t *testing.T) {
	err := error(&Error{Kind: KindRateLimited, Provider: "x", Status: 429, Err: context.DeadlineExceeded})
	require.ErrorIs(t, err, ErrRateLimited)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.False(t, errors.Is(err, ErrAuth))
	require.False(t, Retryable(err))

	err = &Error{Kind: KindUnavailable, Provider: "x", Err: fmt.Errorf("read: %w", io.EOF)}
	require.NotErrorIs(t, err, io.EOF)
	require.True(t, Retryable(err))
	require.True(t, Retryable(&Error{Kind: KindOverloaded}))
	require.False(t, Retryable(&Error{Kind: KindUnsupportedLanguage}))

	require.ErrorIs(t, ContextError("x", context.DeadlineExceeded), ErrTimeout)
	require.Equal(t, context.Canceled, ContextError("x", context.Canceled))
}
