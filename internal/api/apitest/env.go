package apitest

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/hongheshan-svg/aiiot/internal/api/appapi"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api"
	"github.com/hongheshan-svg/aiiot/internal/api/adminapi"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/device/devicetest"
	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/httpserver"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	"github.com/hongheshan-svg/aiiot/internal/infra/notify"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/product"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
	// The API reads time series through the driver that the configuration names.
	_ "github.com/hongheshan-svg/aiiot/internal/infra/tsdb/storetsdb"
	"github.com/hongheshan-svg/aiiot/internal/voiceprint"
)

// Clock is the time of a test server.
type Clock struct {
	mu     sync.Mutex
	offset time.Duration
}

// newClock starts just after the next midnight UTC, which is the start of
// every rate-limit window: a test that runs across a real boundary would
// otherwise get a fresh window half way.
func newClock() *Clock {
	now := time.Now()
	day := 24 * time.Hour
	return &Clock{offset: now.Truncate(day).Add(day + time.Second).Sub(now)}
}

// Now is the current time of the clock.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Add(c.offset)
}

// Advance moves the clock, and with it the expiry of what is in the key-value
// store.
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.offset += d
}

// KV is a key-value store that expires by the test's clock and can be broken.
type KV struct {
	kv.Store
	clock *Clock

	mu      sync.Mutex
	expires map[string]time.Time
	// broken fails every call.
	broken bool
	hold   *Hold
}

// Hold stops the next request that claims an idempotency key, until released.
type Hold struct {
	reached, release chan struct{}
}

// Hold arms one.
func (s *KV) Hold() *Hold {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hold = &Hold{reached: make(chan struct{}), release: make(chan struct{})}
	return s.hold
}

// Wait returns once a request is held.
func (h *Hold) Wait() { <-h.reached }

// Release lets it go on.
func (h *Hold) Release() { close(h.release) }

// Break makes every call fail, or stop failing.
func (s *KV) Break(broken bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.broken = broken
}

var errBroken = fmt.Errorf("the key-value store is broken: %w", kv.ErrUnavailable)

func (s *KV) before(ctx context.Context, keys ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.broken {
		return errBroken
	}
	for _, k := range keys {
		if at, ok := s.expires[k]; ok && !s.clock.Now().Before(at) {
			delete(s.expires, k)
			if err := s.Store.Delete(ctx, k); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *KV) after(key string, ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ttl > 0 {
		s.expires[key] = s.clock.Now().Add(ttl)
	}
}

func (s *KV) Get(ctx context.Context, key string) ([]byte, error) {
	if err := s.before(ctx, key); err != nil {
		return nil, err
	}
	return s.Store.Get(ctx, key)
}

func (s *KV) Set(ctx context.Context, key string, val []byte, ttl time.Duration) error {
	if err := s.before(ctx, key); err != nil {
		return err
	}
	s.after(key, ttl)
	return s.Store.Set(ctx, key, val, 0)
}

func (s *KV) SetNX(ctx context.Context, key string, val []byte, ttl time.Duration) (bool, error) {
	if err := s.before(ctx, key); err != nil {
		return false, err
	}
	ok, err := s.Store.SetNX(ctx, key, val, 0)
	if ok {
		s.after(key, ttl)
		s.mu.Lock()
		h := s.hold
		if h != nil && strings.HasPrefix(key, "api:idempotency:") {
			s.hold = nil
		} else {
			h = nil
		}
		s.mu.Unlock()
		if h != nil {
			close(h.reached)
			<-h.release
		}
	}
	return ok, err
}

func (s *KV) Delete(ctx context.Context, keys ...string) error {
	if err := s.before(ctx, keys...); err != nil {
		return err
	}
	return s.Store.Delete(ctx, keys...)
}

func (s *KV) Incr(ctx context.Context, key string, delta int64, ttl time.Duration) (int64, error) {
	if err := s.before(ctx, key); err != nil {
		return 0, err
	}
	n, err := s.Store.Incr(ctx, key, delta, 0)
	if err == nil && n == delta {
		s.after(key, ttl)
	}
	return n, err
}

func (s *KV) CompareAndDelete(ctx context.Context, key string, expect []byte) (bool, error) {
	if err := s.before(ctx, key); err != nil {
		return false, err
	}
	return s.Store.CompareAndDelete(ctx, key, expect)
}

// SMS records what would have been sent.
type SMS struct {
	mu   sync.Mutex
	sent []notify.Code
	fail bool
}

// Fail makes sending fail, or stop failing.
func (s *SMS) Fail(fail bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = fail
}

// SendCode implements notify.SMS.
func (s *SMS) SendCode(_ context.Context, m notify.Code) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, m)
	if s.fail {
		// A provider may quote the message in its error.
		return fmt.Errorf("provider refused %q", m.Text)
	}
	return nil
}

// Sent lists the messages so far.
func (s *SMS) Sent() []notify.Code {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]notify.Code(nil), s.sent...)
}

type logBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// Env is a node with the api role on a given database. When the test ends, it
// fails it if a password, code or token of the test reached the log or the
// audit log.
type Env struct {
	t     testing.TB
	Store *store.Store
	KV    *KV
	SMS   *SMS
	Clock *Clock
	// IAM shares the database, to set up accounts. Accounts is the service of
	// the two routers.
	IAM, Accounts *iam.Service
	Handler       http.Handler
	// App and Admin are the two routers, for their Routes.
	App, Admin api.Server

	// Bus carries what the two APIs send to devices; Blob holds uploads and recordings.
	Bus  *infratest.Bus
	Blob *infratest.Blob
	// Sealer is the node's, to open what the APIs have sealed.
	Sealer *crypto.Sealer

	log     logBuffer
	mu      sync.Mutex
	secrets map[string]bool
	codes   map[string]bool
}

// upgrades is what the protocols of the tests can do about firmware.
func upgrades(protocol string) (firmware.Support, bool) {
	switch protocol {
	case "xiaozhi":
		return firmware.Support{Restart: true, Kinds: []string{firmware.KindESP, firmware.KindBinary}}, true
	case "dtu":
		return firmware.Support{Push: true, Kinds: []string{firmware.KindESP, firmware.KindBinary}}, true
	}
	return firmware.Support{}, false
}

// Options changes what New builds.
type Options struct {
	// NoSMS leaves the node without a way to send codes.
	NoSMS          bool
	TrustedProxies []string
	// Provided are the optional features the server can provide.
	Provided []string
	// CallTimeout bounds service calls of devices.
	CallTimeout time.Duration
	// MaxWatch bounds the message streams of devices.
	MaxWatch time.Duration
	// DevicePlugins makes what checks what is entered about devices; nil accepts
	// everything, for tests that are about something else. product.NewPlugins
	// is what a server has.
	DevicePlugins func(product.Checker) device.Plugins
	// SealCredential makes what seals the secrets of vendor credentials; nil
	// leaves the server without. The capability that does it for a server is
	// not for this package to import, so tests pass it in.
	SealCredential func(*crypto.Sealer) func(tenantID, credentialID uuid.UUID, secret string) ([]byte, error)
	// CheckCredential checks vendor credentials; nil leaves the server without.
	CheckCredential func(context.Context, adminapi.CredentialCheck) error
	// OpenSecret makes what opens the sealed secrets, and Probe and Try test
	// services; nil leaves the server without, as above.
	OpenSecret func(*crypto.Sealer) serviceconf.Opener
	// CloneVendors opens the synthesisers that clone voices; with OpenSecret.
	CloneVendors core.CloneOpener
	Probe        adminapi.Probe
	Try          adminapi.Try
	// PrivateVendorAddresses is a server that lets vendor calls reach addresses
	// that are not public, which is not the default.
	PrivateVendorAddresses bool
	// WakeConsent is the version of the text for recording wake words; empty,
	// as by default, offers no consent.
	WakeConsent string
	// WakeCheckConsent is that for the second check.
	WakeCheckConsent string
	// SpeechProvider names the recogniser that serves a device, as the voice
	// capability would; nil leaves the server without.
	SpeechProvider func(ctx context.Context, deviceID uuid.UUID) (id, name string, err error)
	// Voiceprints makes what manages those of families, as the voice capability
	// does for a server; nil leaves the server without.
	Voiceprints func(*infra.Infra) voiceprint.Service
}

// Refused is a word that the content moderation of an Env refuses.
const Refused = "forbidden-word"

// New builds an Env.
func New(t testing.TB, s *store.Store, o Options) *Env {
	t.Helper()
	e := &Env{t: t, Store: s, SMS: &SMS{}, Clock: newClock(), secrets: map[string]bool{}, codes: map[string]bool{}}
	e.KV = &KV{Store: infratest.NewKV(), clock: e.Clock, expires: map[string]time.Time{}}
	log := slog.New(slog.NewTextHandler(&e.log, &slog.HandlerOptions{Level: slog.LevelDebug}))

	key := base64.StdEncoding.EncodeToString(uuidBytes(2))
	cfg, err := config.Load("", config.WithEnviron([]string{
		"AIIOT_SECURITY__JWT_SECRET=" + key, "AIIOT_SECURITY__MASTER_KEY=" + key, "AIIOT_DATA_DIR=" + t.TempDir(),
		"AIIOT_API__TRUSTED_PROXIES=" + strings.Join(o.TrustedProxies, ","),
		"AIIOT_VOICE__WAKE_CONSENT_VERSION=" + o.WakeConsent,
		"AIIOT_VOICE__WAKE_CHECK_CONSENT_VERSION=" + o.WakeCheckConsent,
	}))
	require.NoError(t, err)
	master, err := cfg.Security.MasterKeyBytes()
	require.NoError(t, err)
	sealer, err := crypto.NewSealer(master)
	require.NoError(t, err)
	e.Bus, e.Blob = infratest.NewBus(), infratest.NewBlob("https://files.example.com")
	t.Cleanup(func() { _ = e.Bus.Close() })
	inf := &infra.Infra{Config: cfg, Log: log, Store: s, KV: e.KV, Sealer: sealer, Bus: e.Bus, Blob: e.Blob}

	var sender notify.SMS
	if !o.NoSMS {
		sender = e.SMS
	}
	plugins := device.Plugins(devicetest.Permissive{})
	if o.DevicePlugins != nil {
		plugins = o.DevicePlugins(product.Checker{Config: cfg, Store: s, Log: log})
	}
	var seal func(tenantID, credentialID uuid.UUID, secret string) ([]byte, error)
	if o.SealCredential != nil {
		seal = o.SealCredential(sealer)
	}
	var open serviceconf.Opener
	if o.OpenSecret != nil {
		open = o.OpenSecret(sealer)
	}
	e.Sealer = sealer
	var prints voiceprint.Service
	if o.Voiceprints != nil {
		prints = o.Voiceprints(inf)
	}
	cloning := func(*appapi.Deps, *adminapi.Deps) {}
	if open != nil && o.CloneVendors != nil {
		cloning = api.WithCloneVendors(open, o.CloneVendors)
	}
	app, admin, accounts, err := api.BuildWithAccounts(inf, sender, e.Clock.Now, api.WithDevicePlugins(plugins),
		api.WithVoiceprints(prints),
		api.WithCredentialSealer(seal), api.WithCredentialCheck(o.CheckCredential),
		api.WithSecrets(open), cloning, api.WithProbe(o.Probe, o.Try),
		api.WithSpeechProvider(o.SpeechProvider), api.WithProvided(o.Provided...), api.WithUpgrades(upgrades), api.WithCallTimeout(o.CallTimeout), api.WithMaxWatch(o.MaxWatch),
		api.WithPublicVendorAddressesOnly(!o.PrivateVendorAddresses),
		api.WithModerator(func(_ context.Context, text, _ string) (bool, error) {
			return strings.Contains(text, Refused), nil
		}))
	require.NoError(t, err)
	e.App, e.Admin, e.Accounts = app, admin, accounts
	srv, err := httpserver.New(inf)
	require.NoError(t, err)
	srv.Router().Mount(api.AppPath, app)
	srv.Router().Mount(api.AdminPath, admin)
	e.Handler = srv.Router()

	secret, err := cfg.Security.JWTSecretBytes()
	require.NoError(t, err)
	e.IAM, err = iam.New(iam.Options{Store: s, KV: e.KV, Secret: secret, Now: e.Clock.Now})
	require.NoError(t, err)

	t.Cleanup(e.checkSecrets)
	return e
}

// uuidBytes makes n random ids' worth of bytes: a fresh secret per server.
func uuidBytes(n int) []byte {
	var b []byte
	for range n {
		id := uuid.New()
		b = append(b, id[:]...)
	}
	return b
}

// Log is everything logged so far.
func (e *Env) Log() string { return e.log.String() }

// Secret remembers a value that must appear in no log.
func (e *Env) Secret(values ...string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, v := range values {
		if len(v) >= 8 {
			e.secrets[v] = true
		}
	}
}

func (e *Env) checkSecrets() {
	logged := e.log.String()
	// The audit log, over all tenants. A test that closed the database has
	// none to read.
	all := tenancy.Bypass(context.Background(), tenancy.Background)
	if e.Store.Ping(all) == nil {
		rows, err := e.Store.Client(all).AuditLog.Query().All(all)
		require.NoError(e.t, err)
		for _, r := range rows {
			b, err := json.Marshal(r)
			require.NoError(e.t, err)
			logged += "\n" + string(b)
		}
	}
	for _, m := range e.SMS.Sent() {
		e.codes[m.Code] = true
		require.NotContains(e.t, logged, m.Text, "a message with a code reached a log")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for s := range e.secrets {
		require.NotContains(e.t, logged, s, "a password or token reached a log")
	}
	for code := range e.codes {
		// As a word of its own: six digits also occur inside ids and times.
		re := regexp.MustCompile(`(^|[^0-9A-Za-z.-])` + regexp.QuoteMeta(code) + `($|[^0-9A-Za-z.-])`)
		require.False(e.t, re.MatchString(logged), "a verification code reached a log")
	}
}

// Response is what a request got.
type Response struct {
	Status int
	Header http.Header
	Raw    []byte
	// JSON is the body decoded, nil without one.
	JSON map[string]any
}

// Code is the code of a problem document, or "".
func (r Response) Code() string { return r.String("code") }

// String returns a member of the body, or "".
func (r Response) String(key string) string {
	s, _ := r.JSON[key].(string)
	return s
}

// Object returns a member that is an object.
func (r Response) Object(key string) map[string]any {
	m, _ := r.JSON[key].(map[string]any)
	return m
}

// Fields lists the refused fields of a problem as "field:code".
func (r Response) Fields() []string {
	var out []string
	list, _ := r.JSON["errors"].([]any)
	for _, v := range list {
		m := v.(map[string]any)
		out = append(out, fmt.Sprintf("%s:%s", m["field"], m["code"]))
	}
	return out
}

// Request is one call to make.
type Request struct {
	Method, Path string // Path is the whole path, such as /api/app/v1/me
	// Body is sent as JSON; a string or []byte as it is.
	Body   any
	Header map[string]string
	From   string // peer address, host:port
	// Unchecked skips the comparison with the contract, for what is missing.
	Unchecked bool
}

// Do makes a request and compares the answer with the contract.
func (e *Env) Do(q Request) Response {
	e.t.Helper()
	var body io.Reader
	switch v := q.Body.(type) {
	case nil:
	case string:
		body = strings.NewReader(v)
		e.rememberJSON([]byte(v))
	case []byte:
		body = bytes.NewReader(v)
		e.rememberJSON(v)
	default:
		b, err := json.Marshal(v)
		require.NoError(e.t, err)
		body = bytes.NewReader(b)
		e.rememberJSON(b)
	}
	req := httptest.NewRequest(q.Method, q.Path, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range q.Header {
		if v == "" {
			req.Header.Del(k)
			continue
		}
		req.Header.Set(k, v)
	}
	if token, ok := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer "); ok {
		e.Secret(token)
	}
	if q.From != "" {
		req.RemoteAddr = q.From
	}
	w := httptest.NewRecorder()
	e.Handler.ServeHTTP(w, req)
	out := Response{Status: w.Code, Header: w.Header(), Raw: w.Body.Bytes()}
	if len(out.Raw) > 0 {
		e.rememberJSON(out.Raw)
		_ = json.Unmarshal(out.Raw, &out.JSON)
	}
	for _, load := range []func() (*Contract, error){App, Admin} {
		c, err := load()
		require.NoError(e.t, err)
		if path, ok := strings.CutPrefix(req.URL.Path, c.Base); ok && !q.Unchecked {
			c.Check(e.t, q.Method, path, out.Status, out.Header, out.Raw)
		}
	}
	return out
}

func (e *Env) rememberJSON(b []byte) {
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return
	}
	for _, k := range []string{"password", "old_password", "new_password", "access_token", "refresh_token"} {
		if s, ok := m[k].(string); ok {
			e.Secret(s)
		}
	}
}
