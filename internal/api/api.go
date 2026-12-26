// Package api is the api role: it serves the REST API of the app and of the web
// console on the public HTTP listener. It holds HTTP only; accounts, tokens and
// permissions are in package iam.
package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/adminapi"
	"github.com/hongheshan-svg/aiiot/internal/api/appapi"
	"github.com/hongheshan-svg/aiiot/internal/api/console"
	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/app"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/notify"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
	"github.com/hongheshan-svg/aiiot/internal/voiceprint"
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

// Option sets what the two APIs need from outside their imports.
type Option func(*appapi.Deps, *adminapi.Deps)

// WithDevicePlugins sets the checks of the protocol adapters and capabilities,
// with which the console registers devices and moves them behind a gateway.
func WithDevicePlugins(p device.Plugins) Option {
	return func(_ *appapi.Deps, d *adminapi.Deps) { d.DevicePlugins = p }
}

// WithUpgrades says what the devices of each protocol can do about firmware.
func WithUpgrades(lookup firmware.Lookup) Option {
	return func(d *appapi.Deps, a *adminapi.Deps) { d.Upgrades, a.Upgrades = lookup, lookup }
}

// WithModerator sets the content moderation of texts that a child will meet.
func WithModerator(m func(ctx context.Context, text, language string) (blocked bool, err error)) Option {
	return func(d *appapi.Deps, a *adminapi.Deps) { d.Moderator, a.Moderator = m, m }
}

// WithCredentialSealer sets how the secrets of vendor credentials are sealed,
// which is what the voice pipeline opens them with.
func WithCredentialSealer(seal func(tenantID, credentialID uuid.UUID, secret string) ([]byte, error)) Option {
	return func(_ *appapi.Deps, d *adminapi.Deps) { d.SealSecret = seal }
}

// WithSpeechProvider sets how the recogniser that serves a device is named, so
// that a parent is told where its audio goes. Without it the second check of
// wake words is not offered.
func WithSpeechProvider(of func(ctx context.Context, deviceID uuid.UUID) (id, name string, err error)) Option {
	return func(a *appapi.Deps, _ *adminapi.Deps) { a.SpeechProvider = of }
}

// WithCredentialCheck sets how the console checks a vendor credential before
// it stores it.
func WithCredentialCheck(check func(context.Context, adminapi.CredentialCheck) error) Option {
	return func(_ *appapi.Deps, d *adminapi.Deps) { d.CheckCredential = check }
}

// WithSecrets sets how the stored secrets of services are opened, for sending
// text messages and mail with them.
func WithSecrets(open serviceconf.Opener) Option {
	return func(_ *appapi.Deps, d *adminapi.Deps) { d.OpenSecret = open }
}

// WithProbe sets how the console tests a service and tries a conversation.
func WithProbe(test adminapi.Probe, try adminapi.Try) Option {
	return func(_ *appapi.Deps, d *adminapi.Deps) { d.Probe, d.Try = test, try }
}

// WithPublicVendorAddressesOnly says whether the server refuses vendor
// addresses that are not public; without this option it is taken not to.
func WithPublicVendorAddressesOnly(only bool) Option {
	return func(_ *appapi.Deps, d *adminapi.Deps) { d.PublicAddressesOnly = only }
}

// WithMaxWatch shortens how long a message stream of a device may last; tests
// use it.
func WithMaxWatch(d time.Duration) Option {
	return func(_ *appapi.Deps, a *adminapi.Deps) { a.MaxWatch = d }
}

// WithProvided names optional features that the server can provide.
func WithProvided(features ...string) Option {
	return func(d *appapi.Deps, _ *adminapi.Deps) { d.Provided = append(d.Provided, features...) }
}

// WithVoiceprints sets what manages the voiceprints of families.
func WithVoiceprints(v voiceprint.Service) Option {
	return func(d *appapi.Deps, _ *adminapi.Deps) { d.Voiceprints = v }
}

// WithCloneVendors sets how the secrets of services are opened and how the
// synthesisers that clone voices are, without which no voice is cloned.
func WithCloneVendors(secrets serviceconf.Opener, open core.CloneOpener) Option {
	return func(a *appapi.Deps, d *adminapi.Deps) {
		a.OpenSecret, a.CloneVendors = secrets, open
		d.OpenSecret, d.CloneVendors = secrets, open
	}
}

// WithCallTimeout bounds service calls of devices.
func WithCallTimeout(timeout time.Duration) Option {
	return func(d *appapi.Deps, _ *adminapi.Deps) { d.CallTimeout = timeout }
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
	// The drivers named in the configuration file are the development senders,
	// which serve where nothing is set up in the console.
	sms, err := notify.OpenSMS(context.Background(), inf.Config.SMS.Driver, notify.Config{}, env)
	if err != nil {
		return nil, fmt.Errorf("api: sms.driver: %w", err)
	}
	// Nothing sends mail yet; a driver that cannot be opened must still be told.
	if _, err := notify.OpenMail(context.Background(), inf.Config.Email.Driver, notify.Config{}, env); err != nil {
		return nil, fmt.Errorf("api: email.driver: %w", err)
	}
	appHandler, adminHandler, err := Build(inf, sms, nil, append([]Option{WithDevicePlugins(h.DevicePlugins)}, opts...)...)
	if err != nil {
		return nil, err
	}
	h.Router.Mount(AppPath, appHandler)
	h.Router.Mount(AdminPath, adminHandler)
	if c := inf.Config.Console; c.Enabled {
		console.Mount(h.Router, console.Options{Path: c.Path, Files: console.Embedded(), Origins: storageOrigins(inf.Config)})
	}
	return &role{log: inf.Log, admin: adminHandler}, nil
}

// storageOrigins are where stored files are fetched from, which need not be the
// address the console is opened at.
func storageOrigins(c *config.Config) []string {
	address := c.HTTP.PublicURL
	if c.Blob.Driver == config.BlobS3 {
		address = c.Blob.S3.PublicEndpoint
		if address == "" {
			scheme := "http"
			if c.Blob.S3.UseSSL {
				scheme = "https"
			}
			address = scheme + "://" + c.Blob.S3.Endpoint
		}
	}
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || strings.ContainsAny(u.Host, " ;,'\"") {
		return nil
	}
	return []string{u.Scheme + "://" + u.Host}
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
	// Text messages go through what is set up in the console for the tenant;
	// the options say how its secret is opened, so they are read first.
	sender := &serviceconf.Sender{Store: inf.Store, FallbackSMS: sms,
		Env: notify.Env{NodeID: inf.Config.Node.ID, DataDir: inf.Config.DataDir, Logger: inf.Log.With("component", "notify")}}
	accounts, err = iam.New(iam.Options{Store: inf.Store, KV: inf.KV, SMS: sender, Secret: secret,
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
	app := &appapi.Deps{Infra: inf, IAM: accounts, TSDB: series, Now: now}
	admin := &adminapi.Deps{Infra: inf, IAM: accounts, TSDB: series, Now: now,
		Downlink: downlink.NewClient(inf.Bus, downlink.WithStore(inf.Store))}
	for _, o := range opts {
		o(app, admin)
	}
	upgrades, err := firmware.FromInfra(inf, admin.Upgrades)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("api: %w", err)
	}
	app.Firmware, admin.Firmware, app.Downlink = upgrades, upgrades, admin.Downlink
	sender.Open = admin.OpenSecret
	return appapi.New(a, app), adminServer{adminapi.New(b, admin), series}, accounts, nil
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
