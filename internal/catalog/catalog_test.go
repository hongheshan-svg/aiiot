package catalog_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/catalog"
)

// Every error code of the contracts has a text in every language.
func TestEveryErrorCodeHasText(t *testing.T) {
	require.Equal(t, []string{"en", "zh"}, catalog.Languages())
	for _, load := range []func() (*apitest.Contract, error){apitest.App, apitest.Admin} {
		c, err := load()
		require.NoError(t, err)
		codes := c.ErrorCodes()
		require.NotEmpty(t, codes)
		for _, code := range codes {
			for _, lang := range catalog.Languages() {
				require.True(t, catalog.Has(lang, "error."+code), "%s has no text for %s", lang, code)
			}
		}
	}
	for _, key := range []string{"field.required", "field.too_short", "field.too_long", "field.invalid_format",
		"field.out_of_range", "field.not_allowed", "field.read_only", "field.unknown",
		"user.default_nickname", "sms.sign_in_code"} {
		for _, lang := range catalog.Languages() {
			require.True(t, catalog.Has(lang, key), "%s has no text for %s", lang, key)
		}
	}
}

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		header   string
		fallback []string
		want     string
	}{
		{"en-GB", nil, "en"},
		{"zh-Hant-TW", nil, "zh"},
		{"fr, en;q=0.5", nil, "en"},
		{"zh;q=0.2, en-US;q=0.9", nil, "en"},
		{"fr", []string{"en-US"}, "en"},
		{"", []string{"", "en"}, "en"},
		{"*", nil, "zh"},
		{";;;", []string{"en"}, "en"},
		{"", nil, "zh"},
	} {
		require.Equal(t, c.want, catalog.Match(c.header, c.fallback...), "%q %v", c.header, c.fallback)
	}
	require.Equal(t, []string{"en-GB", "en"}, catalog.Preferences("en-GB"))
}
