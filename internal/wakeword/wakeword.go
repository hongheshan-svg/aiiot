// Package wakeword holds what the platform knows about wake words: the words of
// products and the models that detect them, what became of wake-ups, and the
// recordings that an owner has agreed to give for training. The voice
// capability and the two APIs use it. docs/wake-word.md describes the design.
//
// Contexts are bound to a tenant, except where a method says otherwise.
package wakeword

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
)

// How sensitive a toy is: the higher, the more easily it wakes, also when it
// should not. A model version carries the thresholds behind the levels.
const (
	Low    = "low"
	Medium = "medium"
	High   = "high"
)

// ValidSensitivity reports whether s is one of the three levels.
func ValidSensitivity(s string) bool { return s == Low || s == Medium || s == High }

// The refusals.
var (
	ErrNoProduct  = errors.New("wakeword: no such product")
	ErrNoVoice    = errors.New("wakeword: the product has no voice capability")
	ErrNoWord     = errors.New("wakeword: no such wake word")
	ErrWordExists = errors.New("wakeword: the product has this wake word")
	ErrNoModel    = errors.New("wakeword: no such model")
	// ErrModelExists: the word has this version for this chip.
	ErrModelExists = errors.New("wakeword: the model version exists")
	// ErrState: the model is not in a state that allows the change.
	ErrState         = errors.New("wakeword: not possible in this state of the model")
	ErrNoFile        = errors.New("wakeword: no file has been uploaded")
	ErrInUse         = errors.New("wakeword: a product uses the model")
	ErrNotSelectable = errors.New("wakeword: not a released model of the product")
	ErrNoSample      = errors.New("wakeword: no such recording")
	// ErrUnavailable: the server has no consent text, so nothing is collected.
	ErrUnavailable = errors.New("wakeword: recordings are not collected on this server")
	// ErrOutdated: the text agreed to is not the current one.
	ErrOutdated = errors.New("wakeword: the consent text has changed")
	// ErrProviderChanged: the provider agreed to is not the one in use.
	ErrProviderChanged = errors.New("wakeword: the speech provider has changed")
)

// Options bounds the collection of recordings.
type Options struct {
	// ConsentVersion names the text that owners agree to. While it is empty
	// nothing can be agreed to and nothing is recorded.
	ConsentVersion string
	// Retention is how long a recording is kept.
	Retention time.Duration
	// CheckConsentVersion names the text with which an owner agrees to the
	// second check. While it is empty none is sent to a recogniser.
	CheckConsentVersion string
	// MaxSamples is how many recordings are kept of one device.
	MaxSamples int
	// SettingsMaxAge is how long what holds for a product is kept and not read
	// again at each wake-up; zero reads every time.
	SettingsMaxAge time.Duration
}

// AssetsTool is the tool of the stock firmware that loads an assets pack, the
// only way there is to send a device a model.
const AssetsTool = "self.assets.set_download_url"

// Defaults of Options.
const (
	DefaultRetention  = 180 * 24 * time.Hour
	DefaultMaxSamples = 200
)

// Service is safe for concurrent use.
type Service struct {
	store   *store.Store
	blob    blob.Store
	sealer  *crypto.Sealer
	trash   blobtrash.Bin
	devices *device.Registry
	opts    Options
	// What is kept for SettingsMaxAge: by product, and the zone by tenant.
	products, zones sync.Map
}

// New builds the service. devices may be nil for one that neither takes consent
// nor changes the settings of devices.
func New(s *store.Store, objects blob.Store, sealer *crypto.Sealer, devices *device.Registry, log *slog.Logger, o Options) *Service {
	if o.Retention <= 0 {
		o.Retention = DefaultRetention
	}
	if o.MaxSamples <= 0 {
		o.MaxSamples = DefaultMaxSamples
	}
	return &Service{store: s, blob: objects, sealer: sealer, devices: devices, opts: o,
		trash: blobtrash.Bin{Store: s, Blob: objects, Log: log}}
}

// Options returns what the service was built with, defaults filled in.
func (s *Service) Options() Options { return s.opts }

// uploadTimeout bounds writing one object; reserveFor is when a reserved key is
// given up, long after.
const (
	uploadTimeout = time.Minute
	reserveFor    = 15 * time.Minute
)

func now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

// empty removes discarded objects at once.
func (s *Service) empty(ctx context.Context, keys ...string) { s.trash.Empty(ctx, keys...) }

// abandon gives up an upload that failed. It may still complete, so only the
// object there is now is removed and its reservation stays: the sweep removes
// whatever is there long after the upload had to be over.
func (s *Service) abandon(ctx context.Context, key string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), uploadTimeout)
	defer cancel()
	_ = s.blob.Delete(ctx, key)
}

func optional(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}
