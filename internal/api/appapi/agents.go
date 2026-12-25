package appapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/character"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
)

const (
	maxAgentName   = 24
	maxDescription = 100
	maxPersona     = 2000
	maxGreeting    = 200
	maxLanguageTag = 64
)

type agentBody struct {
	ID            uuid.UUID  `json:"id"`
	Name          string     `json:"name"`
	AvatarURL     *string    `json:"avatar_url"`
	Description   string     `json:"description"`
	PersonaPrompt *string    `json:"persona_prompt"`
	Greeting      string     `json:"greeting"`
	Language      string     `json:"language"`
	VoiceID       *uuid.UUID `json:"voice_id"`
	MemoryEnabled bool       `json:"memory_enabled"`
	IsTemplate    bool       `json:"is_template"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type agentFields struct {
	Name          *string `json:"name"`
	AvatarURL     *string `json:"avatar_url"`
	Description   *string `json:"description"`
	PersonaPrompt *string `json:"persona_prompt"`
	Greeting      *string `json:"greeting"`
	Language      *string `json:"language"`
	VoiceID       *string `json:"voice_id"`
	MemoryEnabled *bool   `json:"memory_enabled"`
}

func (in *agentFields) check(f *rest.Fields) {
	length := func(name string, v *string, minimum, maximum int) {
		if v != nil {
			f.Length(name, *v, minimum, maximum)
		}
	}
	length("name", in.Name, 1, maxAgentName)
	length("description", in.Description, 0, maxDescription)
	length("persona_prompt", in.PersonaPrompt, 1, maxPersona)
	length("greeting", in.Greeting, 0, maxGreeting)
	length("language", in.Language, 0, maxLanguageTag)
}

type agentCreate struct{ agentFields }

func (in *agentCreate) Validate(f *rest.Fields) {
	f.Required("name", in.Name)
	f.Required("persona_prompt", in.PersonaPrompt)
	in.check(f)
	if in.VoiceID != nil {
		if _, err := uuid.Parse(*in.VoiceID); err != nil {
			f.Add("voice_id", iam.InvalidFormat)
		}
	}
}

type agentUpdate struct{ agentFields }

func (in *agentUpdate) Validate(f *rest.Fields) {
	in.check(f)
	if in.VoiceID != nil && *in.VoiceID != "" {
		if _, err := uuid.Parse(*in.VoiceID); err != nil {
			f.Add("voice_id", iam.InvalidFormat)
		}
	}
}

// values turns a checked body into what the domain takes.
func (d *Deps) agentValues(ctx context.Context, userID uuid.UUID, in agentFields) (character.Fields, error) {
	out := character.Fields{Name: in.Name, Description: in.Description, PersonaPrompt: in.PersonaPrompt,
		Greeting: in.Greeting, Language: in.Language, MemoryEnabled: in.MemoryEnabled}
	if in.VoiceID != nil {
		id := uuid.Nil
		if *in.VoiceID != "" {
			id = uuid.MustParse(*in.VoiceID) // checked by Validate
		}
		out.Voice = &id
	}
	var err error
	out.AvatarURL, err = d.avatar(ctx, userID, in.AvatarURL)
	return out, err
}

func (d *Deps) agentView(ctx context.Context, a *ent.Agent) (agentBody, error) {
	avatar, err := d.address(ctx, a.AvatarURL)
	if err != nil {
		return agentBody{}, err
	}
	out := agentBody{
		ID: a.ID, Name: a.Name, AvatarURL: avatar, Description: a.Description, Greeting: a.Greeting,
		Language: a.Language, VoiceID: a.VoiceID, MemoryEnabled: a.MemoryEnabled, IsTemplate: a.IsTemplate,
		CreatedAt: a.CreatedAt.UTC(), UpdatedAt: a.UpdatedAt.UTC(),
	}
	// The instructions of a template are the tenant's.
	if !a.IsTemplate {
		out.PersonaPrompt = &a.PersonaPrompt
	}
	return out, nil
}

func (d *Deps) policy(c *UserCall) character.Policy {
	return character.Policy{Custom: d.enabled(c.Brand, featureCustom), Cloning: d.enabled(c.Brand, featureVoiceClone),
		Locale: c.language()}
}

func agentError(err error) error {
	switch {
	case errors.Is(err, character.ErrTemplateReadOnly):
		return rest.E(http.StatusForbidden, "agent.template_read_only")
	case errors.Is(err, character.ErrDisabled):
		return rest.E(http.StatusForbidden, "agent.customization_disabled")
	case errors.Is(err, character.ErrLimit):
		return rest.E(http.StatusConflict, "agent.limit_reached")
	case errors.Is(err, character.ErrContent):
		return rest.E(http.StatusUnprocessableEntity, "agent.content_rejected")
	case errors.Is(err, character.ErrVoice):
		return rest.E(http.StatusUnprocessableEntity, "agent.voice_unavailable")
	}
	return rest.Visible(err, "agent.not_found")
}

func (d *Deps) agentAnswer(ctx context.Context, status int, a *ent.Agent, err error) (rest.Response, error) {
	if err != nil {
		return rest.Response{}, agentError(err)
	}
	out, err := d.agentView(ctx, a)
	if err != nil {
		return rest.Response{}, err
	}
	return rest.Response{Status: status, Body: out}, nil
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.User(http.MethodGet, "/agents", func(c *UserCall) (rest.Response, error) {
			scope := c.Query("scope")
			if scope == "" {
				scope = "all"
			}
			own := func(after uuid.UUID, limit int) ([]*ent.Agent, error) {
				return d.svc.characters.Own(c.Context(), c.User.ID, after, limit)
			}
			templates := func(after uuid.UUID, limit int) ([]*ent.Agent, error) {
				return d.svc.characters.Templates(c.Context(), after, limit)
			}
			var p rest.Page
			var rows []*ent.Agent
			var err error
			switch scope {
			case "all":
				p, rows, err = twoParts(c, "agents", own, templates, scope)
			case "mine", "template":
				if p, err = c.Page("agents", c.User.ID.String(), scope); err == nil {
					list := own
					if scope == "template" {
						list = templates
					}
					rows, err = list(p.After, p.Fetch())
				}
			default:
				err = rest.Field("scope", iam.NotAllowed)
			}
			if err != nil {
				return rest.Response{}, err
			}
			out, err := pageEach(p, rows, func(a *ent.Agent) uuid.UUID { return a.ID },
				func(a *ent.Agent) (agentBody, error) { return d.agentView(c.Context(), a) })
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.User(http.MethodPost, "/agents", func(c *UserCall) (rest.Response, error) {
			var in agentCreate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.User.ID.String(), func() (rest.Response, error) {
				policy := d.policy(c)
				if !policy.Custom {
					return rest.Response{}, agentError(character.ErrDisabled)
				}
				values, err := d.agentValues(c.Context(), c.User.ID, in.agentFields)
				if err != nil {
					return rest.Response{}, err
				}
				a, err := d.svc.characters.Create(c.Context(), c.User.ID, policy, values)
				return d.agentAnswer(c.Context(), http.StatusCreated, a, err)
			})
		})

		rt.User(http.MethodGet, "/agents/{agent_id}", func(c *UserCall) (rest.Response, error) {
			id, err := c.PathID("agent_id", "agent.not_found")
			if err != nil {
				return rest.Response{}, err
			}
			a, err := d.svc.characters.Get(c.Context(), c.User.ID, id)
			return d.agentAnswer(c.Context(), http.StatusOK, a, err)
		})

		rt.User(http.MethodPatch, "/agents/{agent_id}", func(c *UserCall) (rest.Response, error) {
			id, err := c.PathID("agent_id", "agent.not_found")
			if err != nil {
				return rest.Response{}, err
			}
			if _, err := d.svc.characters.Get(c.Context(), c.User.ID, id); err != nil {
				return rest.Response{}, agentError(err)
			}
			var in agentUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.EmptyObject() {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			values, err := d.agentValues(c.Context(), c.User.ID, in.agentFields)
			if err != nil {
				return rest.Response{}, err
			}
			a, err := d.svc.characters.Update(c.Context(), c.User.ID, id, d.policy(c), values)
			return d.agentAnswer(c.Context(), http.StatusOK, a, err)
		})

		rt.User(http.MethodDelete, "/agents/{agent_id}", func(c *UserCall) (rest.Response, error) {
			id, err := c.PathID("agent_id", "agent.not_found")
			if err != nil {
				return rest.Response{}, err
			}
			if err := d.svc.characters.Delete(c.Context(), c.User.ID, id); err != nil {
				return rest.Response{}, agentError(err)
			}
			return rest.NoContent()
		})
	})
}
