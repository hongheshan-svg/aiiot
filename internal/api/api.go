// Package api is the api role: it serves the REST API of the app and of the web
// console on the public HTTP listener. It holds HTTP only; accounts, tokens and
// permissions are in package iam.
package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/api/adminapi"
	"github.com/hongheshan-svg/aiiot/internal/api/appapi"
	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/app"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/notify"
)

// Where the two APIs are mounted.
const (
	AppPath   = "/api/app/v1"
	AdminPath = "/api/admin/v1"
)

type role struct{ log *slog.Logger }

// Option sets what the app API needs from outside its imports.
type Option func(*appapi.Deps)

// WithModerator sets the content moderation of texts that a child will meet.
func WithModerator(m func(ctx context.Context, text, language string) (blocked bool, err error)) Option {
	return func(d *appapi.Deps) { d.Moderator = m }
}

// WithProvided names optional features that the server can provide.
func WithProvided(features ...string) Option {
	return func(d *appapi.Deps) { d.Provided = append(d.Provided, features...) }
}

// WithCallTimeout bounds service calls of devices.
func WithCallTimeout(timeout time.Duration) Option {
	return func(d *appapi.Deps) { d.CallTimeout = timeout }
}

// New builds the api role and mounts its routes.
func New(h app.Host) (app.Component, error) { return newRole(h) }

// NewWith is New with options, as a factory of the role.
func NewWith(opts ...Option) app.RoleConstructor {
	return func(h app.Host) (app.Component, error) { return newRole(h, opts...) }
}

func newRole(h app.Host, opts ...Option) (app.Component, error) {
	inf := h.Infra
	env := notify.Env{NodeID: inf.Config.Node.ID, DataDir: inf.Config.DataDir, Logger: inf.Log.With("component", "notify")}
	sms, err := notify.OpenSMS(context.Background(), inf.Config.SMS.Driver, env)
	if err != nil {
		return nil, fmt.Errorf("api: sms.driver: %w", err)
	}
	// Nothing sends mail yet; a driver that cannot be opened must still be told.
	if _, err := notify.OpenMail(context.Background(), inf.Config.Email.Driver, env); err != nil {
		return nil, fmt.Errorf("api: email.driver: %w", err)
	}
	if sms == nil {
		inf.Log.Warn("no sms.driver is configured: no verification codes can be sent, so sms_login is not offered")
	}
	appHandler, adminHandler, err := Build(inf, sms, nil, opts...)
	if err != nil {
		return nil, err
	}
	h.Router.Mount(AppPath, appHandler)
	h.Router.Mount(AdminPath, adminHandler)
	return &role{log: inf.Log}, nil
}

// Server is one of the two APIs.
type Server interface {
	http.Handler
	// Routes lists what is mounted as "METHOD /path".
	Routes() ([]string, error)
}

// Build makes the two APIs on an infrastructure. sms may be nil; now is the
// clock of accounts and tokens, nil for time.Now.
func Build(inf *infra.Infra, sms notify.SMS, now func() time.Time, opts ...Option) (appAPI, adminAPI Server, err error) {
	appAPI, adminAPI, _, err = build(inf, sms, now, opts)
	return appAPI, adminAPI, err
}

// BuildWithAccounts is Build, and also returns the account service of the two,
// for tests that add operations of their own.
func BuildWithAccounts(inf *infra.Infra, sms notify.SMS, now func() time.Time, opts ...Option) (appAPI, adminAPI Server, accounts *iam.Service, err error) {
	return build(inf, sms, now, opts)
}

func build(inf *infra.Infra, sms notify.SMS, now func() time.Time, opts []Option) (appAPI, adminAPI Server, accounts *iam.Service, err error) {
	secret, err := inf.Config.Security.JWTSecretBytes()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("api: %w", err)
	}
	accounts, err = iam.New(iam.Options{Store: inf.Store, KV: inf.KV, SMS: sms, Secret: secret,
		Log: inf.Log.With("component", "iam"), Now: now})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("api: %w", err)
	}
	server := func() (*rest.Server, error) {
		return rest.NewServer(rest.Options{Log: inf.Log.With("component", "api"), Secret: secret, KV: inf.KV,
			Sealer: inf.Sealer, TrustedProxies: inf.Config.API.TrustedPrefixes()})
	}
	a, err := server()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("api: %w", err)
	}
	b, err := server()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("api: %w", err)
	}
	deps := &appapi.Deps{Infra: inf, IAM: accounts, Now: now}
	for _, o := range opts {
		o(deps)
	}
	return appapi.New(a, deps),
		adminapi.New(b, &adminapi.Deps{Infra: inf, IAM: accounts}), accounts, nil
}

func (r *role) Name() string { return config.RoleAPI }

func (r *role) Start(context.Context) error {
	r.log.Info("role enabled", "role", r.Name())
	return nil
}

func (r *role) Stop(context.Context) error { return nil }
