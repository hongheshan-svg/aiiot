package appapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voice"
	"github.com/hongheshan-svg/aiiot/internal/voicelib"
)

type voiceBody struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Gender      string     `json:"gender"`
	Language    string     `json:"language"`
	SampleURL   *string    `json:"sample_url"`
	Tags        []string   `json:"tags"`
	Kind        string     `json:"kind"`
	Status      string     `json:"status"`
	FailureCode *string    `json:"failure_code"`
	ConsentedAt *time.Time `json:"consented_at"`
}

func (d *Deps) voiceView(ctx context.Context, v *ent.Voice) (voiceBody, error) {
	out := voiceBody{ID: v.ID, Name: v.Name, Gender: string(v.Gender), Language: v.Language, Tags: v.Tags,
		Kind: string(v.Kind), Status: string(v.Status)}
	if out.Tags == nil {
		out.Tags = []string{}
	}
	if v.Kind == voice.KindPreset {
		out.SampleURL = nullable(v.SampleURL)
		return out, nil
	}
	out.Gender = string(voice.GenderNeutral)
	out.ConsentedAt = utc(v.ConsentedAt)
	if v.Status == voice.StatusFailed {
		out.FailureCode = nullable(v.FailureCode)
	}
	if v.Status == voice.StatusReady && v.SampleKey != "" {
		u, err := d.Infra.Blob.SignedURL(ctx, v.SampleKey, signedFor)
		if err != nil {
			return out, err
		}
		out.SampleURL = &u
	}
	return out, nil
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.User(http.MethodGet, "/voices", func(c *UserCall) (rest.Response, error) {
			kind, language := c.Query("kind"), c.Query("language")
			if kind != "" && kind != string(voice.KindPreset) && kind != string(voice.KindCloned) {
				return rest.Response{}, rest.Field("kind", iam.NotAllowed)
			}
			if language != "" {
				if language = core.ParseLanguage(language); language == "" {
					return rest.Response{}, rest.Field("language", iam.InvalidFormat)
				}
			}
			f := voicelib.Filter{Language: language}
			cloned := func(after uuid.UUID, limit int) ([]*ent.Voice, error) {
				return d.svc.voices.Cloned(c.Context(), c.User.ID, after, limit, f)
			}
			presets := func(after uuid.UUID, limit int) ([]*ent.Voice, error) {
				return d.svc.voices.Presets(c.Context(), after, limit, f)
			}
			var p rest.Page
			var rows []*ent.Voice
			var err error
			if kind == "" {
				p, rows, err = twoParts(c, "voices", cloned, presets, kind, language)
			} else if p, err = c.Page("voices", c.User.ID.String(), kind, language); err == nil {
				list := cloned
				if kind == string(voice.KindPreset) {
					list = presets
				}
				rows, err = list(p.After, p.Fetch())
			}
			if err != nil {
				return rest.Response{}, err
			}
			out, err := pageEach(p, rows, func(v *ent.Voice) uuid.UUID { return v.ID },
				func(v *ent.Voice) (voiceBody, error) { return d.voiceView(c.Context(), v) })
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.User(http.MethodGet, "/voices/{voice_id}", func(c *UserCall) (rest.Response, error) {
			id, err := c.PathID("voice_id", "voice.not_found")
			if err != nil {
				return rest.Response{}, err
			}
			v, err := d.svc.voices.Get(c.Context(), c.User.ID, id)
			if err != nil {
				return rest.Response{}, rest.Visible(err, "voice.not_found")
			}
			out, err := d.voiceView(c.Context(), v)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.User(http.MethodDelete, "/voices/{voice_id}", func(c *UserCall) (rest.Response, error) {
			id, err := c.PathID("voice_id", "voice.not_found")
			if err != nil {
				return rest.Response{}, err
			}
			lib, ip := d.svc.voices, c.Client().IP()
			lib.Audit = func(ctx context.Context, userID, voiceID uuid.UUID) error {
				return d.IAM.Audit(ctx, iam.Event{ActorType: iam.ActorUser, ActorID: userID,
					Action: "voice.delete", TargetType: "voice", TargetID: voiceID, IP: ip})
			}
			err = lib.Delete(c.Context(), c.User.ID, id)
			if errors.Is(err, voicelib.ErrPreset) {
				return rest.Response{}, rest.E(http.StatusForbidden, "voice.preset_read_only")
			}
			if err != nil {
				return rest.Response{}, rest.Visible(err, "voice.not_found")
			}
			if d.svc.clones != nil {
				d.svc.clones.Release(c.Context(), id)
			}
			return rest.NoContent()
		})
	})
}
