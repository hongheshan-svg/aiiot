package iam

// Console accounts: signing in and the own account.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/adminrefreshtoken"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/adminuser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/tenant"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

const adminRefreshPrefix = "art1."

// AdminSession is what a sign-in or refresh yields for a console account.
type AdminSession struct {
	Access, Refresh string
	ExpiresIn       int
	Account         *ent.AdminUser
}

// Actor is the console account, or the operator at the command line, doing a
// change.
type Actor struct {
	ID   uuid.UUID // uuid.Nil for the command line
	Role Role
	IP   string
}

// System is the actor of commands run on the server.
var System = Actor{Role: PlatformAdmin}

func (a Actor) event(action, targetType string, target uuid.UUID, detail map[string]any) Event {
	e := Event{ActorType: ActorAdmin, ActorID: a.ID, Action: action, TargetType: targetType, TargetID: target,
		IP: a.IP, Detail: detail}
	if a.ID == uuid.Nil {
		e.ActorType = ActorSystem
	}
	return e
}

// adminScope is where console accounts are looked up before a tenant is known.
func adminScope(ctx context.Context) context.Context {
	return tenancy.Bypass(ctx, tenancy.AdminAuth)
}

// tenantOf binds ctx to the account's tenant, for its audit entries; those of
// platform administrators belong to the platform.
func tenantOf(ctx context.Context, a *ent.AdminUser) context.Context {
	if a != nil && a.TenantID != nil {
		return tenancy.WithTenant(ctx, *a.TenantID)
	}
	return ctx
}

func (s *Service) tenantActive(ctx context.Context, id *uuid.UUID) error {
	if id == nil {
		return nil
	}
	ok, err := s.store.Client(ctx).Tenant.Query().Where(tenant.ID(*id), tenant.StatusEQ(tenant.StatusActive)).Exist(ctx)
	if err != nil {
		return fmt.Errorf("iam: find the tenant: %w", err)
	}
	if !ok {
		return ErrTenantSuspended
	}
	return nil
}

func (s *Service) adminSession(a *ent.AdminUser, family uuid.UUID, refresh string) AdminSession {
	c := Claims{Account: a.ID, Session: family}
	if a.TenantID != nil {
		c.Tenant = *a.TenantID
	}
	return AdminSession{Access: s.sign(adminPrefix, s.adminKey, c), Refresh: refresh,
		ExpiresIn: int(AccessTTL.Seconds()), Account: a}
}

// AdminLogin signs a console account in. ctx has no tenant.
func (s *Service) AdminLogin(ctx context.Context, username, password string, c Client) (AdminSession, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if err := s.Limit(ctx, "admin-login", c.source(), signInsPerAddress, signInWindow); err != nil {
		return AdminSession{}, err
	}
	all := adminScope(ctx)
	a, err := s.store.Client(all).AdminUser.Query().Where(adminuser.Username(username)).Only(all)
	hash := ""
	switch {
	case ent.IsNotFound(err):
		a = nil
	case err != nil:
		return AdminSession{}, fmt.Errorf("iam: find the account: %w", err)
	default:
		hash = a.PasswordHash
	}
	// Counted only now: a sign-in that fails because the database is away
	// checks no password and must not use up the attempts of the account.
	clear, err := s.attempt(ctx, "admin/"+username)
	if err != nil {
		return AdminSession{}, err
	}
	ok, err := s.verify(ctx, hash, password)
	if err != nil {
		return AdminSession{}, err
	}
	refused := func(why error) (AdminSession, error) {
		e := Event{ActorType: ActorAdmin, Action: "admin.sign_in", TargetType: "admin_user", IP: c.IP(), Failed: true}
		if a != nil {
			e.ActorID, e.TargetID = a.ID, a.ID
		}
		if err := s.Audit(tenantOf(all, a), e); err != nil {
			return AdminSession{}, err
		}
		return AdminSession{}, why
	}
	if !ok {
		return refused(ErrInvalidCredentials)
	}
	clear()
	if a.Status != adminuser.StatusActive {
		return refused(ErrAccountDisabled)
	}
	if err := s.tenantActive(all, a.TenantID); err != nil {
		if errors.Is(err, ErrTenantSuspended) {
			return refused(err)
		}
		return AdminSession{}, err
	}
	var out AdminSession
	err = s.tx(all, func(ctx context.Context) error {
		client := s.store.Client(ctx)
		now := s.utc()
		a, err := client.AdminUser.UpdateOne(a).SetLastLoginAt(now).Save(ctx)
		if err != nil {
			return err
		}
		if _, err := client.AdminRefreshToken.Delete().
			Where(adminrefreshtoken.AdminUserID(a.ID), adminrefreshtoken.ExpiresAtLT(now)).Exec(ctx); err != nil {
			return err
		}
		refresh, family, err := s.startSession(ctx, adminTokens{s.store, a.TenantID}, adminRefreshPrefix, a.ID, c)
		if err != nil {
			return err
		}
		out = s.adminSession(a, family, refresh)
		return s.Audit(tenantOf(ctx, a), Event{ActorType: ActorAdmin, ActorID: a.ID, Action: "admin.sign_in",
			TargetType: "admin_user", TargetID: a.ID, IP: c.IP()})
	})
	if err != nil {
		return AdminSession{}, fmt.Errorf("iam: sign in: %w", err)
	}
	return out, nil
}

// AdminRefresh exchanges a refresh token for a new pair. ctx has no tenant.
func (s *Service) AdminRefresh(ctx context.Context, token string, c Client) (AdminSession, error) {
	if err := s.Limit(ctx, "admin-refresh", c.source(), refreshesPerAddress, time.Minute); err != nil {
		return AdminSession{}, err
	}
	all := adminScope(ctx)
	tokens := adminTokens{store: s.store}
	row, theft, err := s.usable(all, tokens, token)
	if err != nil && !theft {
		return AdminSession{}, err
	}
	a, aerr := s.store.Client(all).AdminUser.Query().Where(adminuser.ID(row.owner)).Only(all)
	if aerr != nil {
		return AdminSession{}, fmt.Errorf("iam: find the account: %w", aerr)
	}
	if theft {
		if aerr := s.Audit(tenantOf(all, a), Event{ActorType: ActorAdmin, ActorID: a.ID, Action: "admin.session_replayed",
			TargetType: "admin_user", TargetID: a.ID, IP: c.IP(), Failed: true}); aerr != nil {
			return AdminSession{}, aerr
		}
		return AdminSession{}, err
	}
	if a.Status != adminuser.StatusActive {
		return AdminSession{}, ErrAccountDisabled
	}
	if err := s.tenantActive(all, a.TenantID); err != nil {
		return AdminSession{}, err
	}
	tokens.tenant = a.TenantID
	refresh, err := s.rotate(all, tokens, adminRefreshPrefix, row, c)
	if err != nil {
		return AdminSession{}, err
	}
	return s.adminSession(a, row.family, refresh), nil
}

// AdminLogout ends the sign-in of a refresh token. ctx has no tenant.
func (s *Service) AdminLogout(ctx context.Context, token string, c Client) error {
	if err := s.Limit(ctx, "admin-logout", c.source(), refreshesPerAddress, time.Minute); err != nil {
		return err
	}
	all := adminScope(ctx)
	tokens := adminTokens{store: s.store}
	row, err := tokens.find(all, digest(token))
	if err != nil {
		return fmt.Errorf("iam: find a refresh token: %w", err)
	}
	if row == nil || row.revoked != nil {
		return nil
	}
	a, err := s.store.Client(all).AdminUser.Query().Where(adminuser.ID(row.owner)).Only(all)
	if err != nil {
		return fmt.Errorf("iam: find the account: %w", err)
	}
	return s.tx(all, func(ctx context.Context) error {
		if err := s.revokeFamily(ctx, tokens, row.family); err != nil {
			return err
		}
		return s.Audit(tenantOf(ctx, a), Event{ActorType: ActorAdmin, ActorID: a.ID, Action: "admin.sign_out",
			TargetType: "admin_user", TargetID: a.ID, IP: c.IP()})
	})
}

// Admin verifies an access token of a console account and loads the account.
// Unlike for app users, signing out and resetting the password take effect at
// once: the session of the token must still be alive. ctx has no tenant.
func (s *Service) Admin(ctx context.Context, token string) (*ent.AdminUser, Claims, error) {
	c, err := s.open(adminPrefix, s.adminKey, token)
	if err != nil {
		return nil, Claims{}, err
	}
	a, err := s.SignedIn(ctx, c.Account, c.Session)
	if err != nil {
		return nil, Claims{}, err
	}
	return a, c, nil
}

// SignedIn loads an account whose sign-in is still alive: not signed out, the
// account active and its tenant too. It is for what outlasts the request that
// presented the token, such as a stream. ctx has no tenant.
func (s *Service) SignedIn(ctx context.Context, account, session uuid.UUID) (*ent.AdminUser, error) {
	all := adminScope(ctx)
	a, err := s.store.Client(all).AdminUser.Query().Where(adminuser.ID(account)).Only(all)
	if ent.IsNotFound(err) {
		return nil, ErrTokenInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("iam: find the account: %w", err)
	}
	if a.Status != adminuser.StatusActive {
		return nil, ErrAccountDisabled
	}
	alive, err := s.store.Client(all).AdminRefreshToken.Query().Where(adminrefreshtoken.AdminUserID(a.ID),
		adminrefreshtoken.FamilyID(session), adminrefreshtoken.RevokedAtIsNil(),
		adminrefreshtoken.ExpiresAtGT(s.utc())).Exist(all)
	if err != nil {
		return nil, fmt.Errorf("iam: find the session: %w", err)
	}
	if !alive {
		return nil, ErrTokenInvalid
	}
	if err := s.tenantActive(all, a.TenantID); err != nil {
		return nil, err
	}
	return a, nil
}

// SetOwnLocale changes the display language of the console; "" clears it.
func (s *Service) SetOwnLocale(ctx context.Context, actor Actor, locale string) (*ent.AdminUser, error) {
	all := adminScope(ctx)
	var out *ent.AdminUser
	err := s.tx(all, func(ctx context.Context) error {
		var err error
		if out, err = s.store.Client(ctx).AdminUser.UpdateOneID(actor.ID).SetLocale(locale).Save(ctx); err != nil {
			return err
		}
		return s.Audit(tenantOf(ctx, out), actor.event("account.update_profile", "admin_user", actor.ID, nil))
	})
	if v, ok := validation(err); ok {
		return nil, v
	}
	if err != nil {
		return nil, fmt.Errorf("iam: change the account: %w", err)
	}
	return out, nil
}

// ChangeOwnPassword needs the old password. It ends every other sign-in of the
// account; session is the one that stays.
func (s *Service) ChangeOwnPassword(ctx context.Context, actor Actor, session uuid.UUID, old, password string) error {
	if err := CheckPassword("new_password", password, MinConsolePassword, MaxConsolePassword); err != nil {
		return err
	}
	all := adminScope(ctx)
	a, err := s.store.Client(all).AdminUser.Query().Where(adminuser.ID(actor.ID)).Only(all)
	if err != nil {
		return fmt.Errorf("iam: find the account: %w", err)
	}
	clear, err := s.attempt(ctx, "admin/"+a.Username)
	if err != nil {
		return err
	}
	ok, err := s.verify(ctx, a.PasswordHash, old)
	if err != nil {
		return err
	}
	if !ok {
		e := actor.event("account.change_password", "admin_user", a.ID, nil)
		e.Failed = true
		if err := s.Audit(tenantOf(all, a), e); err != nil {
			return err
		}
		return ErrInvalidCredentials
	}
	clear()
	hash, err := s.hash(ctx, password)
	if err != nil {
		return err
	}
	return s.tx(all, func(ctx context.Context) error {
		if err := s.store.Client(ctx).AdminUser.UpdateOneID(a.ID).SetPasswordHash(hash).Exec(ctx); err != nil {
			return err
		}
		if err := s.endSessions(ctx, a.ID, session); err != nil {
			return err
		}
		return s.Audit(tenantOf(ctx, a), actor.event("account.change_password", "admin_user", a.ID, nil))
	})
}

// endSessions revokes every sign-in of an account but keep.
func (s *Service) endSessions(ctx context.Context, account, keep uuid.UUID) error {
	all := adminScope(ctx)
	q := s.store.Client(all).AdminRefreshToken.Update().
		Where(adminrefreshtoken.AdminUserID(account), adminrefreshtoken.RevokedAtIsNil()).SetRevokedAt(s.utc())
	if keep != uuid.Nil {
		q.Where(adminrefreshtoken.FamilyIDNEQ(keep))
	}
	if err := q.Exec(all); err != nil {
		return fmt.Errorf("iam: end the sessions: %w", err)
	}
	return nil
}
