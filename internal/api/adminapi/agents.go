package adminapi

// The characters a tenant offers, and the preset voices they can speak with.
// Characters that app users own are not shown here.

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/character"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/voicelib"
)

const (
	templateNotFound = "agent.not_found"
	maxAvatarURL     = 2000
)

type templateBody struct {
	ID            uuid.UUID  `json:"id"`
	Name          string     `json:"name"`
	AvatarURL     string     `json:"avatar_url"`
	Description   string     `json:"description"`
	PersonaPrompt string     `json:"persona_prompt"`
	Greeting      string     `json:"greeting"`
	WakeReply     bool       `json:"wake_reply"`
	InstantReply  bool       `json:"instant_reply"`
	Language      string     `json:"language"`
	VoiceID       *uuid.UUID `json:"voice_id"`
	MemoryEnabled bool       `json:"memory_enabled"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func templateView(a *ent.Agent) templateBody {
	return templateBody{ID: a.ID, Name: a.Name, AvatarURL: a.AvatarURL, Description: a.Description,
		PersonaPrompt: a.PersonaPrompt, Greeting: a.Greeting, WakeReply: a.WakeReply, InstantReply: a.InstantReply, Language: a.Language, VoiceID: a.VoiceID,
		MemoryEnabled: a.MemoryEnabled, CreatedAt: a.CreatedAt.UTC(), UpdatedAt: a.UpdatedAt.UTC()}
}

type templateFields struct {
	Name          *string `json:"name"`
	AvatarURL     *string `json:"avatar_url"`
	Description   *string `json:"description"`
	PersonaPrompt *string `json:"persona_prompt"`
	Greeting      *string `json:"greeting"`
	WakeReply     *bool   `json:"wake_reply"`
	InstantReply  *bool   `json:"instant_reply"`
	Language      *string `json:"language"`
	VoiceID       *string `json:"voice_id"`
	MemoryEnabled *bool   `json:"memory_enabled"`

	voice *uuid.UUID
}

func (b *templateFields) check(f *rest.Fields) {
	length := func(name string, v *string, minimum, maximum int) {
		if v != nil {
			f.Length(name, *v, minimum, maximum)
		}
	}
	length("name", b.Name, 1, character.MaxName)
	length("description", b.Description, 0, character.MaxDescription)
	length("persona_prompt", b.PersonaPrompt, 1, character.MaxPersona)
	length("greeting", b.Greeting, 0, character.MaxGreeting)
	length("language", b.Language, 0, 64)
	// An address on the web only: anything else would be read as a reference
	// to a stored object.
	if v := value(b.AvatarURL); v != "" {
		u, err := url.Parse(v)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(v) > maxAvatarURL {
			f.Add("avatar_url", iam.InvalidFormat)
		}
	}
	// "" goes back to the default voice.
	if b.VoiceID != nil {
		id := uuid.Nil
		if *b.VoiceID != "" {
			var err error
			if id, err = uuid.Parse(*b.VoiceID); err != nil {
				f.Add("voice_id", iam.InvalidFormat)
			}
		}
		b.voice = &id
	}
}

func (b *templateFields) values() character.Fields {
	return character.Fields{Name: b.Name, AvatarURL: b.AvatarURL, Description: b.Description,
		PersonaPrompt: b.PersonaPrompt, Greeting: b.Greeting, WakeReply: b.WakeReply, InstantReply: b.InstantReply, Language: b.Language, Voice: b.voice,
		MemoryEnabled: b.MemoryEnabled}
}

type newTemplate struct{ templateFields }

func (b *newTemplate) Validate(f *rest.Fields) {
	f.Required("name", b.Name)
	f.Required("persona_prompt", b.PersonaPrompt)
	b.check(f)
}

type templateUpdate struct{ templateFields }

func (b *templateUpdate) Validate(f *rest.Fields) { b.check(f) }

func templateError(err error) error {
	switch {
	case errors.Is(err, character.ErrContent):
		return rest.E(http.StatusUnprocessableEntity, "agent.content_rejected")
	case errors.Is(err, character.ErrVoice):
		return rest.E(http.StatusUnprocessableEntity, "agent.voice_unavailable")
	}
	return rest.Visible(err, templateNotFound)
}

type presetBody struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Gender    string    `json:"gender"`
	Language  string    `json:"language"`
	SampleURL string    `json:"sample_url"`
	Tags      []string  `json:"tags"`
}

func presetView(v *ent.Voice) presetBody {
	return presetBody{ID: v.ID, Name: v.Name, Gender: string(v.Gender), Language: v.Language, SampleURL: v.SampleURL,
		Tags: append([]string{}, v.Tags...)}
}

func init() {
	register(func(rt *Routes, d *Deps) {
		voices := voicelib.Library{Store: d.Infra.Store}
		characters := &character.Service{Store: d.Infra.Store, Voices: voices, Moderate: d.Moderator}
		// The language of the tenant, for texts that name none.
		locale := func(c *Call) (string, error) {
			t, _, err := d.IAM.Tenant(c.Context(), c.Tenant)
			if err != nil {
				return "", err
			}
			return t.DefaultLocale, nil
		}

		rt.Tenant(http.MethodGet, "/agent-templates", iam.AgentRead, func(c *Call) (rest.Response, error) {
			page, err := c.Page("agent-templates")
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := characters.Templates(c.Context(), page.After, page.Fetch())
			if err != nil {
				return rest.Response{}, err
			}
			list, err := rest.Paginate(page, rows, func(a *ent.Agent) uuid.UUID { return a.ID }, templateView)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})

		rt.Tenant(http.MethodPost, "/agent-templates", iam.AgentManage, func(c *Call) (rest.Response, error) {
			var in newTemplate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.Account.ID.String(), func() (rest.Response, error) {
				language, err := locale(c)
				if err != nil {
					return rest.Response{}, err
				}
				var a *ent.Agent
				err = change(c, d, "agent.create", "agent", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
					if a, err = characters.CreateTemplate(ctx, language, in.values()); err != nil {
						return uuid.Nil, nil, templateError(err)
					}
					return a.ID, map[string]any{"name": a.Name}, nil
				})
				if err != nil {
					return rest.Response{}, err
				}
				return rest.Created(templateView(a))
			})
		})

		rt.Tenant(http.MethodGet, "/agent-templates/{agent_id}", iam.AgentRead, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("agent_id", templateNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			a, err := characters.Template(c.Context(), id)
			if err != nil {
				return rest.Response{}, templateError(err)
			}
			return rest.OK(templateView(a))
		})

		rt.Tenant(http.MethodPatch, "/agent-templates/{agent_id}", iam.AgentManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("agent_id", templateNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in templateUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.EmptyObject() {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			language, err := locale(c)
			if err != nil {
				return rest.Response{}, err
			}
			var a *ent.Agent
			err = change(c, d, "agent.update", "agent", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
				if a, err = characters.UpdateTemplate(ctx, id, language, in.values()); err != nil {
					return uuid.Nil, nil, templateError(err)
				}
				return id, changedMembers(c), nil
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(templateView(a))
		})

		rt.Tenant(http.MethodDelete, "/agent-templates/{agent_id}", iam.AgentManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("agent_id", templateNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			err = change(c, d, "agent.delete", "agent", func(ctx context.Context) (uuid.UUID, map[string]any, error) {
				return id, nil, templateError(characters.DeleteTemplate(ctx, id))
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.NoContent()
		})

		rt.Tenant(http.MethodGet, "/voices", iam.AgentRead, func(c *Call) (rest.Response, error) {
			language := c.Query("language")
			if language != "" {
				if language = core.ParseLanguage(language); language == "" {
					return rest.Response{}, rest.Field("language", iam.InvalidFormat)
				}
			}
			page, err := c.Page("voices", language)
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := voices.Presets(c.Context(), page.After, page.Fetch(), voicelib.Filter{Language: language})
			if err != nil {
				return rest.Response{}, err
			}
			list, err := rest.Paginate(page, rows, func(v *ent.Voice) uuid.UUID { return v.ID }, presetView)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})
	})
}
