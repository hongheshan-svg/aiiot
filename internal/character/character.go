// Package character manages the characters (agents) that app users choose and
// make for their devices: the read-only templates of the tenant and the ones a
// user owns.
//
// Every method needs a context bound to the tenant.
package character

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/agent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatsession"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voicedevicesetting"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voiceproductsetting"
	"github.com/hongheshan-svg/aiiot/internal/voicelib"
)

// MaxOwn is how many characters of their own a user may have.
const MaxOwn = 20

// Errors that callers may test with errors.Is.
var (
	ErrTemplateReadOnly = errors.New("character: templates cannot be changed")
	ErrDisabled         = errors.New("character: the brand does not let users make characters")
	ErrLimit            = errors.New("character: too many characters")
	ErrContent          = errors.New("character: moderation refused a text")
	ErrVoice            = errors.New("character: the voice cannot be used")
)

// Moderator reports whether a text that a child will meet must be refused.
type Moderator func(ctx context.Context, text, language string) (blocked bool, err error)

// Service is safe for concurrent use.
type Service struct {
	Store  *store.Store
	Voices voicelib.Library
	// Moderate must be set: without it texts are refused with an error.
	Moderate Moderator
}

// Policy is what the brand and the server allow the caller.
type Policy struct {
	// Custom permits creating and changing own characters.
	Custom bool
	// Cloning permits choosing a cloned voice.
	Cloning bool
	// Locale is the language in which texts of a character without one of its
	// own are moderated.
	Locale string
}

// Fields are the values of a character that its owner sets. A nil field is
// left as it is, or takes its default at creation. Lengths are for the caller
// to check.
type Fields struct {
	Name, AvatarURL, Description, PersonaPrompt, Greeting, Language *string
	// Voice is the voice id, uuid.Nil for the tenant's default voice.
	Voice         *uuid.UUID
	MemoryEnabled *bool
	// WakeReply: whether a wake word is answered. Only templates take it; a new
	// character answers.
	WakeReply *bool
	// InstantReply: whether answers are started before the end of speech is
	// certain. Only templates take it; a new character does.
	InstantReply *bool
}

// Get returns a character that the user may see: a template or their own.
// ent's not-found error means that there is none.
func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (*ent.Agent, error) {
	return s.Store.Client(ctx).Agent.Query().
		Where(agent.ID(id), agent.Or(agent.IsTemplate(true), agent.OwnerUserID(userID))).Only(ctx)
}

// Own lists the user's characters, newest first, after the id after.
func (s *Service) Own(ctx context.Context, userID, after uuid.UUID, limit int) ([]*ent.Agent, error) {
	q := s.Store.Client(ctx).Agent.Query().Where(agent.OwnerUserID(userID))
	if after != uuid.Nil {
		q.Where(agent.IDLT(after))
	}
	return q.Order(agent.ByID(sql.OrderDesc())).Limit(limit).All(ctx)
}

// Templates lists the tenant's templates, oldest first, after the id after.
func (s *Service) Templates(ctx context.Context, after uuid.UUID, limit int) ([]*ent.Agent, error) {
	q := s.Store.Client(ctx).Agent.Query().Where(agent.IsTemplate(true))
	if after != uuid.Nil {
		q.Where(agent.IDGT(after))
	}
	return q.Order(agent.ByID()).Limit(limit).All(ctx)
}

// Create makes a character of the user's own. f.Name and f.PersonaPrompt are
// required.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, p Policy, f Fields) (*ent.Agent, error) {
	if !p.Custom {
		return nil, ErrDisabled
	}
	// Without a language a character follows the one the device reports.
	var language string
	if f.Language != nil {
		language = *f.Language
	}
	if language != "" {
		if err := checkLanguage(language); err != nil {
			return nil, err
		}
	}
	if err := s.moderate(ctx, f, cmp.Or(language, p.Locale)); err != nil {
		return nil, err
	}
	if err := s.checkVoice(ctx, userID, p, f.Voice); err != nil {
		return nil, err
	}
	var out *ent.Agent
	err := s.Store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		// The write makes concurrent creations of one user take turns, so
		// that they cannot pass the limit together.
		if err := iam.LockUser(ctx, c, userID); err != nil {
			return err
		}
		n, err := c.Agent.Query().Where(agent.OwnerUserID(userID)).Count(ctx)
		if err != nil {
			return err
		}
		if n >= MaxOwn {
			return ErrLimit
		}
		create := c.Agent.Create().SetOwnerUserID(userID).SetName(*f.Name).SetPersonaPrompt(*f.PersonaPrompt).
			SetLanguage(language).SetNillableDescription(f.Description).SetNillableGreeting(f.Greeting).
			SetNillableAvatarURL(f.AvatarURL).SetNillableMemoryEnabled(f.MemoryEnabled)
		if f.Voice != nil && *f.Voice != uuid.Nil {
			create.SetVoiceID(*f.Voice)
		}
		out, err = create.Save(ctx)
		return err
	})
	if store.IsBadReference(err) {
		return nil, ErrVoice // deleted meanwhile
	}
	if err != nil {
		return nil, fmt.Errorf("character: create: %w", err)
	}
	return out, nil
}

// Update changes one of the user's characters. A template is
// ErrTemplateReadOnly; anybody else's is not found.
func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, p Policy, f Fields) (*ent.Agent, error) {
	a, err := s.own(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if !p.Custom {
		return nil, ErrDisabled
	}
	language := a.Language
	if f.Language != nil {
		language = *f.Language
		if language != "" {
			if err := checkLanguage(language); err != nil {
				return nil, err
			}
		}
	}
	if err := s.moderate(ctx, f, cmp.Or(language, p.Locale)); err != nil {
		return nil, err
	}
	if err := s.checkVoice(ctx, userID, p, f.Voice); err != nil {
		return nil, err
	}
	u := s.Store.Client(ctx).Agent.UpdateOneID(id).Where(agent.OwnerUserID(userID)).
		SetNillableName(f.Name).SetNillableAvatarURL(f.AvatarURL).SetNillableDescription(f.Description).
		SetNillablePersonaPrompt(f.PersonaPrompt).SetNillableGreeting(f.Greeting).SetNillableLanguage(f.Language).
		SetNillableMemoryEnabled(f.MemoryEnabled)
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
		return nil, fmt.Errorf("character: update: %w", err)
	}
	return out, nil
}

// Delete removes one of the user's characters. Devices that used it fall back
// to their product's default.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	if _, err := s.own(ctx, userID, id); err != nil {
		return err
	}
	return s.remove(ctx, []uuid.UUID{id})
}

// DeleteAll removes every character of the user.
func (s *Service) DeleteAll(ctx context.Context, userID uuid.UUID) error {
	ids, err := s.Store.Client(ctx).Agent.Query().Where(agent.OwnerUserID(userID)).IDs(ctx)
	if err != nil {
		return fmt.Errorf("character: list: %w", err)
	}
	return s.remove(ctx, ids)
}

// remove clears every reference and deletes, in one transaction.
func (s *Service) remove(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	err := s.Store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		if err := c.VoiceDeviceSetting.Update().Where(voicedevicesetting.AgentIDIn(ids...)).ClearAgentID().Exec(ctx); err != nil {
			return err
		}
		if err := c.VoiceProductSetting.Update().Where(voiceproductsetting.DefaultAgentIDIn(ids...)).ClearDefaultAgentID().Exec(ctx); err != nil {
			return err
		}
		if err := c.ChatSession.Update().Where(chatsession.AgentIDIn(ids...)).ClearAgentID().Exec(ctx); err != nil {
			return err
		}
		_, err := c.Agent.Delete().Where(agent.IDIn(ids...)).Exec(ctx)
		return err
	})
	if err != nil {
		return fmt.Errorf("character: delete: %w", err)
	}
	return nil
}

// own is a character the user may change.
func (s *Service) own(ctx context.Context, userID, id uuid.UUID) (*ent.Agent, error) {
	a, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if a.IsTemplate {
		return nil, ErrTemplateReadOnly
	}
	return a, nil
}

func checkLanguage(tag string) error {
	if core.ParseLanguage(tag) != tag {
		return &iam.Invalid{Field: "language", Reason: iam.InvalidFormat}
	}
	return nil
}

func (s *Service) checkVoice(ctx context.Context, userID uuid.UUID, p Policy, voice *uuid.UUID) error {
	if voice == nil || *voice == uuid.Nil {
		return nil
	}
	ok, err := s.Voices.Choosable(ctx, userID, *voice, p.Cloning)
	if err != nil {
		return err
	}
	if !ok {
		return ErrVoice
	}
	return nil
}

func (s *Service) moderate(ctx context.Context, f Fields, language string) error {
	var texts []string
	for _, t := range []*string{f.Name, f.Description, f.PersonaPrompt, f.Greeting} {
		if t != nil && *t != "" {
			texts = append(texts, *t)
		}
	}
	if len(texts) == 0 {
		return nil
	}
	if s.Moderate == nil {
		return errors.New("character: no content moderation is configured")
	}
	blocked, err := s.Moderate(ctx, strings.Join(texts, "\n"), language)
	if err != nil {
		return fmt.Errorf("character: moderate: %w", err)
	}
	if blocked {
		return ErrContent
	}
	return nil
}

// OfDevices returns, by device id, the character each device talks as: its own,
// else the default of its product. Devices with neither are absent.
func (s *Service) OfDevices(ctx context.Context, devices []*ent.Device) (map[uuid.UUID]*ent.Agent, error) {
	out := map[uuid.UUID]*ent.Agent{}
	if len(devices) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(devices))
	products := make([]uuid.UUID, len(devices))
	for i, d := range devices {
		ids[i], products[i] = d.ID, d.ProductID
	}
	c := s.Store.Client(ctx)
	own, err := c.VoiceDeviceSetting.Query().Where(voicedevicesetting.DeviceIDIn(ids...), voicedevicesetting.AgentIDNotNil()).
		WithAgent().All(ctx)
	if err != nil {
		return nil, fmt.Errorf("character: of devices: %w", err)
	}
	defaults, err := c.VoiceProductSetting.Query().
		Where(voiceproductsetting.ProductIDIn(products...), voiceproductsetting.DefaultAgentIDNotNil()).
		WithDefaultAgent().All(ctx)
	if err != nil {
		return nil, fmt.Errorf("character: of devices: %w", err)
	}
	byProduct := map[uuid.UUID]*ent.Agent{}
	for _, p := range defaults {
		byProduct[p.ProductID] = p.Edges.DefaultAgent
	}
	for _, d := range devices {
		if a := byProduct[d.ProductID]; a != nil {
			out[d.ID] = a
		}
	}
	for _, v := range own {
		out[v.DeviceID] = v.Edges.Agent
	}
	return out, nil
}

// Assign makes a device talk as a character that the user may see; one they may
// not is ent's not-found error.
func (s *Service) Assign(ctx context.Context, userID, deviceID, agentID uuid.UUID) error {
	if _, err := s.Get(ctx, userID, agentID); err != nil {
		return err
	}
	c := s.Store.Client(ctx)
	var err error
	// Update first, create if there is nothing yet, and if somebody else was
	// faster update after all.
	for range 2 {
		var n int
		n, err = c.VoiceDeviceSetting.Update().Where(voicedevicesetting.DeviceID(deviceID)).SetAgentID(agentID).Save(ctx)
		if err != nil || n > 0 {
			break
		}
		err = c.VoiceDeviceSetting.Create().SetDeviceID(deviceID).SetAgentID(agentID).Exec(ctx)
		if !store.IsDuplicate(err) {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("character: assign: %w", err)
	}
	return nil
}
