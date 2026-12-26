package iam

// What the console changes of a brand.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entbrand "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/brand"
)

// ErrBrandNotFound: the tenant has no such brand.
var ErrBrandNotFound = errors.New("iam: no such brand")

// Features are the optional features a brand can switch on.
var Features = []string{"blufi", "custom_agents", "voice_clone", "voiceprint"}

// Limits of the values of a brand.
const (
	maxVoiceClones  = 100 // cloned voices of one user
	maxBrandName    = 100
	maxActivation   = 200
	maxURL          = 2000
	maxTermsVersion = 64
	maxListed       = 50
	maxRegionCode   = 32
)

var (
	colorRE       = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	callingCodeRE = regexp.MustCompile(`^\+[1-9][0-9]{0,2}$`)
)

// BrandChange changes the fields that are not nil. An empty string clears an
// optional one.
type BrandChange struct {
	Name, PrimaryColor, SecondaryColor, DarkMode, ActivationMessage, SupportURL, PrivacyURL, TermsURL,
	DefaultLocale, TermsVersion *string
	Features, SupportedLocales, PhoneCallingCodes, LoginMethods *[]string
	Localized                                                   *map[string]core.BrandText
	Regions                                                     *[]core.Region
	VoiceCloneLimit                                             *int
}

// Brands lists up to limit brands of the tenant after the given one.
func (s *Service) Brands(ctx context.Context, after uuid.UUID, limit int) ([]*ent.Brand, error) {
	q := s.store.Client(ctx).Brand.Query().Order(entbrand.ByID()).Limit(limit)
	if after != uuid.Nil {
		q.Where(entbrand.IDGT(after))
	}
	out, err := q.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("iam: list brands: %w", err)
	}
	return out, nil
}

// BrandByID returns one brand of the tenant.
func (s *Service) BrandByID(ctx context.Context, id uuid.UUID) (*ent.Brand, error) {
	b, err := s.store.Client(ctx).Brand.Query().Where(entbrand.ID(id)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrBrandNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("iam: find the brand: %w", err)
	}
	return b, nil
}

// UpdateBrand applies a change and writes the audit entry, which names the
// changed members, in one transaction. Apps see it at their next request.
func (s *Service) UpdateBrand(ctx context.Context, actor Actor, id uuid.UUID, in BrandChange, changed []string) (*ent.Brand, error) {
	var out *ent.Brand
	err := s.tx(ctx, func(ctx context.Context) error {
		// The write first makes two changes of one brand take turns, so that
		// each is checked against what the other has left.
		n, err := s.store.Client(ctx).Brand.Update().Where(entbrand.ID(id)).SetUpdatedAt(s.utc()).Save(ctx)
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrBrandNotFound
		}
		old, err := s.BrandByID(ctx, id)
		if err != nil {
			return err
		}
		if err := in.check(old); err != nil {
			return err
		}
		if out, err = in.apply(s.store.Client(ctx).Brand.UpdateOneID(id)).Save(ctx); err != nil {
			return err
		}
		detail := map[string]any{"changed": changed}
		if in.Features != nil {
			detail["features"] = out.Features
		}
		if in.VoiceCloneLimit != nil {
			detail["voice_clone_limit"] = out.VoiceCloneLimit
		}
		if in.LoginMethods != nil {
			detail["login_methods"] = out.LoginMethods
		}
		return s.Audit(ctx, actor.event("brand.update", "brand", id, detail))
	})
	if v, ok := validation(err); ok {
		return nil, v
	}
	if err != nil {
		return nil, fmt.Errorf("iam: change the brand: %w", err)
	}
	return out, nil
}

func (in BrandChange) apply(u *ent.BrandUpdateOne) *ent.BrandUpdateOne {
	u.SetNillableName(in.Name).SetNillablePrimaryColor(in.PrimaryColor).SetNillableSecondaryColor(in.SecondaryColor).
		SetNillableActivationMessage(in.ActivationMessage).SetNillableSupportURL(in.SupportURL).
		SetNillablePrivacyURL(in.PrivacyURL).SetNillableTermsURL(in.TermsURL).
		SetNillableDefaultLocale(in.DefaultLocale).SetNillableTermsVersion(in.TermsVersion)
	if in.DarkMode != nil {
		u.SetDarkMode(entbrand.DarkMode(*in.DarkMode))
	}
	if in.Features != nil {
		u.SetFeatures(*in.Features)
	}
	if in.SupportedLocales != nil {
		u.SetSupportedLocales(*in.SupportedLocales)
	}
	if in.PhoneCallingCodes != nil {
		u.SetPhoneCountryCodes(*in.PhoneCallingCodes)
	}
	if in.LoginMethods != nil {
		u.SetLoginMethods(*in.LoginMethods)
	}
	if in.Localized != nil {
		u.SetLocalized(*in.Localized)
	}
	if in.Regions != nil {
		u.SetRegions(*in.Regions)
	}
	u.SetNillableVoiceCloneLimit(in.VoiceCloneLimit)
	return u
}

// check refuses what the values of a change may not be, given the brand as it
// is. The refusals are joined.
func (in BrandChange) check(old *ent.Brand) error {
	var refused []error
	add := func(field, reason string) { refused = append(refused, &Invalid{field, reason}) }
	text := func(field, v string, lowest, highest int) {
		switch n := utf8.RuneCountInString(v); {
		case n < lowest || (lowest > 0 && strings.TrimSpace(v) == ""):
			add(field, TooShort)
		case n > highest:
			add(field, TooLong)
		case strings.ContainsFunc(v, unicode.IsControl):
			add(field, InvalidFormat)
		}
	}
	link := func(field, v string) {
		if v == "" {
			return
		}
		u, err := url.Parse(v)
		switch {
		case len(v) > maxURL:
			add(field, TooLong)
		case err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil:
			add(field, InvalidFormat)
		}
	}
	each := func(field string, p *[]string, lowest int, ok func(string) bool) {
		if p == nil {
			return
		}
		list := *p
		switch {
		case len(list) < lowest:
			add(field, Required)
		case len(list) > maxListed:
			add(field, TooLong)
		default:
			for i, v := range list {
				if !ok(v) || slices.Contains(list[:i], v) {
					add(field, NotAllowed)
					return
				}
			}
		}
	}
	optional := func(field string, p *string, check func(string, string)) {
		if p != nil {
			check(field, *p)
		}
	}
	color := func(field, v string) {
		if v != "" && !colorRE.MatchString(v) {
			add(field, InvalidFormat)
		}
	}
	language := func(v string) bool { return v != "" && core.ParseLanguage(v) == v }

	optional("name", in.Name, func(f, v string) { text(f, v, 1, maxBrandName) })
	optional("activation_message", in.ActivationMessage, func(f, v string) { text(f, v, 0, maxActivation) })
	optional("terms_version", in.TermsVersion, func(f, v string) { text(f, v, 0, maxTermsVersion) })
	optional("primary_color", in.PrimaryColor, color)
	optional("secondary_color", in.SecondaryColor, color)
	optional("support_url", in.SupportURL, link)
	optional("privacy_url", in.PrivacyURL, link)
	optional("terms_url", in.TermsURL, link)
	if in.DarkMode != nil && entbrand.DarkModeValidator(entbrand.DarkMode(*in.DarkMode)) != nil {
		add("dark_mode", NotAllowed)
	}
	if in.DefaultLocale != nil && !language(*in.DefaultLocale) {
		add("default_locale", InvalidFormat)
	}
	if n := in.VoiceCloneLimit; n != nil && (*n < 0 || *n > maxVoiceClones) {
		add("voice_clone_limit", NotAllowed)
	}
	each("features", in.Features, 0, func(v string) bool { return slices.Contains(Features, v) })
	each("supported_locales", in.SupportedLocales, 1, language)
	each("phone_calling_codes", in.PhoneCallingCodes, 1, callingCodeRE.MatchString)
	each("login_methods", in.LoginMethods, 1, func(v string) bool { return v == LoginSMS || v == LoginEmail })

	// The language of the single-valued texts is one of those offered.
	if in.DefaultLocale != nil || in.SupportedLocales != nil {
		def, supported := old.DefaultLocale, old.SupportedLocales
		if in.DefaultLocale != nil {
			def = *in.DefaultLocale
		}
		if in.SupportedLocales != nil {
			supported = *in.SupportedLocales
		}
		if !slices.Contains(supported, def) {
			field := "supported_locales"
			if in.SupportedLocales == nil {
				field = "default_locale"
			}
			add(field, NotAllowed)
		}
	}
	if in.Localized != nil {
		if len(*in.Localized) > maxListed {
			add("localized", TooLong)
		} else {
			for tag, t := range *in.Localized {
				if !language(tag) {
					add("localized", InvalidFormat)
					break
				}
				text("localized.name", t.Name, 0, maxBrandName)
				text("localized.activation_message", t.ActivationMessage, 0, maxActivation)
				link("localized.support_url", t.SupportURL)
				link("localized.privacy_url", t.PrivacyURL)
				link("localized.terms_url", t.TermsURL)
			}
		}
	}
	if in.Regions != nil {
		if len(*in.Regions) > maxListed {
			add("regions", TooLong)
		} else {
			seen := map[string]bool{}
			for _, r := range *in.Regions {
				text("regions.code", r.Code, 1, maxRegionCode)
				text("regions.name", r.Name, 1, maxBrandName)
				if r.APIBaseURL == "" {
					add("regions.api_base_url", Required)
				}
				link("regions.api_base_url", r.APIBaseURL)
				if seen[r.Code] {
					add("regions.code", NotAllowed)
				}
				seen[r.Code] = true
			}
		}
	}
	return errors.Join(refused...)
}
