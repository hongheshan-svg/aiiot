package appapi

// The wake word of a device: its sensitivity and the owner's consent to record
// it for training.

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/wakeword"
)

type wakeRecordingBody struct {
	// Available: the server has a consent text; its version is what agreeing
	// names.
	Available bool       `json:"available"`
	Version   *string    `json:"version"`
	Granted   bool       `json:"granted"`
	GrantedAt *time.Time `json:"granted_at"`
	Count     int        `json:"count"`
	// EarlierCount of them were recorded under an earlier text. They are not
	// used unless EarlierCovered.
	EarlierCount   int  `json:"earlier_count"`
	EarlierCovered bool `json:"earlier_covered"`
}

// wakeCheckBody is the consent to the second check: the audio of a wake word
// goes to a provider of kind SentTo, named ProviderName where that is known, to
// tell whether the word was said. The platform does not keep it.
type wakeCheckBody struct {
	Available      bool       `json:"available"`
	Version        *string    `json:"version"`
	Granted        bool       `json:"granted"`
	GrantedAt      *time.Time `json:"granted_at"`
	Purpose        string     `json:"purpose"`
	SentTo         string     `json:"sent_to"`
	ProviderName   *string    `json:"provider_name"`
	KeptByPlatform bool       `json:"kept_by_platform"`
}

type wakeWordBody struct {
	Phrase   *string `json:"phrase"`
	Language *string `json:"language"`
	// Sensitivity is in force: the owner's choice, else the product's default.
	Sensitivity string  `json:"sensitivity"`
	Chosen      *string `json:"chosen"`
	Default     string  `json:"default"`
	// AppliedToDevice is false while no firmware takes the setting.
	AppliedToDevice bool              `json:"applied_to_device"`
	Recording       wakeRecordingBody `json:"recording"`
	SecondCheck     wakeCheckBody     `json:"second_check"`
}

type sensitivityRequest struct {
	Sensitivity jsontext.Value `json:"sensitivity"`
	level       string
}

func (b *sensitivityRequest) Validate(f *rest.Fields) {
	switch {
	case len(b.Sensitivity) == 0:
		f.Add("sensitivity", iam.Required)
	case b.Sensitivity.Kind() == 'n':
	case json.Unmarshal(b.Sensitivity, &b.level) != nil || !wakeword.ValidSensitivity(b.level):
		f.Add("sensitivity", iam.NotAllowed)
	}
}

type recordingConsentRequest struct {
	Version *string `json:"version"`
	// IncludeEarlier lets the consent cover what was recorded under an earlier
	// text too.
	IncludeEarlier bool `json:"include_earlier"`
}

func (b *recordingConsentRequest) Validate(f *rest.Fields) {
	(&consentRequest{Version: b.Version}).Validate(f)
}

type consentRequest struct {
	Version *string `json:"version"`
}

func (b *consentRequest) Validate(f *rest.Fields) {
	if f.Required("version", b.Version) {
		f.Length("version", *b.Version, 1, 64)
	}
}

func wakeError(err error) error {
	switch {
	case errors.Is(err, wakeword.ErrNoVoice):
		return rest.E(http.StatusConflict, "wake_word.unsupported")
	case errors.Is(err, wakeword.ErrUnavailable):
		return rest.E(http.StatusConflict, "wake_recording.unavailable")
	case errors.Is(err, wakeword.ErrOutdated):
		return rest.E(http.StatusConflict, "wake_recording.consent_outdated")
	case errors.Is(err, device.ErrNotBound):
		return rest.E(http.StatusNotFound, "device.not_found")
	}
	return err
}

// checkError is wakeError for the consent to the second check.
func checkError(err error) error {
	switch {
	case errors.Is(err, wakeword.ErrUnavailable):
		return rest.E(http.StatusConflict, "wake_check.unavailable")
	case errors.Is(err, wakeword.ErrOutdated):
		return rest.E(http.StatusConflict, "wake_check.consent_outdated")
	}
	return wakeError(err)
}

func init() {
	register(func(rt *Routes, d *Deps) {
		var wakes *wakeword.Service

		// view is what a device of the caller has set.
		view := func(c *UserCall, a device.Access) (rest.Response, error) {
			ctx := c.Context()
			p, err := wakes.Profile(ctx, a.Device.ID)
			if err != nil {
				return rest.Response{}, err
			}
			out := wakeWordBody{Phrase: nullable(p.Phrase), Language: nullable(p.Language),
				Sensitivity: p.Sensitivity, Chosen: nullable(p.Chosen), Default: p.Default}
			version := wakes.Options().ConsentVersion
			out.Recording.Available, out.Recording.Version = version != "", nullable(version)
			check := wakes.Options().CheckConsentVersion
			settings, err := wakes.Settings(ctx, a.Device.ProductID)
			if err != nil {
				return rest.Response{}, wakeError(err)
			}
			provider, name, err := d.speechProvider(ctx, a.Device.ID)
			if err != nil {
				return rest.Response{}, err
			}
			out.SecondCheck = wakeCheckBody{Available: check != "" && settings.SecondCheck && provider != "",
				Version: nullable(check), Purpose: "wake_word_check", SentTo: "speech_provider", ProviderName: nullable(name)}
			// What was agreed to and recorded is the owner's to know.
			if a.Owner() {
				agreed, err := wakes.CheckConsent(ctx, a.Device.ID, provider)
				if err != nil {
					return rest.Response{}, err
				}
				if agreed != nil {
					out.SecondCheck.Granted, out.SecondCheck.GrantedAt = true, utc(&agreed.GrantedAt)
				}
				consent, err := wakes.Consent(ctx, a.Device.ID)
				if err != nil {
					return rest.Response{}, err
				}
				if consent != nil {
					out.Recording.Granted, out.Recording.GrantedAt = true, utc(&consent.GrantedAt)
				}
				if out.Recording.Count, err = wakes.Recordings(ctx, a.Device.ID); err != nil {
					return rest.Response{}, err
				}
				if out.Recording.EarlierCount, out.Recording.EarlierCovered, err = wakes.Earlier(ctx, a.Device.ID); err != nil {
					return rest.Response{}, err
				}
			}
			return rest.OK(out)
		}
		// device is the caller's, with a product that has wake words.
		of := func(c *UserCall, owner bool) (device.Access, error) {
			a, err := d.access(c)
			if err != nil {
				return a, err
			}
			if owner {
				if err := requireOwner(a); err != nil {
					return a, err
				}
			}
			if !slices.Contains(a.Device.Edges.Product.Capabilities, voiceCapability) {
				return a, wakeError(wakeword.ErrNoVoice)
			}
			return a, nil
		}
		wakes = wakeword.For(d.Infra, d.svc.devices)

		rt.User(http.MethodGet, "/devices/{device_id}/wake-word", func(c *UserCall) (rest.Response, error) {
			a, err := of(c, false)
			if err != nil {
				return rest.Response{}, err
			}
			return view(c, a)
		})

		rt.User(http.MethodPut, "/devices/{device_id}/wake-word/sensitivity", func(c *UserCall) (rest.Response, error) {
			a, err := of(c, true)
			if err != nil {
				return rest.Response{}, err
			}
			var in sensitivityRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if err := wakes.SetSensitivity(c.Context(), c.User.ID, a.Device.ID, in.level); err != nil {
				return rest.Response{}, wakeError(err)
			}
			return view(c, a)
		})

		audit := func(c *UserCall, a device.Access, action, version string) func(context.Context) error {
			detail := map[string]any{}
			if version != "" {
				detail["version"] = version
			}
			return func(ctx context.Context) error {
				return d.IAM.Audit(ctx, iam.Event{ActorType: iam.ActorUser, ActorID: c.User.ID, Action: action,
					TargetType: "device", TargetID: a.Device.ID, IP: c.Client().IP(), Detail: detail})
			}
		}

		rt.User(http.MethodPut, "/devices/{device_id}/wake-word/recording-consent", func(c *UserCall) (rest.Response, error) {
			a, err := of(c, true)
			if err != nil {
				return rest.Response{}, err
			}
			var in recordingConsentRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			_, err = wakes.Grant(c.Context(), c.User.ID, a.Device.ID, *in.Version, in.IncludeEarlier,
				audit(c, a, "wake_recording.consent_grant", *in.Version))
			if err != nil {
				return rest.Response{}, wakeError(err)
			}
			return view(c, a)
		})

		rt.User(http.MethodDelete, "/devices/{device_id}/wake-word/recording-consent", func(c *UserCall) (rest.Response, error) {
			a, err := of(c, true)
			if err != nil {
				return rest.Response{}, err
			}
			if err := wakes.Revoke(c.Context(), c.User.ID, a.Device.ID, audit(c, a, "wake_recording.consent_revoke", "")); err != nil {
				return rest.Response{}, wakeError(err)
			}
			return rest.NoContent()
		})

		rt.User(http.MethodPut, "/devices/{device_id}/wake-word/second-check-consent", func(c *UserCall) (rest.Response, error) {
			a, err := of(c, true)
			if err != nil {
				return rest.Response{}, err
			}
			var in consentRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			provider, _, err := d.speechProvider(c.Context(), a.Device.ID)
			if err != nil {
				return rest.Response{}, err
			}
			_, err = wakes.GrantCheck(c.Context(), c.User.ID, a.Device.ID, *in.Version, provider,
				audit(c, a, "wake_check.consent_grant", *in.Version))
			if err != nil {
				return rest.Response{}, checkError(err)
			}
			return view(c, a)
		})

		rt.User(http.MethodDelete, "/devices/{device_id}/wake-word/second-check-consent", func(c *UserCall) (rest.Response, error) {
			a, err := of(c, true)
			if err != nil {
				return rest.Response{}, err
			}
			if err := wakes.RevokeCheck(c.Context(), c.User.ID, a.Device.ID, audit(c, a, "wake_check.consent_revoke", "")); err != nil {
				return rest.Response{}, checkError(err)
			}
			return rest.NoContent()
		})
	})
}
