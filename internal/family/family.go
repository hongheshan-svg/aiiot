// Package family manages the family members of an app account: profiles that
// the toy knows by name, not accounts of their own. Voiceprints are not built
// yet.
//
// Every method needs a context bound to the tenant.
package family

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/familymember"
)

// MaxMembers is how many members an account may have.
const MaxMembers = 10

const maxName = 16

// Errors that callers may test with errors.Is.
var (
	ErrLimit   = errors.New("family: too many members")
	ErrContent = errors.New("family: moderation refused the name")
)

// Service is safe for concurrent use.
type Service struct {
	Store *store.Store
	// Moderate must be set: the toy says the name aloud.
	Moderate func(ctx context.Context, text, language string) (blocked bool, err error)
}

// Fields are the values of a member; nil leaves one as it is.
type Fields struct {
	Name, Role, AvatarURL *string
}

// Get returns a member of the user. ent's not-found error means that there is
// none.
func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (*ent.FamilyMember, error) {
	return s.Store.Client(ctx).FamilyMember.Query().
		Where(familymember.ID(id), familymember.OwnerUserID(userID)).Only(ctx)
}

// List returns the members of the user, oldest first, after the id after.
func (s *Service) List(ctx context.Context, userID, after uuid.UUID, limit int) ([]*ent.FamilyMember, error) {
	q := s.Store.Client(ctx).FamilyMember.Query().Where(familymember.OwnerUserID(userID))
	if after != uuid.Nil {
		q.Where(familymember.IDGT(after))
	}
	return q.Order(familymember.ByID()).Limit(limit).All(ctx)
}

// Create adds a member; Name and Role are required. language is that of the
// user, for moderation.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, language string, f Fields) (*ent.FamilyMember, error) {
	name, err := s.name(ctx, *f.Name, language)
	if err != nil {
		return nil, err
	}
	var out *ent.FamilyMember
	err = s.Store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		if err := iam.LockUser(ctx, c, userID); err != nil {
			return err
		}
		n, err := c.FamilyMember.Query().Where(familymember.OwnerUserID(userID)).Count(ctx)
		if err != nil {
			return err
		}
		if n >= MaxMembers {
			return ErrLimit
		}
		out, err = c.FamilyMember.Create().SetOwnerUserID(userID).SetName(name).
			SetRole(familymember.Role(*f.Role)).SetNillableAvatarURL(f.AvatarURL).Save(ctx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("family: create: %w", err)
	}
	return out, nil
}

// Update changes a member of the user.
func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, language string, f Fields) (*ent.FamilyMember, error) {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return nil, err
	}
	u := s.Store.Client(ctx).FamilyMember.UpdateOneID(id).Where(familymember.OwnerUserID(userID)).
		SetNillableAvatarURL(f.AvatarURL)
	if f.Name != nil {
		name, err := s.name(ctx, *f.Name, language)
		if err != nil {
			return nil, err
		}
		u.SetName(name)
	}
	// A voiceprint is consented to for a role: changing it will have to remove
	// the voiceprint, once there are any.
	if f.Role != nil {
		u.SetRole(familymember.Role(*f.Role))
	}
	out, err := u.Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("family: update: %w", err)
	}
	return out, nil
}

// Delete removes a member of the user.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return err
	}
	err := s.Store.Client(ctx).FamilyMember.DeleteOneID(id).Where(familymember.OwnerUserID(userID)).Exec(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return fmt.Errorf("family: delete: %w", err)
	}
	return nil
}

// DeleteAll removes every member of the user.
func (s *Service) DeleteAll(ctx context.Context, userID uuid.UUID) error {
	_, err := s.Store.Client(ctx).FamilyMember.Delete().Where(familymember.OwnerUserID(userID)).Exec(ctx)
	if err != nil {
		return fmt.Errorf("family: delete all: %w", err)
	}
	return nil
}

// name trims, checks and moderates a name.
func (s *Service) name(ctx context.Context, name, language string) (string, error) {
	name = strings.TrimSpace(name)
	switch n := len([]rune(name)); {
	case n == 0:
		return "", &iam.Invalid{Field: "name", Reason: iam.TooShort}
	case n > maxName:
		return "", &iam.Invalid{Field: "name", Reason: iam.TooLong}
	case strings.ContainsFunc(name, unicode.IsControl):
		return "", &iam.Invalid{Field: "name", Reason: iam.InvalidFormat}
	}
	if s.Moderate == nil {
		return "", errors.New("family: no content moderation is configured")
	}
	blocked, err := s.Moderate(ctx, name, language)
	if err != nil {
		return "", fmt.Errorf("family: moderate: %w", err)
	}
	if blocked {
		return "", ErrContent
	}
	return name, nil
}
