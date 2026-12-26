package appapi

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/family"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/voiceprint"
)

type voiceprintBody struct {
	State       string     `json:"state"`
	ConsentedAt *time.Time `json:"consented_at"`
}

type memberBody struct {
	ID         uuid.UUID      `json:"id"`
	Name       string         `json:"name"`
	Role       string         `json:"role"`
	AvatarURL  *string        `json:"avatar_url"`
	Voiceprint voiceprintBody `json:"voiceprint"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

type memberFields struct {
	Name      *string `json:"name"`
	Role      *string `json:"role"`
	AvatarURL *string `json:"avatar_url"`
}

func (in *memberFields) check(f *rest.Fields) {
	if in.Name != nil {
		*in.Name = strings.TrimSpace(*in.Name)
		f.Length("name", *in.Name, 1, 16)
	}
	if in.Role != nil && !slices.Contains([]string{"adult", "child"}, *in.Role) {
		f.Add("role", iam.NotAllowed)
	}
}

type memberCreate struct{ memberFields }

func (in *memberCreate) Validate(f *rest.Fields) {
	f.Required("name", in.Name)
	f.Required("role", in.Role)
	in.check(f)
}

type memberUpdate struct{ memberFields }

func (in *memberUpdate) Validate(f *rest.Fields) { in.check(f) }

// The limits of a voiceprint enrolment.
const (
	maxRecording = 2_000_000
	// enrolmentsPerHour bounds what one user can make the speaker service do.
	enrolmentsPerHour = 30
)

// statuses are those of the voiceprints of the caller's family.
func (d *Deps) statuses(c *UserCall) (map[uuid.UUID]voiceprint.Status, error) {
	if d.svc.voiceprints == nil {
		return nil, nil
	}
	// Where all of them are out of date, the locks go off with this.
	if _, err := d.svc.voiceprints.Usable(c.Context(), c.User.ID); err != nil {
		return nil, err
	}
	return d.svc.voiceprints.Statuses(c.Context(), c.User.ID)
}

func (d *Deps) memberView(ctx context.Context, m *ent.FamilyMember, voice voiceprint.Status) (memberBody, error) {
	avatar, err := d.address(ctx, m.AvatarURL)
	if err != nil {
		return memberBody{}, err
	}
	return memberBody{ID: m.ID, Name: m.Name, Role: string(m.Role), AvatarURL: avatar,
		Voiceprint: voiceprintBody{State: string(cmp.Or(voice.State, voiceprint.None)), ConsentedAt: voice.ConsentedAt},
		CreatedAt:  m.CreatedAt.UTC(), UpdatedAt: m.UpdatedAt.UTC()}, nil
}

func (d *Deps) memberAnswer(c *UserCall, status int, m *ent.FamilyMember, err error) (rest.Response, error) {
	switch {
	case errors.Is(err, family.ErrLimit):
		return rest.Response{}, rest.E(http.StatusConflict, "member.limit_reached")
	case errors.Is(err, family.ErrContent):
		return rest.Response{}, rest.E(http.StatusUnprocessableEntity, "member.content_rejected")
	case err != nil:
		return rest.Response{}, rest.Visible(err, "member.not_found")
	}
	statuses, err := d.statuses(c)
	if err != nil {
		return rest.Response{}, err
	}
	out, err := d.memberView(c.Context(), m, statuses[m.ID])
	if err != nil {
		return rest.Response{}, err
	}
	return rest.Response{Status: status, Body: out}, nil
}

func (c *UserCall) language() string {
	if c.User.Locale != "" {
		return c.User.Locale
	}
	return c.Brand.DefaultLocale
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.User(http.MethodGet, "/members", func(c *UserCall) (rest.Response, error) {
			p, err := c.Page("members", c.User.ID.String())
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := d.svc.family.List(c.Context(), c.User.ID, p.After, p.Fetch())
			if err != nil {
				return rest.Response{}, err
			}
			statuses, err := d.statuses(c)
			if err != nil {
				return rest.Response{}, err
			}
			out, err := pageEach(p, rows, func(m *ent.FamilyMember) uuid.UUID { return m.ID },
				func(m *ent.FamilyMember) (memberBody, error) { return d.memberView(c.Context(), m, statuses[m.ID]) })
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.User(http.MethodPost, "/members", func(c *UserCall) (rest.Response, error) {
			var in memberCreate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.User.ID.String(), func() (rest.Response, error) {
				if !d.hasVoiceprint(c.Context(), c.Brand) {
					return rest.Response{}, iam.ErrFeatureDisabled
				}
				avatar, err := d.avatar(c.Context(), c.User.ID, in.AvatarURL)
				if err != nil {
					return rest.Response{}, err
				}
				m, err := d.svc.family.Create(c.Context(), c.User.ID, c.language(),
					family.Fields{Name: in.Name, Role: in.Role, AvatarURL: avatar})
				return d.memberAnswer(c, http.StatusCreated, m, err)
			})
		})

		rt.User(http.MethodPatch, "/members/{member_id}", func(c *UserCall) (rest.Response, error) {
			id, err := c.PathID("member_id", "member.not_found")
			if err != nil {
				return rest.Response{}, err
			}
			if _, err := d.svc.family.Get(c.Context(), c.User.ID, id); err != nil {
				return rest.Response{}, rest.Visible(err, "member.not_found")
			}
			var in memberUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.EmptyObject() {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			if !d.hasVoiceprint(c.Context(), c.Brand) {
				return rest.Response{}, iam.ErrFeatureDisabled
			}
			avatar, err := d.avatar(c.Context(), c.User.ID, in.AvatarURL)
			if err != nil {
				return rest.Response{}, err
			}
			m, err := d.svc.family.Update(c.Context(), c.User.ID, id, c.language(),
				family.Fields{Name: in.Name, Role: in.Role, AvatarURL: avatar})
			return d.memberAnswer(c, http.StatusOK, m, err)
		})

		rt.User(http.MethodDelete, "/members/{member_id}", func(c *UserCall) (rest.Response, error) {
			id, err := c.PathID("member_id", "member.not_found")
			if err != nil {
				return rest.Response{}, err
			}
			if err := d.svc.family.Delete(c.Context(), c.User.ID, id); err != nil {
				return rest.Response{}, rest.Visible(err, "member.not_found")
			}
			return rest.NoContent()
		})

		rt.User(http.MethodPut, "/members/{member_id}/voiceprint", func(c *UserCall) (rest.Response, error) {
			id, err := c.PathID("member_id", "member.not_found")
			if err != nil {
				return rest.Response{}, err
			}
			m, err := d.svc.family.Get(c.Context(), c.User.ID, id)
			if err != nil {
				return rest.Response{}, rest.Visible(err, "member.not_found")
			}
			if !d.hasVoiceprint(c.Context(), c.Brand) {
				return rest.Response{}, iam.ErrFeatureDisabled
			}
			if err := d.IAM.Limit(c.Context(), "voiceprint-enrol", c.User.ID.String(), enrolmentsPerHour, time.Hour); err != nil {
				return rest.Response{}, err
			}
			files, values, err := c.Files("recordings", voiceprint.Recordings, maxRecording, "upload.too_large", "consent")
			if err != nil {
				return rest.Response{}, err
			}
			if values["consent"] != "true" {
				return rest.Response{}, rest.Field("consent", iam.NotAllowed)
			}
			if len(files) != voiceprint.Recordings {
				return rest.Response{}, rest.Field("recordings", iam.Required)
			}
			if d.svc.voiceprints == nil {
				return rest.Response{}, rest.E(http.StatusServiceUnavailable, "voiceprint.unavailable")
			}
			if err := d.svc.voiceprints.Enrol(c.Context(), c.User.ID, id, files, d.now()); err != nil {
				return rest.Response{}, voiceprintError(err)
			}
			return d.memberAnswer(c, http.StatusOK, m, nil)
		})

		rt.User(http.MethodDelete, "/members/{member_id}/voiceprint", func(c *UserCall) (rest.Response, error) {
			id, err := c.PathID("member_id", "member.not_found")
			if err != nil {
				return rest.Response{}, err
			}
			// Also with the feature off: what was stored can always be removed.
			if d.svc.voiceprints == nil {
				_, err := d.svc.family.Get(c.Context(), c.User.ID, id)
				if err != nil {
					return rest.Response{}, rest.Visible(err, "member.not_found")
				}
				return rest.NoContent()
			}
			if err := d.svc.voiceprints.Delete(c.Context(), c.User.ID, id); err != nil {
				return rest.Response{}, voiceprintError(err)
			}
			return rest.NoContent()
		})
	})
}

func (d *Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func voiceprintError(err error) error {
	for _, e := range []struct {
		is     error
		status int
		code   string
	}{
		{voiceprint.ErrNotFound, http.StatusNotFound, "member.not_found"},
		{voiceprint.ErrUnsupported, http.StatusUnsupportedMediaType, "upload.unsupported_type"},
		{voiceprint.ErrTooShort, http.StatusUnprocessableEntity, "audio.too_short"},
		{voiceprint.ErrTooLong, http.StatusUnprocessableEntity, "audio.too_long"},
		{voiceprint.ErrTooNoisy, http.StatusUnprocessableEntity, "audio.too_noisy"},
		{voiceprint.ErrMismatch, http.StatusUnprocessableEntity, "voiceprint.speaker_mismatch"},
		{voiceprint.ErrTooSimilar, http.StatusUnprocessableEntity, "voiceprint.too_similar"},
		{voiceprint.ErrUnavailable, http.StatusServiceUnavailable, "voiceprint.unavailable"},
	} {
		if errors.Is(err, e.is) {
			return rest.E(e.status, e.code)
		}
	}
	return err
}
