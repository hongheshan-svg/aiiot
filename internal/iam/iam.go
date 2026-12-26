// Package iam holds accounts and what guards them: passwords, verification
// codes, access and refresh tokens, permissions, tenants and the audit log. It
// knows nothing of HTTP: the api packages translate its errors.
//
// Unless a method says otherwise, ctx is already bound to a tenant with
// tenancy.WithTenant.
package iam

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"runtime"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	"github.com/hongheshan-svg/aiiot/internal/infra/notify"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
)

// Lifetimes are fixed by the API contract.
const (
	AccessTTL  = 15 * time.Minute
	RefreshTTL = 30 * 24 * time.Hour
	// ReuseGrace is how long a refresh token that has been exchanged is still
	// accepted, for a client that lost the answer.
	ReuseGrace = 30 * time.Second
)

// Errors that callers test with errors.Is.
var (
	ErrUnknownAppKey      = errors.New("iam: unknown app key")
	ErrAppSuspended       = errors.New("iam: the tenant of the app is suspended")
	ErrTenantSuspended    = errors.New("iam: the tenant is suspended")
	ErrTenantMismatch     = errors.New("iam: the token belongs to another tenant")
	ErrFeatureDisabled    = errors.New("iam: the feature is not available")
	ErrAccountDisabled    = errors.New("iam: the account is disabled")
	ErrTokenInvalid       = errors.New("iam: invalid access token")
	ErrTokenExpired       = errors.New("iam: expired access token")
	ErrRefreshInvalid     = errors.New("iam: invalid refresh token")
	ErrInvalidCredentials = errors.New("iam: wrong account or password")
	ErrTooManyAttempts    = errors.New("iam: too many attempts")
	ErrInvalidCode        = errors.New("iam: wrong code")
	ErrCodeExpired        = errors.New("iam: the code has expired or was used")
	ErrSendFailed         = errors.New("iam: the message could not be sent")
	ErrEmailTaken         = errors.New("iam: the email address is taken")
	ErrUsernameTaken      = errors.New("iam: the user name is taken")
	ErrAccountEmailTaken  = errors.New("iam: the email address of another account")
	ErrAccountNotFound    = errors.New("iam: no such account")
	ErrTenantNotFound     = errors.New("iam: no such tenant")
	ErrTenantExists       = errors.New("iam: the slug or app key is taken")
	ErrRoleNotAllowed     = errors.New("iam: the role may not be managed or granted")
	ErrSelfChange         = errors.New("iam: not on the own account")
	ErrLastPlatformAdmin  = errors.New("iam: the last active platform administrator")
)

// Invalid reports a refused value. Field is the name in the API contract and
// Reason one of the codes of its FieldError.
type Invalid struct{ Field, Reason string }

func (e *Invalid) Error() string { return "iam: " + e.Field + ": " + e.Reason }

// The reasons of Invalid.
const (
	Required      = "required"
	TooShort      = "too_short"
	TooLong       = "too_long"
	InvalidFormat = "invalid_format"
	NotAllowed    = "not_allowed"
)

// Client is where a request came from.
type Client struct {
	Addr      netip.Addr // invalid when unknown
	UserAgent string
}

// IP is the address as recorded.
func (c Client) IP() string {
	if !c.Addr.IsValid() {
		return ""
	}
	return c.Addr.String()
}

// source is what limits per client count: an IPv4 address, or the /64 of an
// IPv6 one, which a single host can rotate through.
func (c Client) source() string {
	if c.Addr.Is6() {
		p, _ := c.Addr.Prefix(64)
		return p.String()
	}
	return c.IP()
}

// Options is what a Service needs.
type Options struct {
	Store *store.Store
	// KV is needed to sign in; managing accounts and tenants works without.
	KV kv.Store
	// SMS delivers codes; nil means signing in by SMS is not offered.
	SMS notify.SMS
	// Secret is the decoded security.jwt_secret. Every key is derived from it
	// for one purpose.
	Secret []byte
	Log    *slog.Logger
	// Now is replaceable in tests; nil means time.Now.
	Now func() time.Time
}

// Service is safe for concurrent use.
type Service struct {
	store *store.Store
	kv    kv.Store
	// counts limits guesses and calls, also while kv is away.
	counts *kv.Counter
	sms    notify.SMS
	log    *slog.Logger
	now    func() time.Time

	appKey, adminKey, codeKey []byte
	// hashing bounds how many passwords are hashed at once, since each takes
	// tens of megabytes.
	hashing chan struct{}
	// dummy is verified when there is no password to check, so that an unknown
	// account takes as long as a known one.
	dummy string
}

// New builds a Service.
func New(o Options) (*Service, error) {
	if o.Store == nil {
		return nil, errors.New("iam: needs a store")
	}
	if len(o.Secret) < 32 {
		return nil, errors.New("iam: the secret needs at least 32 bytes")
	}
	s := &Service{store: o.Store, kv: o.KV, counts: kv.NewCounter(o.KV), sms: o.SMS, log: o.Log, now: o.Now,
		hashing: make(chan struct{}, max(2, runtime.GOMAXPROCS(0)))}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	if s.now == nil {
		s.now = time.Now
	}
	for purpose, key := range map[string]*[]byte{
		"aiiot/access-token/app/v1":   &s.appKey,
		"aiiot/access-token/admin/v1": &s.adminKey,
		"aiiot/sms-code/v1":           &s.codeKey,
	} {
		k, err := crypto.DeriveKey(o.Secret, purpose)
		if err != nil {
			return nil, fmt.Errorf("iam: %w", err)
		}
		*key = k
	}
	var err error
	if s.dummy, err = hashPassword("there is no such account"); err != nil {
		return nil, err
	}
	return s, nil
}

// SMSAvailable reports whether codes can be delivered for the tenant ctx is
// bound to. A sender that depends on the tenant answers for itself.
func (s *Service) SMSAvailable(ctx context.Context) bool {
	if a, ok := s.sms.(interface{ SMSAvailable(context.Context) bool }); ok {
		return a.SMSAvailable(ctx)
	}
	return s.sms != nil
}

// utc is the current time as the database keeps it.
func (s *Service) utc() time.Time { return s.now().UTC().Truncate(time.Microsecond) }

func digest(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func mac(key []byte, parts ...string) []byte {
	h := hmac.New(sha256.New, key)
	for _, p := range parts {
		fmt.Fprintf(h, "%d:%s", len(p), p)
	}
	return h.Sum(nil)
}

// tx runs fn in a transaction. Store calls made with its ctx join it.
func (s *Service) tx(ctx context.Context, fn func(ctx context.Context) error) error {
	return s.store.WithTx(ctx, func(ctx context.Context, _ *ent.Client) error { return fn(ctx) })
}
