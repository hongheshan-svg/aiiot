package appapi

import (
	"cmp"
	"context"
	"net/http"
	"slices"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/catalog"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
)

// defaultColor is used by a brand that has not chosen one: the contract
// requires a colour.
const defaultColor = "#1F7A6C"

// The optional features that the server may be unable to provide. One that it
// cannot is left out even when a brand wants it.
const (
	featureVoiceClone = "voice_clone"
	featureVoiceprint = "voiceprint"
	featureCustom     = "custom_agents"
)

func (d *Deps) provides(feature string) bool {
	if feature != featureVoiceClone && feature != featureVoiceprint {
		return true
	}
	return slices.Contains(d.Provided, feature)
}

// hasVoiceprint reports whether voiceprints are on for the brand: it wants the
// feature, and the tenant has a speaker service to provide it with.
func (d *Deps) hasVoiceprint(ctx context.Context, b *ent.Brand) bool {
	return slices.Contains(b.Features, featureVoiceprint) && d.providesVoiceprint(ctx)
}

func (d *Deps) providesVoiceprint(ctx context.Context) bool {
	if d.provides(featureVoiceprint) {
		return true
	}
	if d.svc.voiceprints == nil {
		return false
	}
	ok, err := d.svc.voiceprints.Configured(ctx)
	if err != nil && d.Infra.Log != nil {
		d.Infra.Log.Warn("could not look for a speaker service", "error", err)
	}
	return ok
}

// enabled reports whether an optional feature is on for a brand.
func (d *Deps) enabled(b *ent.Brand, feature string) bool {
	return slices.Contains(b.Features, feature) && d.provides(feature)
}

// The features that stand for the sign-in methods of a brand.
const (
	featureSMS   = "sms_login"
	featureEmail = "email_login"
)

type brandBody struct {
	Name              string       `json:"name"`
	LogoURL           *string      `json:"logo_url"`
	PrimaryColor      string       `json:"primary_color"`
	SecondaryColor    *string      `json:"secondary_color"`
	DarkMode          string       `json:"dark_mode"`
	SupportURL        *string      `json:"support_url"`
	PrivacyURL        *string      `json:"privacy_url"`
	TermsURL          *string      `json:"terms_url"`
	Features          []string     `json:"features"`
	DefaultLocale     string       `json:"default_locale"`
	SupportedLocales  []string     `json:"supported_locales"`
	PhoneCallingCodes []string     `json:"phone_calling_codes"`
	Regions           []regionBody `json:"regions"`
	TermsVersion      string       `json:"terms_version"`
	VoiceCloneLimit   int          `json:"voice_clone_limit"`
}

type regionBody struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	APIBaseURL string `json:"api_base_url"`
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Public(http.MethodGet, "/brand", func(c *Call) (rest.Response, error) {
			b := c.Brand
			// localized takes a text in the first preferred language that has
			// one, falling back to that of the default language.
			preferred := catalog.Preferences(c.Header("Accept-Language"))
			localized := func(fallback string, field func(core.BrandText) string) string {
				for _, tag := range preferred {
					if tag == b.DefaultLocale {
						break
					}
					if text, ok := b.Localized[tag]; ok && field(text) != "" {
						return field(text)
					}
				}
				return fallback
			}
			features := []string{}
			if d.IAM.Offers(c.Context(), b, iam.LoginSMS) {
				features = append(features, featureSMS)
			}
			if d.IAM.Offers(c.Context(), b, iam.LoginEmail) {
				features = append(features, featureEmail)
			}
			clones, err := d.canClone(c.Context())
			if err != nil {
				return rest.Response{}, err
			}
			limit := 0
			for _, f := range b.Features {
				if f == featureSMS || f == featureEmail || slices.Contains(features, f) {
					continue
				}
				if f == featureVoiceClone {
					if !clones {
						continue
					}
					limit = b.VoiceCloneLimit
				}
				if f == featureVoiceprint && d.providesVoiceprint(c.Context()) || f != featureVoiceprint && d.provides(f) {
					features = append(features, f)
				}
			}
			supported := slices.Clone(b.SupportedLocales)
			if !slices.Contains(supported, b.DefaultLocale) {
				supported = append(supported, b.DefaultLocale)
			}
			out := brandBody{
				Name:              localized(b.Name, func(t core.BrandText) string { return t.Name }),
				LogoURL:           nullable(b.LogoURL),
				PrimaryColor:      cmp.Or(b.PrimaryColor, defaultColor),
				SecondaryColor:    nullable(b.SecondaryColor),
				DarkMode:          string(b.DarkMode),
				SupportURL:        nullable(localized(b.SupportURL, func(t core.BrandText) string { return t.SupportURL })),
				PrivacyURL:        nullable(localized(b.PrivacyURL, func(t core.BrandText) string { return t.PrivacyURL })),
				TermsURL:          nullable(localized(b.TermsURL, func(t core.BrandText) string { return t.TermsURL })),
				Features:          features,
				DefaultLocale:     b.DefaultLocale,
				SupportedLocales:  supported,
				PhoneCallingCodes: b.PhoneCountryCodes,
				Regions:           []regionBody{},
				TermsVersion:      b.TermsVersion,
				VoiceCloneLimit:   limit,
			}
			for _, r := range b.Regions {
				out.Regions = append(out.Regions, regionBody{Code: r.Code, Name: r.Name, APIBaseURL: r.APIBaseURL})
			}
			return rest.OK(out)
		})
	})
}
