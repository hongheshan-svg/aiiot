package appapi

import (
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

func (d *Deps) memberView(ctx context.Context, m *ent.FamilyMember) (memberBody, error) {
	avatar, err := d.address(ctx, m.AvatarURL)
	if err != nil {
		return memberBody{}, err
	}
	return memberBody{ID: m.ID, Name: m.Name, Role: string(m.Role), AvatarURL: avatar,
		Voiceprint: voiceprintBody{State: "none"}, CreatedAt: m.CreatedAt.UTC(), UpdatedAt: m.UpdatedAt.UTC()}, nil
}

func (d *Deps) memberAnswer(ctx context.Context, status int, m *ent.FamilyMember, err error) (rest.Response, error) {
	switch {
	case errors.Is(err, family.ErrLimit):
		return rest.Response{}, rest.E(http.StatusConflict, "member.limit_reached")
	case errors.Is(err, family.ErrContent):
		return rest.Response{}, rest.E(http.StatusUnprocessableEntity, "member.content_rejected")
	case err != nil:
		return rest.Response{}, rest.Visible(err, "member.not_found")
	}
	out, err := d.memberView(ctx, m)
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
			out, err := pageEach(p, rows, func(m *ent.FamilyMember) uuid.UUID { return m.ID },
				func(m *ent.FamilyMember) (memberBody, error) { return d.memberView(c.Context(), m) })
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
				if !d.enabled(c.Brand, featureVoiceprint) {
					return rest.Response{}, iam.ErrFeatureDisabled
				}
				avatar, err := d.avatar(c.Context(), c.User.ID, in.AvatarURL)
				if err != nil {
					return rest.Response{}, err
				}
				m, err := d.svc.family.Create(c.Context(), c.User.ID, c.language(),
					family.Fields{Name: in.Name, Role: in.Role, AvatarURL: avatar})
				return d.memberAnswer(c.Context(), http.StatusCreated, m, err)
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
			if !d.enabled(c.Brand, featureVoiceprint) {
				return rest.Response{}, iam.ErrFeatureDisabled
			}
			avatar, err := d.avatar(c.Context(), c.User.ID, in.AvatarURL)
			if err != nil {
				return rest.Response{}, err
			}
			m, err := d.svc.family.Update(c.Context(), c.User.ID, id, c.language(),
				family.Fields{Name: in.Name, Role: in.Role, AvatarURL: avatar})
			return d.memberAnswer(c.Context(), http.StatusOK, m, err)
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
	})
}
