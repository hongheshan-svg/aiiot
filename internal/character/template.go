package character

// The templates of a tenant, which its console manages.

import (
	"cmp"
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/agent"
)

// The longest texts of a character, as the contracts state them.
const (
	MaxName        = 24
	MaxDescription = 100
	MaxPersona     = 2000
	MaxGreeting    = 200
)

// Template returns a template; ent's not-found error means that there is none.
// A character that a user owns is not one.
func (s *Service) Template(ctx context.Context, id uuid.UUID) (*ent.Agent, error) {
	return s.Store.Client(ctx).Agent.Query().Where(agent.ID(id), agent.IsTemplate(true)).Only(ctx)
}

// CreateTemplate makes a template. f.Name and f.PersonaPrompt are required;
// locale is the language to moderate a template without one of its own in.
func (s *Service) CreateTemplate(ctx context.Context, locale string, f Fields) (*ent.Agent, error) {
	var language string
	if f.Language != nil {
		language = *f.Language
	}
	if err := s.checkTemplate(ctx, f, language, locale); err != nil {
		return nil, err
	}
	create := s.Store.Client(ctx).Agent.Create().SetIsTemplate(true).SetName(*f.Name).SetPersonaPrompt(*f.PersonaPrompt).
		SetLanguage(language).SetNillableDescription(f.Description).SetNillableGreeting(f.Greeting).
		SetNillableAvatarURL(f.AvatarURL).SetNillableMemoryEnabled(f.MemoryEnabled).SetNillableWakeReply(f.WakeReply).
		SetNillableInstantReply(f.InstantReply)
	if f.Voice != nil && *f.Voice != uuid.Nil {
		create.SetVoiceID(*f.Voice)
	}
	out, err := create.Save(ctx)
	if store.IsBadReference(err) {
		return nil, ErrVoice
	}
	if err != nil {
		return nil, fmt.Errorf("character: create a template: %w", err)
	}
	return out, nil
}

// UpdateTemplate changes a template.
func (s *Service) UpdateTemplate(ctx context.Context, id uuid.UUID, locale string, f Fields) (*ent.Agent, error) {
	a, err := s.Template(ctx, id)
	if err != nil {
		return nil, err
	}
	language := a.Language
	if f.Language != nil {
		language = *f.Language
	}
	if err := s.checkTemplate(ctx, f, language, locale); err != nil {
		return nil, err
	}
	u := s.Store.Client(ctx).Agent.UpdateOneID(id).Where(agent.IsTemplate(true)).
		SetNillableName(f.Name).SetNillableAvatarURL(f.AvatarURL).SetNillableDescription(f.Description).
		SetNillablePersonaPrompt(f.PersonaPrompt).SetNillableGreeting(f.Greeting).SetNillableLanguage(f.Language).
		SetNillableMemoryEnabled(f.MemoryEnabled).SetNillableWakeReply(f.WakeReply).SetNillableInstantReply(f.InstantReply)
	if f.Voice != nil {
		if *f.Voice == uuid.Nil {
			u.ClearVoiceID()
		} else {
			u.SetVoiceID(*f.Voice)
		}
	}
	out, err := u.Save(ctx)
	if store.IsBadReference(err) {
		return nil, ErrVoice
	}
	if err != nil {
		return nil, fmt.Errorf("character: update a template: %w", err)
	}
	return out, nil
}

// DeleteTemplate removes a template. Devices and products that used it have no
// character of theirs any more.
func (s *Service) DeleteTemplate(ctx context.Context, id uuid.UUID) error {
	if _, err := s.Template(ctx, id); err != nil {
		return err
	}
	return s.remove(ctx, []uuid.UUID{id})
}

// checkTemplate applies to a template the checks of a user's character. Only a
// preset voice can be chosen: nobody else has it.
func (s *Service) checkTemplate(ctx context.Context, f Fields, language, locale string) error {
	if f.Language != nil && *f.Language != "" {
		if err := checkLanguage(*f.Language); err != nil {
			return err
		}
	}
	if err := s.moderate(ctx, f, cmp.Or(language, locale)); err != nil {
		return err
	}
	return s.checkVoice(ctx, uuid.Nil, Policy{}, f.Voice)
}
