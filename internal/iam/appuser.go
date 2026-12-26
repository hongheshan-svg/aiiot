package iam

// What the console does with app users.

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushphone"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/refreshtoken"
)

// ErrUserNotFound: no app user that still exists.
var ErrUserNotFound = errors.New("iam: no such app user")

// existing is the app users of the tenant whose account has not been deleted.
func (s *Service) existing(ctx context.Context) *ent.EndUserQuery {
	return s.store.Client(ctx).EndUser.Query().Where(enduser.StatusNEQ(enduser.StatusDeleted))
}

// AppUserFilter narrows a list of app users; a zero field matches everyone.
// Phone and Email match whole values only, so that the list cannot be used to
// guess a contact.
type AppUserFilter struct {
	Status       string // "active" or "disabled"
	Phone, Email string
}

// AppUsers lists up to limit app users after the given one, oldest first.
func (s *Service) AppUsers(ctx context.Context, f AppUserFilter, after uuid.UUID, limit int) ([]*ent.EndUser, error) {
	q := s.existing(ctx).Order(enduser.ByID()).Limit(limit)
	if after != uuid.Nil {
		q.Where(enduser.IDGT(after))
	}
	if f.Status != "" {
		q.Where(enduser.StatusEQ(enduser.Status(f.Status)))
	}
	if f.Phone != "" {
		q.Where(enduser.Phone(f.Phone))
	}
	if f.Email != "" {
		q.Where(enduser.Email(f.Email))
	}
	out, err := q.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("iam: list app users: %w", err)
	}
	return out, nil
}

// AppUser returns one app user.
func (s *Service) AppUser(ctx context.Context, id uuid.UUID) (*ent.EndUser, error) {
	u, err := s.existing(ctx).Where(enduser.ID(id)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("iam: find the app user: %w", err)
	}
	return u, nil
}

// UserDisabled reports whether the account of an app user is disabled, which is
// one indexed read. c may be the client of a transaction. While it is, the
// devices of the user keep working, but nothing said to them may be stored.
func UserDisabled(ctx context.Context, c *ent.Client, id uuid.UUID) (bool, error) {
	ok, err := c.EndUser.Query().Where(enduser.ID(id), enduser.StatusEQ(enduser.StatusDisabled)).Exist(ctx)
	if err != nil {
		return false, fmt.Errorf("iam: find the app user: %w", err)
	}
	return ok, nil
}

// SetAppUserStatus disables or enables an app user. Disabling takes effect at
// their next request. Both revoke every refresh token, so that no sign-in that
// overlapped the disabling works once enabled. Their devices stay bound and
// keep working.
//
// onDisable runs in the transaction of a disabling, after the user's row has
// been written: what must not outlive it goes there.
func (s *Service) SetAppUserStatus(ctx context.Context, actor Actor, id uuid.UUID, active bool,
	onDisable func(context.Context) error) (*ent.EndUser, error) {
	status, action := enduser.StatusDisabled, "app_user.disable"
	if active {
		status, action = enduser.StatusActive, "app_user.enable"
	}
	var out *ent.EndUser
	err := s.tx(ctx, func(ctx context.Context) error {
		c := s.store.Client(ctx)
		// Conditional, so that a deleted account stays deleted.
		n, err := c.EndUser.Update().Where(enduser.ID(id), enduser.StatusNEQ(enduser.StatusDeleted)).SetStatus(status).Save(ctx)
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrUserNotFound
		}
		if active {
			err = c.EndUser.Update().Where(enduser.ID(id)).ClearDisabledAt().Exec(ctx)
		} else {
			// Disabling again keeps the time it began.
			err = c.EndUser.Update().Where(enduser.ID(id), enduser.DisabledAtIsNil()).SetDisabledAt(s.utc()).Exec(ctx)
		}
		if err != nil {
			return err
		}
		if err := c.RefreshToken.Update().Where(refreshtoken.UserID(id), refreshtoken.RevokedAtIsNil()).
			SetRevokedAt(s.utc()).Exec(ctx); err != nil {
			return err
		}
		if !active {
			if _, err := c.PushPhone.Delete().Where(pushphone.UserID(id)).Exec(ctx); err != nil {
				return err
			}
			if err := onDisable(ctx); err != nil {
				return err
			}
		}
		if out, err = c.EndUser.Query().Where(enduser.ID(id)).Only(ctx); err != nil {
			return err
		}
		return s.Audit(ctx, actor.event(action, "end_user", id, nil))
	})
	if err != nil {
		return nil, fmt.Errorf("iam: change the app user: %w", err)
	}
	return out, nil
}
