package main

import (
	"errors"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/adminapi"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/credential"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
)

// The console's check refuses what the operator command refuses, and names the
// field.
func TestConsoleCredentialCheck(t *testing.T) {
	sealer, err := crypto.NewSealer(make([]byte, 32))
	require.NoError(t, err)
	check := credentialCheck(sealer, driver.Env{})
	tenant, id := uuid.New(), uuid.New()
	typed := func(s string) *string { return &s }
	compat := map[string]any{"base_url": "https://example.com/v1", "model": "m"}
	for name, c := range map[string]struct {
		kind, provider string
		config         map[string]any
		secret         string
		field, reason  string
	}{
		"fine":             {"llm", "openai_compat", compat, "made-up", "", ""},
		"unknown":          {"llm", "typo", nil, "made-up", "provider", iam.NotAllowed},
		"wrong kind":       {"tts", "openai_compat", nil, "made-up", "provider", iam.NotAllowed},
		"unknown setting":  {"llm", "anthropic", map[string]any{"nope": 1}, "made-up", "config", iam.InvalidFormat},
		"missing setting":  {"llm", "openai_compat", nil, "made-up", "config", iam.InvalidFormat},
		"missing secret":   {"asr", "doubao", nil, "", "secret", iam.Required},
		"malformed secret": {"tts", "doubao", nil, "two words", "secret", iam.InvalidFormat},
	} {
		err := check(t.Context(), adminapi.CredentialCheck{TenantID: tenant, ID: id, Kind: c.kind,
			Provider: c.provider, Config: c.config, Secret: typed(c.secret)})
		if c.field == "" {
			require.NoError(t, err, name)
			continue
		}
		refused, ok := errors.AsType[*iam.Invalid](err)
		require.True(t, ok, "%s: %v", name, err)
		require.Equal(t, iam.Invalid{Field: c.field, Reason: c.reason}, *refused, name)
	}
	// Without a new secret, the stored one is opened.
	sealed, err := credential.Seal(sealer, tenant, id, "made-up")
	require.NoError(t, err)
	stored := adminapi.CredentialCheck{TenantID: tenant, ID: id, Kind: "asr", Provider: "doubao", Sealed: sealed}
	require.NoError(t, check(t.Context(), stored))
	stored.ID = uuid.New()
	require.Error(t, check(t.Context(), stored))
}
