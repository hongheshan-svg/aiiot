// Package firmware is the upgrade management of devices: the library of images,
// the campaigns that roll them out, the record of each device and the download.
// It alone decides who is offered what. It knows no device protocol: a protocol
// adapter says by protocol.Upgrader that its devices can be upgraded, asks for
// an offer and passes it on in its own words. docs/firmware.md describes the
// rules.
//
// Methods need a context bound to the tenant (tenancy.WithTenant), Sweep and
// the download handler excepted.
package firmware

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
)

// Errors that callers may test with errors.Is.
var (
	ErrNotFound         = errors.New("firmware: no such firmware")
	ErrCampaignNotFound = errors.New("firmware: no such campaign")
	// ErrExists: the product has this version of the component for the board.
	ErrExists   = errors.New("firmware: this version exists already")
	ErrTooLarge = errors.New("firmware: the file is too large")
	// ErrState: what was asked does not fit the status.
	ErrState = errors.New("firmware: not possible in this status")
	// ErrUnsupported: the protocol of the product cannot upgrade.
	ErrUnsupported = errors.New("firmware: the protocol of the device cannot upgrade it")
	// ErrBehindGateway: devices behind a gateway are not upgraded.
	ErrBehindGateway = errors.New("firmware: a device behind a gateway cannot be upgraded")
	ErrDisabled      = errors.New("firmware: the device is disabled")
	ErrUnknownDevice = errors.New("firmware: no such device")
	// ErrNothing: there is nothing to upgrade to, or nothing to cancel.
	ErrNothing    = errors.New("firmware: nothing to upgrade")
	ErrInProgress = errors.New("firmware: an upgrade is in progress")
	// ErrNotNewer: the version is not newer and no reinstallation was asked for.
	ErrNotNewer = errors.New("firmware: the version is not newer than the present one")
	// ErrMismatch: the firmware is not for this device.
	ErrMismatch = errors.New("firmware: the firmware does not fit the device")
)

// Invalid is a refused value.
type Invalid struct{ Field, Reason, Detail string }

func (e *Invalid) Error() string { return "firmware: " + e.Field + ": " + e.Detail }

func invalid(field, reason, detail string) error { return &Invalid{field, reason, detail} }

// Reasons of Invalid, those of the API.
const (
	Required   = "required"
	Format     = "invalid_format"
	NotAllowed = "not_allowed"
)

// Support says what the devices of a protocol can do about upgrades.
type Support struct {
	// Push: the platform tells a connected device to upgrade. Otherwise the
	// device asks when it starts.
	Push bool
	// Restart: a connected device can be made to ask at once, with
	// core.FirmwareCheck.
	Restart bool
	// Kinds are the kinds of image the devices install.
	Kinds []string
}

func (s Support) takes(kind string) bool { return slices.Contains(s.Kinds, kind) }

// Lookup returns what the protocol of that name supports, false if it cannot
// upgrade.
type Lookup = func(protocol string) (Support, bool)

// Options configures a Service. Zero fields take the default.
type Options struct {
	// Attempts is how often a device is offered one version before the record
	// fails.
	Attempts int
	// AttemptTimeout fails an offer that brought neither the new version nor a
	// word from the device.
	AttemptTimeout time.Duration
	// PendingTimeout fails an upgrade that the device never came for.
	PendingTimeout time.Duration
	// LinkTTL and DownloadTimeout bound the download link and one download.
	LinkTTL, DownloadTimeout time.Duration
	// MaxDownloads is how many downloads one node serves at a time.
	MaxDownloads int
	MaxSize      int64
	// PublicURL is the base of download links.
	PublicURL string
	// Secret signs download links; nil leaves the node without offers.
	Secret []byte
	// Support is needed to add and to start upgrades.
	Support Lookup
	Now     func() time.Time
	Log     *slog.Logger
}

// Defaults of Options.
const (
	DefaultAttempts        = 3
	DefaultAttemptTimeout  = time.Hour
	DefaultPendingTimeout  = 7 * 24 * time.Hour
	DefaultLinkTTL         = time.Hour
	DefaultDownloadTimeout = 30 * time.Minute
	DefaultMaxDownloads    = 32
	DefaultMaxSize         = 32 << 20
)

// Service is safe for concurrent use. One node has one: it counts the
// downloads it serves.
type Service struct {
	txs atomic.Int64 // transactions of the offers, for the tests
	// loud makes every call take its transaction, for tests.
	loud bool

	store *store.Store
	kv    kv.Store
	// counts limits downloads, also while kv is away.
	counts *kv.Counter
	blob   blob.Store
	o      Options
	key    []byte

	// recheck is how often a running download looks whether it may go on.
	recheck time.Duration

	mu       sync.Mutex
	active   map[string]bool      // records being downloaded
	reserved map[string]time.Time // places promised, until when
}

// New returns a Service. kv and blob may be nil where nothing is offered or
// downloaded.
func New(s *store.Store, k kv.Store, objects blob.Store, o Options) *Service {
	def := func(p *time.Duration, v time.Duration) {
		if *p <= 0 {
			*p = v
		}
	}
	def(&o.AttemptTimeout, DefaultAttemptTimeout)
	def(&o.PendingTimeout, DefaultPendingTimeout)
	def(&o.LinkTTL, DefaultLinkTTL)
	def(&o.DownloadTimeout, DefaultDownloadTimeout)
	if o.Attempts <= 0 {
		o.Attempts = DefaultAttempts
	}
	if o.MaxDownloads <= 0 {
		o.MaxDownloads = DefaultMaxDownloads
	}
	if o.MaxSize <= 0 {
		o.MaxSize = DefaultMaxSize
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	svc := &Service{store: s, kv: k, counts: kv.NewCounter(k), blob: objects, o: o, recheck: 2 * time.Second,
		active: map[string]bool{}, reserved: map[string]time.Time{}}
	if len(o.Secret) > 0 {
		m := hmac.New(sha256.New, o.Secret)
		m.Write([]byte("aiiot-firmware-link-v1"))
		svc.key = m.Sum(nil)
	}
	return svc
}

// FromInfra is New with what the configuration of a node says.
func FromInfra(inf *infra.Infra, support Lookup) (*Service, error) {
	c := inf.Config.Firmware
	o := Options{Attempts: c.Attempts, AttemptTimeout: c.AttemptTimeout, PendingTimeout: c.PendingTimeout,
		LinkTTL: c.LinkTTL, DownloadTimeout: c.DownloadTimeout, MaxDownloads: c.MaxDownloads, MaxSize: c.MaxSize,
		PublicURL: inf.Config.HTTP.PublicURL, Support: support, Log: inf.Log}
	if inf.Config.Security.JWTSecret != "" {
		secret, err := inf.Config.Security.JWTSecretBytes()
		if err != nil {
			return nil, err
		}
		o.Secret = secret
	}
	return New(inf.Store, inf.KV, inf.Blob, o), nil
}

// MaxSize is the largest file the library takes.
func (s *Service) MaxSize() int64 { return s.o.MaxSize }

func (s *Service) now() time.Time { return s.o.Now().UTC().Truncate(time.Microsecond) }

// Versions are dotted integers, compared as the stock firmware does it
// (main/ota.cc): segment by segment, and the longer of two that agree is the
// newer.

func parseVersion(v string) ([]int, bool) {
	if v == "" || len(v) > 31 {
		return nil, false
	}
	var out []int
	for seg := range strings.SplitSeq(v, ".") {
		n, err := strconv.ParseUint(seg, 10, 31)
		if err != nil {
			return nil, false
		}
		out = append(out, int(n))
	}
	return out, true
}

// canonical is the one form a version is stored in: without leading zeros. ""
// and what cannot be read stay as they are.
func canonical(v string) string {
	n, ok := parseVersion(v)
	if !ok {
		return v
	}
	out := make([]string, len(n))
	for i := range n {
		out[i] = strconv.Itoa(n[i])
	}
	return strings.Join(out, ".")
}

// newer reports that a is a newer version than b. It is false when either
// cannot be read.
func newer(a, b string) bool {
	x, okA := parseVersion(a)
	y, okB := parseVersion(b)
	return okA && okB && slices.Compare(x, y) > 0
}

func sameVersion(a, b string) bool {
	x, okA := parseVersion(a)
	y, okB := parseVersion(b)
	return okA && okB && slices.Equal(x, y)
}

// background is ctx without its cancellation, for what must be finished once
// begun, bounded.
func background(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
}

// tx runs a transaction of the offers, and counts it.
func (s *Service) tx(ctx context.Context, fn func(context.Context, *ent.Client) error) error {
	s.txs.Add(1)
	return s.store.WithTx(ctx, fn)
}
