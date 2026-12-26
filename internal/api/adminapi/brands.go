package adminapi

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
)

const brandNotFound = "brand.not_found"

type brandDetail struct {
	ID     uuid.UUID `json:"id"`
	AppKey string    `json:"app_key"`
	Name   string    `json:"name"`
	// LogoURL and CustomDomain are shown only; the console cannot set them.
	LogoURL           string                    `json:"logo_url"`
	CustomDomain      *string                   `json:"custom_domain"`
	PrimaryColor      string                    `json:"primary_color"`
	SecondaryColor    string                    `json:"secondary_color"`
	DarkMode          string                    `json:"dark_mode"`
	ActivationMessage string                    `json:"activation_message"`
	SupportURL        string                    `json:"support_url"`
	PrivacyURL        string                    `json:"privacy_url"`
	TermsURL          string                    `json:"terms_url"`
	TermsVersion      string                    `json:"terms_version"`
	Features          []string                  `json:"features"`
	LoginMethods      []string                  `json:"login_methods"`
	DefaultLocale     string                    `json:"default_locale"`
	SupportedLocales  []string                  `json:"supported_locales"`
	Localized         map[string]core.BrandText `json:"localized"`
	PhoneCallingCodes []string                  `json:"phone_calling_codes"`
	Regions           []core.Region             `json:"regions"`
	VoiceCloneLimit   int                       `json:"voice_clone_limit"`
	UpdatedAt         time.Time                 `json:"updated_at"`
}

func brandDetailView(b *ent.Brand) brandDetail {
	localized := b.Localized
	if localized == nil {
		localized = map[string]core.BrandText{}
	}
	return brandDetail{ID: b.ID, AppKey: b.AppKey, Name: b.Name, LogoURL: b.LogoURL, CustomDomain: b.CustomDomain,
		PrimaryColor: b.PrimaryColor, SecondaryColor: b.SecondaryColor, DarkMode: string(b.DarkMode),
		ActivationMessage: b.ActivationMessage, SupportURL: b.SupportURL, PrivacyURL: b.PrivacyURL, TermsURL: b.TermsURL,
		TermsVersion: b.TermsVersion, Features: append([]string{}, b.Features...),
		LoginMethods: append([]string{}, b.LoginMethods...), DefaultLocale: b.DefaultLocale,
		SupportedLocales: append([]string{}, b.SupportedLocales...), Localized: localized,
		PhoneCallingCodes: append([]string{}, b.PhoneCountryCodes...), Regions: append([]core.Region{}, b.Regions...),
		VoiceCloneLimit: b.VoiceCloneLimit, UpdatedAt: b.UpdatedAt.UTC()}
}

// brandUpdate has the fields of iam.BrandChange in its order.
type brandUpdate struct {
	Name              *string                    `json:"name"`
	PrimaryColor      *string                    `json:"primary_color"`
	SecondaryColor    *string                    `json:"secondary_color"`
	DarkMode          *string                    `json:"dark_mode"`
	ActivationMessage *string                    `json:"activation_message"`
	SupportURL        *string                    `json:"support_url"`
	PrivacyURL        *string                    `json:"privacy_url"`
	TermsURL          *string                    `json:"terms_url"`
	DefaultLocale     *string                    `json:"default_locale"`
	TermsVersion      *string                    `json:"terms_version"`
	Features          *[]string                  `json:"features"`
	SupportedLocales  *[]string                  `json:"supported_locales"`
	PhoneCallingCodes *[]string                  `json:"phone_calling_codes"`
	LoginMethods      *[]string                  `json:"login_methods"`
	Localized         *map[string]core.BrandText `json:"localized"`
	Regions           *[]core.Region             `json:"regions"`
	VoiceCloneLimit   *int                       `json:"voice_clone_limit"`
}

// The values are checked where they are stored, against the brand as it is.
func (*brandUpdate) Validate(*rest.Fields) {}

// moderateBrand checks the texts that devices show or speak, which a child
// meets.
func moderateBrand(c *Call, d *Deps, id uuid.UUID, in *brandUpdate) error {
	texts := map[string]string{}
	if in.Localized != nil {
		for language, t := range *in.Localized {
			if t.ActivationMessage != "" {
				texts[language] = t.ActivationMessage
			}
		}
	}
	if value(in.ActivationMessage) == "" && len(texts) == 0 {
		return nil
	}
	b, err := d.IAM.BrandByID(c.Context(), id)
	if err != nil {
		return err
	}
	check := func(text, language string) error {
		if d.Moderator == nil {
			return errors.New("adminapi: no moderator is configured")
		}
		blocked, err := d.Moderator(c.Context(), text, language)
		if err == nil && blocked {
			err = rest.E(http.StatusUnprocessableEntity, "brand.content_rejected")
		}
		return err
	}
	if text := value(in.ActivationMessage); text != "" {
		language := b.DefaultLocale
		if in.DefaultLocale != nil {
			language = *in.DefaultLocale
		}
		if err := check(text, language); err != nil {
			return err
		}
	}
	for _, language := range slices.Sorted(maps.Keys(texts)) {
		if err := check(texts[language], language); err != nil {
			return err
		}
	}
	return nil
}

func brandError(err error) error {
	if errors.Is(err, iam.ErrBrandNotFound) {
		return rest.E(http.StatusNotFound, brandNotFound)
	}
	return err
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodGet, "/brands", iam.BrandRead, func(c *Call) (rest.Response, error) {
			page, err := c.Page("brands")
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := d.IAM.Brands(c.Context(), page.After, page.Fetch())
			if err != nil {
				return rest.Response{}, err
			}
			list, err := rest.Paginate(page, rows, func(b *ent.Brand) uuid.UUID { return b.ID }, brandDetailView)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})

		rt.Tenant(http.MethodGet, "/brands/{brand_id}", iam.BrandRead, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("brand_id", brandNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			b, err := d.IAM.BrandByID(c.Context(), id)
			if err != nil {
				return rest.Response{}, brandError(err)
			}
			return rest.OK(brandDetailView(b))
		})

		rt.Tenant(http.MethodPatch, "/brands/{brand_id}", iam.BrandManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("brand_id", brandNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in brandUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.EmptyObject() {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			if err := moderateBrand(c, d, id, &in); err != nil {
				return rest.Response{}, brandError(err)
			}
			b, err := d.IAM.UpdateBrand(c.Context(), c.Actor(), id, iam.BrandChange(in), c.Members())
			if err != nil {
				return rest.Response{}, brandError(err)
			}
			return rest.OK(brandDetailView(b))
		})
	})
}
