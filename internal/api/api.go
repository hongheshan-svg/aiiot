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
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/notify"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
)

// Where the two APIs are mounted.
const (
	AppPath   = "/api/app/v1"
	AdminPath = "/api/admin/v1"
)

type role struct {
	log   *slog.Logger
	admin Server
}

// adminServer is the admin API with what it holds open.
type adminServer struct {
	Server
	series tsdb.Store
}

// New builds the api role and mounts its routes.
func New(h app.Host) (app.Component, error) {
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
	appHandler, adminHandler, err := Build(inf, sms, nil)
	if err != nil {
		return nil, err
	}
	h.Router.Mount(AppPath, appHandler)
	h.Router.Mount(AdminPath, adminHandler)
	return &role{log: inf.Log, admin: adminHandler}, nil
}

// Server is one of the two APIs.
type Server interface {
	http.Handler
	// Routes lists what is mounted as "METHOD /path".
	Routes() ([]string, error)
}

// Build makes the two APIs on an infrastructure. sms may be nil; now is the
// clock of accounts and tokens, nil for time.Now.
func Build(inf *infra.Infra, sms notify.SMS, now func() time.Time) (appAPI, adminAPI Server, err error) {
	appAPI, adminAPI, _, err = build(inf, sms, now)
	return appAPI, adminAPI, err
}

// BuildWithAccounts is Build, and also returns the account service of the two,
// for tests that add operations of their own.
func BuildWithAccounts(inf *infra.Infra, sms notify.SMS, now func() time.Time) (appAPI, adminAPI Server, accounts *iam.Service, err error) {
	return build(inf, sms, now)
}

func build(inf *infra.Infra, sms notify.SMS, now func() time.Time) (appAPI, adminAPI Server, accounts *iam.Service, err error) {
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
	// The role closes it when it stops.
	series, err := tsdb.Open(context.Background(), inf.Config.TSDB, tsdb.Env{
		Env:   driver.Env{NodeID: inf.Config.Node.ID, DataDir: inf.Config.DataDir, Logger: inf.Log.With("component", "tsdb")},
		Store: inf.Store,
	})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("api: %w", err)
	}
	admin := adminapi.New(b, &adminapi.Deps{Infra: inf, IAM: accounts, TSDB: series,
		Downlink: downlink.NewClient(inf.Bus, downlink.WithStore(inf.Store))})
	return appapi.New(a, &appapi.Deps{Infra: inf, IAM: accounts}), adminServer{admin, series}, accounts, nil
}

func (r *role) Name() string { return config.RoleAPI }

func (r *role) Start(context.Context) error {
	r.log.Info("role enabled", "role", r.Name())
	return nil
}

func (r *role) Stop(context.Context) error {
	if a, ok := r.admin.(adminServer); ok {
		return a.series.Close()
	}
	return nil
}
