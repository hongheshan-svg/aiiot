// Package voiceclone makes voices of recordings of app users: it takes the
// recording, has the speech vendor learn it, keeps track of the vendor's
// speaker slots and has the vendor forget what is deleted.
//
// The request of the app only stores the recording and claims a slot. What
// takes long is done by Run, in the worker, on every node: each voice and each
// slot is taken under a lease, and everything is written with conditions, so
// that a node that dies is stood in for and a voice deleted meanwhile stays
// deleted.
//
// Nothing about a person outlives the deletion of their voice here: the
// recording and the sample are discarded in the same transaction. What the
// vendor still has to delete is in a VoiceSlot, which names only the vendor's
// speaker id.
package voiceclone

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/text/language"

	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
)

// The refusals of Create.
var (
	// ErrLimit: the account has as many cloned voices as it may.
	ErrLimit = errors.New("voiceclone: the account has its number of voices")
	// ErrUnavailable: no voice can be made now, for lack of a vendor or a slot.
	ErrUnavailable = errors.New("voiceclone: no voice can be made now")
	// ErrLanguage: the vendor cannot clone a voice speaking the language.
	ErrLanguage = errors.New("voiceclone: the vendor cannot clone voices in this language")
)

// Options of a Service. The zero values are filled in.
type Options struct {
	// Retention is how long a recording is kept at most.
	Retention time.Duration
	// Quarantine is how long a released slot waits before it is claimed again,
	// so that no conversation that still has the old settings speaks with the
	// voice of somebody else.
	Quarantine time.Duration
	// GiveUp is how long the making of a voice may take.
	GiveUp time.Duration
	// Poll is how long after asking the vendor it is asked again, Retry how
	// long after a failed call. Lease is how long a node has a voice or a slot
	// to itself; every call of the vendor must end well within it.
	Poll, Retry, Lease time.Duration
	Now                func() time.Time
	Log                *slog.Logger
	// Metrics, if set, gets the counters.
	Metrics prometheus.Registerer
}

// Service is safe for concurrent use.
type Service struct {
	store   *store.Store
	trash   blobtrash.Bin
	secrets serviceconf.Opener
	vendor  core.CloneOpener
	o       Options

	made, releaseFailed *prometheus.CounterVec

	mu     sync.Mutex
	opened map[uuid.UUID]openedProvider
}

type openedProvider struct {
	fingerprint string
	provider    core.CloneVendor
}

// New returns a Service. trash names the store and the object store.
func New(trash blobtrash.Bin, secrets serviceconf.Opener, open core.CloneOpener, o Options) (*Service, error) {
	def := func(d *time.Duration, v time.Duration) {
		if *d == 0 {
			*d = v
		}
	}
	def(&o.Retention, 7*24*time.Hour)
	def(&o.GiveUp, 24*time.Hour)
	def(&o.Poll, 3*time.Second)
	def(&o.Retry, 30*time.Second)
	def(&o.Lease, 2*time.Minute)
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	s := &Service{store: trash.Store, trash: trash, secrets: secrets, vendor: open, o: o, opened: map[uuid.UUID]openedProvider{},
		made: prometheus.NewCounterVec(prometheus.CounterOpts{Namespace: "aiiot", Subsystem: "voice_clone", Name: "finished_total",
			Help: "Cloned voices that left training, by vendor and outcome."}, []string{"provider", "outcome"}),
		releaseFailed: prometheus.NewCounterVec(prometheus.CounterOpts{Namespace: "aiiot", Subsystem: "voice_clone",
			Name: "release_failures_total", Help: "Failed attempts to have a vendor delete a voice."}, []string{"provider"}),
	}
	if o.Metrics != nil {
		for _, c := range []prometheus.Collector{s.made, s.releaseFailed} {
			if err := o.Metrics.Register(c); err != nil {
				return nil, fmt.Errorf("voiceclone: metrics: %w", err)
			}
		}
	}
	return s, nil
}

func (s *Service) now() time.Time { return s.o.Now().UTC().Truncate(time.Microsecond) }

// open returns the vendor of a set-up, which is shared until the set-up
// changes; nil for one that does not clone voices.
func (s *Service) open(ctx context.Context, r *ent.ProviderCredential) (core.CloneVendor, error) {
	raw, err := json.Marshal(r.Config)
	if err != nil {
		return nil, fmt.Errorf("voiceclone: settings: %w", err)
	}
	print := r.Provider + "\n" + string(raw) + "\n" + string(r.Secret)
	s.mu.Lock()
	defer s.mu.Unlock()
	if o, ok := s.opened[r.ID]; ok && o.fingerprint == print {
		return o.provider, nil
	}
	secret, err := s.secrets(r)
	if err != nil {
		return nil, fmt.Errorf("voiceclone: secret: %w", err)
	}
	p, err := s.vendor(ctx, r.Provider, raw, secret)
	if err != nil {
		return nil, fmt.Errorf("voiceclone: %w", err)
	}
	s.opened[r.ID] = openedProvider{print, p}
	return p, nil
}

type vendor struct {
	row    *ent.ProviderCredential
	cloner core.CloneVendor
}

// vendors lists the set-ups that apply to the tenant of ctx and can clone.
func (s *Service) vendors(ctx context.Context) ([]vendor, error) {
	sets, err := serviceconf.Load(ctx, s.store, service.TTS)
	if err != nil {
		return nil, err
	}
	var out []vendor
	for _, r := range sets[service.TTS].Rows {
		p, err := s.open(ctx, r)
		if err != nil {
			s.o.Log.Warn("cannot open a speech synthesis set-up", "credential_id", r.ID, "error", err)
			continue
		}
		if p != nil {
			out = append(out, vendor{r, p})
		}
	}
	return out, nil
}

// Available reports whether the tenant of ctx has a vendor that clones voices.
func (s *Service) Available(ctx context.Context) (bool, error) {
	v, err := s.vendors(ctx)
	return len(v) > 0, err
}

// choose picks the set-up for a recording in a language: one named for the
// language, then the default one, then the oldest.
func choose(all []vendor, tag string) (vendor, error) {
	if len(all) == 0 {
		return vendor{}, ErrUnavailable
	}
	all = slices.DeleteFunc(slices.Clone(all), func(v vendor) bool { return !v.cloner.CloneLanguage(tag) })
	if len(all) == 0 {
		return vendor{}, ErrLanguage
	}
	score := func(v vendor) int {
		n := 0
		for _, l := range v.row.Languages {
			if base(l) == base(tag) {
				n = 2
			}
		}
		if v.row.IsDefault {
			n++
		}
		return n
	}
	best := all[0]
	for _, v := range all[1:] {
		if score(v) > score(best) {
			best = v
		}
	}
	return best, nil
}

func base(tag string) string {
	b, _ := language.Make(tag).Base()
	return b.String()
}

// credentialFor finds the set-up that made a voice, if the tenant may still use
// it: its own, or the platform's.
func (s *Service) credentialFor(ctx context.Context, id uuid.UUID, tenant uuid.UUID) (*ent.ProviderCredential, error) {
	ctx = tenancy.Bypass(ctx, tenancy.ServiceDefaults)
	r, err := s.store.Client(ctx).ProviderCredential.Query().Where(providercredential.ID(id),
		providercredential.Or(providercredential.TenantIDIsNil(), providercredential.TenantID(tenant))).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return r, err
}

// compact is an id without its dashes, as vendors like a speaker id.
func compact(s string) string { return strings.ReplaceAll(s, "-", "") }
