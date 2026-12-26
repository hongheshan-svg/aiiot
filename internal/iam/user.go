package iam

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/catalog"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/refreshtoken"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// Limits on anonymous callers, per client address.
const (
	signInsPerAddress       = 30 // in signInWindow, per way of signing in
	signInWindow            = 5 * time.Minute
	registrationsPerAddress = 10 // per hour
	refreshesPerAddress     = 60 // per minute, also sign-outs
)

const (
	maxEmail    = 254
	maxNickname = 32
)

// Session is what a sign-in or refresh yields for an app user.
type Session struct {
	Access, Refresh string
	ExpiresIn       int // seconds until Access expires
	User            *ent.EndUser
}

// Email normalises an address: addresses are compared without regard to case.
func Email(field, s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	switch a, err := mail.ParseAddress(s); {
	case s == "":
		return "", &Invalid{field, Required}
	case len(s) > maxEmail:
		return "", &Invalid{field, TooLong}
	case err != nil || a.Address != s:
		return "", &Invalid{field, InvalidFormat}
	}
	return s, nil
}

// CheckNickname applies the contract's length.
func CheckNickname(field, s string) error {
	switch n := utf8.RuneCountInString(s); {
	case strings.TrimSpace(s) == "":
		return &Invalid{field, TooShort}
	case n > maxNickname:
		return &Invalid{field, TooLong}
	}
	return nil
}

// refresh tokens of app users name their tenant, so that one presented with
// another app key can be told apart without looking into other tenants.
func userPrefix(tenant uuid.UUID) string { return "rt1." + tenant.String() + "." }

func (s *Service) userSession(u *ent.EndUser, family uuid.UUID, refresh string) Session {
	return Session{
		Access:    s.sign(appPrefix, s.appKey, Claims{Account: u.ID, Tenant: u.TenantID, Session: family}),
		Refresh:   refresh,
		ExpiresIn: int(AccessTTL.Seconds()),
		User:      u,
	}
}

// signIn records a successful sign-in of u and starts its session.
func (s *Service) signIn(ctx context.Context, u *ent.EndUser, action, method string, c Client) (Session, error) {
	tokens := userTokens{s.store}
	var out Session
	err := s.tx(ctx, func(ctx context.Context) error {
		client := s.store.Client(ctx)
		now := s.utc()
		// Conditional, so that no session starts for an account that was
		// disabled meanwhile.
		u, err := client.EndUser.UpdateOne(u).Where(enduser.StatusEQ(enduser.StatusActive)).SetLastLoginAt(now).Save(ctx)
		if ent.IsNotFound(err) {
			return ErrAccountDisabled
		}
		if err != nil {
			return err
		}
		if _, err := client.RefreshToken.Delete().
			Where(refreshtoken.UserID(u.ID), refreshtoken.ExpiresAtLT(now)).Exec(ctx); err != nil {
			return err
		}
		refresh, family, err := s.startSession(ctx, tokens, userPrefix(u.TenantID), u.ID, c)
		if err != nil {
			return err
		}
		out = s.userSession(u, family, refresh)
		return s.Audit(ctx, Event{ActorType: ActorUser, ActorID: u.ID, Action: action, TargetType: "end_user",
			TargetID: u.ID, IP: c.IP(), Detail: map[string]any{"method": method}})
	})
	if err != nil {
		return Session{}, fmt.Errorf("iam: sign in: %w", err)
	}
	return out, nil
}

// refused audits a failed sign-in and returns why it failed. u is nil when the
// account is unknown; nothing the caller typed is recorded.
func (s *Service) refused(ctx context.Context, u *ent.EndUser, method string, c Client, why error) error {
	e := Event{ActorType: ActorUser, Action: "user.sign_in", TargetType: "end_user", IP: c.IP(), Failed: true,
		Detail: map[string]any{"method": method}}
	if u != nil {
		e.ActorID, e.TargetID = u.ID, u.ID
	}
	if err := s.Audit(ctx, e); err != nil {
		return err
	}
	return why
}

// NewUser is what a sign-up takes from the request.
type NewUser struct {
	// Locale is the canonical BCP 47 tag of the request.
	Locale string
}

// LoginWithCode signs in with an SMS code and creates the account on first use.
func (s *Service) LoginWithCode(ctx context.Context, b *ent.Brand, phone, code string, n NewUser, c Client) (Session, error) {
	if !s.Offers(ctx, b, LoginSMS) {
		return Session{}, ErrFeatureDisabled
	}
	if !phoneRE.MatchString(phone) {
		return Session{}, &Invalid{"phone", InvalidFormat}
	}
	if err := s.Limit(ctx, "sms-login", c.source(), signInsPerAddress, signInWindow); err != nil {
		return Session{}, err
	}
	find := func() (*ent.EndUser, error) {
		u, err := s.store.Client(ctx).EndUser.Query().Where(enduser.Phone(phone)).Only(ctx)
		if ent.IsNotFound(err) {
			return nil, nil
		}
		return u, err
	}
	if err := s.useCode(ctx, phone, code); err != nil {
		if errors.Is(err, ErrInvalidCode) || errors.Is(err, ErrCodeExpired) || errors.Is(err, ErrTooManyAttempts) {
			u, ferr := find()
			if ferr != nil {
				return Session{}, ferr
			}
			return Session{}, s.refused(ctx, u, LoginSMS, c, err)
		}
		return Session{}, err
	}
	u, err := find()
	if err != nil {
		return Session{}, fmt.Errorf("iam: find the user: %w", err)
	}
	action := "user.sign_in"
	if u == nil {
		action = "user.register"
		nickname := catalog.Text(catalog.Match(n.Locale, b.DefaultLocale), "user.default_nickname", phone[len(phone)-4:])
		u, err = s.store.Client(ctx).EndUser.Create().SetPhone(phone).SetNickname(nickname).SetLocale(n.Locale).Save(ctx)
		if store.IsDuplicate(err) {
			action = "user.sign_in"
			u, err = find()
		}
		if err != nil || u == nil {
			return Session{}, fmt.Errorf("iam: create the user: %w", err)
		}
	}
	if u.Status != enduser.StatusActive {
		return Session{}, s.refused(ctx, u, LoginSMS, c, ErrAccountDisabled)
	}
	return s.signIn(ctx, u, action, LoginSMS, c)
}

// Register creates an account with email and password and signs it in.
func (s *Service) Register(ctx context.Context, b *ent.Brand, email, password, nickname string, n NewUser, c Client) (Session, error) {
	if !s.Offers(ctx, b, LoginEmail) {
		return Session{}, ErrFeatureDisabled
	}
	email, err := Email("email", email)
	if err != nil {
		return Session{}, err
	}
	if err := errors.Join(CheckPassword("password", password, MinUserPassword, MaxUserPassword), CheckNickname("nickname", nickname)); err != nil {
		return Session{}, err
	}
	if err := s.Limit(ctx, "register", c.source(), registrationsPerAddress, time.Hour); err != nil {
		return Session{}, err
	}
	hash, err := s.hash(ctx, password)
	if err != nil {
		return Session{}, err
	}
	u, err := s.store.Client(ctx).EndUser.Create().SetEmail(email).SetPasswordHash(hash).
		SetNickname(nickname).SetLocale(n.Locale).Save(ctx)
	if store.IsDuplicate(err) {
		return Session{}, ErrEmailTaken
	}
	if err != nil {
		return Session{}, fmt.Errorf("iam: create the user: %w", err)
	}
	return s.signIn(ctx, u, "user.register", LoginEmail, c)
}

// Login signs in with email and password. An unknown address and a wrong
// password take the same time and give the same error.
func (s *Service) Login(ctx context.Context, b *ent.Brand, email, password string, c Client) (Session, error) {
	if !s.Offers(ctx, b, LoginEmail) {
		return Session{}, ErrFeatureDisabled
	}
	email, err := Email("email", email)
	if err != nil {
		return Session{}, err
	}
	if err := s.Limit(ctx, "email-login", c.source(), signInsPerAddress, signInWindow); err != nil {
		return Session{}, err
	}
	tenant, _ := tenancy.Tenant(ctx)
	u, err := s.store.Client(ctx).EndUser.Query().Where(enduser.Email(email)).Only(ctx)
	hash := ""
	switch {
	case ent.IsNotFound(err):
		u = nil
	case err != nil:
		return Session{}, fmt.Errorf("iam: find the user: %w", err)
	case u.PasswordHash != nil:
		hash = *u.PasswordHash
	}
	// Counted only now, so that an outage of the database uses up no attempts.
	clear, err := s.attempt(ctx, "user/"+tenant.String()+"/"+email)
	if err != nil {
		return Session{}, err
	}
	ok, err := s.verify(ctx, hash, password)
	if err != nil {
		return Session{}, err
	}
	if !ok {
		return Session{}, s.refused(ctx, u, LoginEmail, c, ErrInvalidCredentials)
	}
	clear()
	if u.Status != enduser.StatusActive {
		return Session{}, s.refused(ctx, u, LoginEmail, c, ErrAccountDisabled)
	}
	return s.signIn(ctx, u, "user.sign_in", LoginEmail, c)
}

// userTokenTenant reads the tenant a refresh token of an app user names.
func userTokenTenant(token string) (uuid.UUID, bool) {
	parts := strings.Split(token, ".")
	if len(token) > 200 || len(parts) != 3 || parts[0] != "rt1" {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(parts[1])
	return id, err == nil && id != uuid.Nil
}

// Refresh exchanges a refresh token for a new pair.
func (s *Service) Refresh(ctx context.Context, token string, c Client) (Session, error) {
	if err := s.Limit(ctx, "refresh", c.source(), refreshesPerAddress, time.Minute); err != nil {
		return Session{}, err
	}
	tenant, ok := userTokenTenant(token)
	if !ok {
		return Session{}, ErrRefreshInvalid
	}
	if bound, _ := tenancy.Tenant(ctx); bound != tenant {
		return Session{}, ErrTenantMismatch
	}
	tokens := userTokens{s.store}
	row, theft, err := s.usable(ctx, tokens, token)
	if theft {
		if aerr := s.Audit(ctx, Event{ActorType: ActorUser, ActorID: row.owner, Action: "user.session_replayed",
			TargetType: "end_user", TargetID: row.owner, IP: c.IP(), Failed: true}); aerr != nil {
			return Session{}, aerr
		}
	}
	if err != nil {
		return Session{}, err
	}
	u, err := s.store.Client(ctx).EndUser.Query().Where(enduser.ID(row.owner)).Only(ctx)
	if ent.IsNotFound(err) || (err == nil && u.Status == enduser.StatusDeleted) {
		return Session{}, ErrRefreshInvalid
	}
	if err != nil {
		return Session{}, fmt.Errorf("iam: find the user: %w", err)
	}
	if u.Status != enduser.StatusActive {
		return Session{}, ErrAccountDisabled
	}
	refresh, err := s.rotate(ctx, tokens, userPrefix(u.TenantID), row, c)
	if err != nil {
		return Session{}, err
	}
	return s.userSession(u, row.family, refresh), nil
}

// Logout ends the sign-in of a refresh token. An unknown, revoked or foreign
// token is not an error.
func (s *Service) Logout(ctx context.Context, token string, c Client) error {
	if err := s.Limit(ctx, "logout", c.source(), refreshesPerAddress, time.Minute); err != nil {
		return err
	}
	tokens := userTokens{s.store}
	row, err := tokens.find(ctx, digest(token))
	if err != nil {
		return fmt.Errorf("iam: find a refresh token: %w", err)
	}
	if row == nil || row.revoked != nil {
		return nil
	}
	return s.tx(ctx, func(ctx context.Context) error {
		if err := s.revokeFamily(ctx, tokens, row.family); err != nil {
			return err
		}
		return s.Audit(ctx, Event{ActorType: ActorUser, ActorID: row.owner, Action: "user.sign_out",
			TargetType: "end_user", TargetID: row.owner, IP: c.IP()})
	})
}

// User loads the account of an access token and checks that it may be used.
// ctx is bound to the tenant of the claims.
func (s *Service) User(ctx context.Context, c Claims) (*ent.EndUser, error) {
	u, err := s.store.Client(ctx).EndUser.Query().Where(enduser.ID(c.Account)).Only(ctx)
	switch {
	case ent.IsNotFound(err):
		return nil, ErrTokenInvalid
	case err != nil:
		return nil, fmt.Errorf("iam: find the user: %w", err)
	case u.Status == enduser.StatusDeleted:
		return nil, ErrTokenInvalid
	case u.Status != enduser.StatusActive:
		return nil, ErrAccountDisabled
	}
	return u, nil
}

// UserUpdate changes the fields that are not nil. An empty string clears an
// optional one.
type UserUpdate struct {
	Nickname, AvatarURL, Locale, Country *string
}

// UpdateUser applies u to the user.
func (s *Service) UpdateUser(ctx context.Context, id uuid.UUID, in UserUpdate) (*ent.EndUser, error) {
	// Only an active account: a deleted one stays empty.
	upd := s.store.Client(ctx).EndUser.UpdateOneID(id).Where(enduser.StatusEQ(enduser.StatusActive))
	if in.Nickname != nil {
		if err := CheckNickname("nickname", *in.Nickname); err != nil {
			return nil, err
		}
		upd.SetNickname(*in.Nickname)
	}
	// The caller has turned the address of an upload into what is stored.
	if in.AvatarURL != nil {
		upd.SetAvatarURL(*in.AvatarURL)
	}
	if in.Locale != nil {
		upd.SetLocale(*in.Locale)
	}
	if in.Country != nil {
		upd.SetCountry(*in.Country)
	}
	u, err := upd.Save(ctx)
	if v, ok := errors.AsType[*ent.ValidationError](err); ok {
		return nil, &Invalid{v.Name, InvalidFormat}
	}
	if ent.IsNotFound(err) {
		return nil, ErrTokenInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("iam: change the user: %w", err)
	}
	return u, nil
}
