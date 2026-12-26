package provider_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
)

// Errors end up in logs. What a vendor says about a rejected key may quote it
// in ways that nothing recognises.
func TestARejectedKeyIsReportedWithoutTheVendorsWords(t *testing.T) {
	for _, e := range []*provider.Error{
		{Kind: provider.KindAuth, Provider: "p", Status: 401, Code: "invalid_key", Message: "you sent kx9", Err: errors.New("body: kx9")},
		{Kind: provider.KindInvalidRequest, Provider: "p", Status: 403, Code: "invalid_key", Message: "you sent kx9"},
		{Kind: provider.KindAuth, Provider: "p", Code: "invalid_key", Message: "you sent kx9"},
	} {
		require.NotContains(t, e.Error(), "kx9")
		require.Contains(t, e.Error(), "invalid_key")
	}
	said := (&provider.Error{Kind: provider.KindInvalidRequest, Provider: "p", Status: 400, Message: "no such model"}).Error()
	require.Contains(t, said, "no such model")
}
