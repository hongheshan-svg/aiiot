package iam

// Managing console accounts. The context decides which accounts are in reach:
// bound to a tenant, those of the tenant; under the platform-admin bypass, the
// platform administrators, who have none.

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/adminuser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

var usernameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._@-]{2,63}$`)

// NewAccount describes a console account to create. Its tenant is that of the
// context.
type NewAccount struct {
	Username, Email, Password string
	Role                      Role
}

// inReach narrows a query to the accounts of the context.
func inReach(ctx context.Context, q *ent.AdminUserQuery) *ent.AdminUserQuery {
	if _, bound := tenancy.Tenant(ctx); !bound {
		q.Where(adminuser.TenantIDIsNil())
	}
	return q
}

// fits reports whether accounts of the role live in the reach of ctx: platform
// administrators have no tenant, all others have one.
func fits(ctx context.Context, r Role) bool {
	_, bound := tenancy.Tenant(ctx)
	return bound != (r == PlatformAdmin)
}

// Accounts lists up to limit accounts after the given one, oldest first.
func (s *Service) Accounts(ctx context.Context, after uuid.UUID, limit int) ([]*ent.AdminUser, error) {
	q := inReach(ctx, s.store.Client(ctx).AdminUser.Query()).Order(ent.Asc(adminuser.FieldID)).Limit(limit)
	if after != uuid.Nil {
		q.Where(adminuser.IDGT(after))
	}
	out, err := q.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("iam: list accounts: %w", err)
	}
	return out, nil
}

// CreateAccount adds a console account to the reach of ctx.
func (s *Service) CreateAccount(ctx context.Context, actor Actor, in NewAccount) (*ent.AdminUser, error) {
	if !manageable(actor.Role, in.Role) || !fits(ctx, in.Role) {
		return nil, ErrRoleNotAllowed
	}
	if !usernameRE.MatchString(in.Username) {
		return nil, &Invalid{"username", InvalidFormat}
	}
	if err := CheckPassword("password", in.Password, MinConsolePassword, MaxConsolePassword); err != nil {
		return nil, err
	}
	var email *string
	if in.Email != "" {
		e, err := Email("email", in.Email)
		if err != nil {
			return nil, err
		}
		email = &e
	}
	hash, err := s.hash(ctx, in.Password)
	if err != nil {
		return nil, err
	}
	var out *ent.AdminUser
	err = s.tx(ctx, func(ctx context.Context) error {
		var err error
		out, err = s.store.Client(ctx).AdminUser.Create().SetUsername(in.Username).SetNillableEmail(email).
			SetPasswordHash(hash).SetRole(in.Role).Save(ctx)
		if err != nil {
			return err
		}
		return s.Audit(ctx, actor.event("account.create", "admin_user", out.ID,
			map[string]any{"username": in.Username, "role": string(in.Role)}))
	})
	if store.IsDuplicate(err) {
		// Names are unique across tenants: say which one it was.
		all := adminScope(ctx)
		taken, qerr := s.store.Client(all).AdminUser.Query().Where(adminuser.Username(in.Username)).Exist(all)
		if qerr == nil && !taken {
			return nil, ErrAccountEmailTaken
		}
		return nil, ErrUsernameTaken
	}
	if err != nil {
		return nil, fmt.Errorf("iam: create the account: %w", err)
	}
	return out, nil
}

// AccountUpdate changes the fields that are not nil.
type AccountUpdate struct {
	Role   *Role
	Status *adminuser.Status
}

// target loads an account that actor may manage.
func (s *Service) target(ctx context.Context, actor Actor, id uuid.UUID) (*ent.AdminUser, error) {
	a, err := inReach(ctx, s.store.Client(ctx).AdminUser.Query()).Where(adminuser.ID(id)).Only(ctx)
	switch {
	case ent.IsNotFound(err):
		return nil, ErrAccountNotFound
	case err != nil:
		return nil, fmt.Errorf("iam: find the account: %w", err)
	case a.ID == actor.ID:
		return nil, ErrSelfChange
	case !manageable(actor.Role, a.Role):
		return nil, ErrRoleNotAllowed
	}
	return a, nil
}

// UpdateAccount changes the role or status of another account. Both take effect
// at its next request.
func (s *Service) UpdateAccount(ctx context.Context, actor Actor, id uuid.UUID, in AccountUpdate) (*ent.AdminUser, error) {
	var out *ent.AdminUser
	err := s.tx(ctx, func(ctx context.Context) error {
		a, err := s.target(ctx, actor, id)
		if err != nil {
			return err
		}
		client := s.store.Client(ctx)
		upd := client.AdminUser.UpdateOneID(a.ID)
		detail := map[string]any{}
		if in.Role != nil && *in.Role != a.Role {
			// A tenant cannot be given or taken from an account, so nobody
			// becomes or stops being a platform administrator.
			if !manageable(actor.Role, *in.Role) || !fits(ctx, *in.Role) {
				return ErrRoleNotAllowed
			}
			upd.SetRole(*in.Role)
			detail["role"] = string(*in.Role)
		}
		disable := false
		if in.Status != nil && *in.Status != a.Status {
			disable = *in.Status == adminuser.StatusDisabled
			if disable && a.Role == PlatformAdmin {
				if err := s.keepAPlatformAdmin(ctx, a.ID); err != nil {
					return err
				}
			}
			upd.SetStatus(*in.Status)
			detail["status"] = string(*in.Status)
		}
		if out, err = upd.Save(ctx); err != nil {
			return err
		}
		if disable {
			if err := s.endSessions(ctx, a.ID, uuid.Nil); err != nil {
				return err
			}
		}
		return s.Audit(ctx, actor.event("account.update", "admin_user", a.ID, detail))
	})
	if err != nil {
		if errors.Is(err, ErrAccountNotFound) || errors.Is(err, ErrSelfChange) || errors.Is(err, ErrRoleNotAllowed) || errors.Is(err, ErrLastPlatformAdmin) {
			return nil, err
		}
		return nil, fmt.Errorf("iam: change the account: %w", err)
	}
	return out, nil
}

// keepAPlatformAdmin fails when no active platform administrator but except
// would be left. It first locks them all, so that two administrators disabling
// each other at once cannot both succeed.
func (s *Service) keepAPlatformAdmin(ctx context.Context, except uuid.UUID) error {
	client := s.store.Client(ctx)
	if err := client.AdminUser.Update().
		Where(adminuser.RoleEQ(PlatformAdmin), adminuser.StatusEQ(adminuser.StatusActive), adminuser.TenantIDIsNil()).
		SetUpdatedAt(s.utc()).Exec(ctx); err != nil {
		return err
	}
	others, err := client.AdminUser.Query().Where(adminuser.RoleEQ(PlatformAdmin),
		adminuser.StatusEQ(adminuser.StatusActive), adminuser.IDNEQ(except)).Count(ctx)
	if err != nil {
		return err
	}
	if others == 0 {
		return ErrLastPlatformAdmin
	}
	return nil
}

// ResetPassword sets another account's password and ends its sign-ins.
func (s *Service) ResetPassword(ctx context.Context, actor Actor, id uuid.UUID, password string) error {
	if _, err := s.target(ctx, actor, id); err != nil {
		return err
	}
	if err := CheckPassword("password", password, MinConsolePassword, MaxConsolePassword); err != nil {
		return err
	}
	hash, err := s.hash(ctx, password)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(ctx context.Context) error {
		if err := s.store.Client(ctx).AdminUser.UpdateOneID(id).SetPasswordHash(hash).Exec(ctx); err != nil {
			return err
		}
		if err := s.endSessions(ctx, id, uuid.Nil); err != nil {
			return err
		}
		return s.Audit(ctx, actor.event("account.reset_password", "admin_user", id, nil))
	})
}

// validation turns a field refused by the schema into Invalid.
func validation(err error) (*Invalid, bool) {
	v, ok := errors.AsType[*ent.ValidationError](err)
	if !ok {
		return nil, false
	}
	return &Invalid{v.Name, InvalidFormat}, true
}
