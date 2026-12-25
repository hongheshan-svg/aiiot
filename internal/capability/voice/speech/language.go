package speech

import (
	"fmt"

	"golang.org/x/text/language"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
)

// ParseLanguage splits a BCP 47 tag into its language and, if the tag names
// one, its region: "es-ES" gives "es" and "ES", "zh-Hans" gives "zh" and "".
// Deprecated and extended forms are normalised. A tag that is not valid is an
// unsupported language.
func ParseLanguage(providerName, tag string) (base, region string, err error) {
	t, perr := language.Parse(tag)
	b, _, r := t.Raw()
	if perr != nil || b.String() == "und" {
		return "", "", UnsupportedLanguage(providerName, tag)
	}
	if r.String() != "ZZ" {
		region = r.String()
	}
	return b.String(), region, nil
}

// UnsupportedLanguage is the error for a language a provider cannot handle.
func UnsupportedLanguage(providerName, tag string) error {
	return &provider.Error{
		Kind:     provider.KindUnsupportedLanguage,
		Provider: providerName,
		Message:  fmt.Sprintf("language %q", tag),
	}
}
