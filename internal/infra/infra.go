// Package infra assembles the infrastructure a process runs on. Business code
// depends on the interfaces in its subpackages, never on a driver package.
package infra

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
)

// Infra is the opened infrastructure. Open sets every field; tests may build
// one by hand and leave out the parts they do not use.
type Infra struct {
	Config *config.Config
	Log    *slog.Logger
	Store  *store.Store
	Bus    bus.Bus
	KV     kv.Store
	Blob   blob.Store
	TSDB   tsdb.Store
	Sealer *crypto.Sealer

	leaving  atomic.Bool
	warnings []func() string
}

// AddWarning registers something that is wrong without making the node unfit:
// f returns it, or nothing. Call it before the node serves.
func (i *Infra) AddWarning(f func() string) { i.warnings = append(i.warnings, f) }

// Warnings returns what is registered and wrong now.
func (i *Infra) Warnings() []string {
	var out []string
	for _, f := range i.warnings {
		if w := f(); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// Leave makes Ready fail from now on: the node is shutting down.
func (i *Infra) Leave() { i.leaving.Store(true) }

// openers are the constructors Open uses, replaceable in tests.
type openers struct {
	store func(context.Context, config.Store, driver.Env) (*store.Store, error)
	bus   func(context.Context, config.Bus, bus.Env) (bus.Bus, error)
	kv    func(context.Context, config.KV, kv.Env) (kv.Store, error)
	blob  func(context.Context, config.Blob, blob.Env) (blob.Store, error)
	tsdb  func(context.Context, config.TSDB, tsdb.Env) (tsdb.Store, error)
}

// Open opens every part in order: sealer, store, bus, kv, blob, tsdb. When one fails
// it closes those already open. cfg must have been through Load and Prepare.
func Open(ctx context.Context, cfg *config.Config) (*Infra, error) {
	return open(ctx, cfg, openers{store: store.Open, bus: bus.Open, kv: kv.Open, blob: blob.Open, tsdb: tsdb.Open})
}

const blobSigningLabel = "aiiot/blob-signed-url/v1"

func open(ctx context.Context, cfg *config.Config, o openers) (_ *Infra, err error) {
	inf := &Infra{Config: cfg}
	defer func() {
		if err != nil {
			err = errors.Join(err, inf.Close())
		}
	}()

	if inf.Log, err = NewLogger(cfg.Log, os.Stderr); err != nil {
		return nil, fmt.Errorf("infra: open logger: %w", err)
	}
	inf.Log = inf.Log.With("node", cfg.Node.ID)
	if cfg.Node.Region != "" {
		inf.Log = inf.Log.With("region", cfg.Node.Region)
	}

	master, err := cfg.Security.MasterKeyBytes()
	if err != nil {
		return nil, fmt.Errorf("infra: open sealer: %w", err)
	}
	if inf.Sealer, err = crypto.NewSealer(master); err != nil {
		return nil, fmt.Errorf("infra: open sealer: %w", err)
	}
	jwt, err := cfg.Security.JWTSecretBytes()
	if err != nil {
		return nil, fmt.Errorf("infra: %w", err)
	}
	signingKey, err := crypto.DeriveKey(jwt, blobSigningLabel)
	if err != nil {
		return nil, fmt.Errorf("infra: derive signing key: %w", err)
	}
	env := func(component string) driver.Env {
		return driver.Env{
			NodeID:     cfg.Node.ID,
			DataDir:    cfg.DataDir,
			Logger:     inf.Log.With("component", component),
			PublicURL:  cfg.HTTP.PublicURL,
			SigningKey: signingKey,
		}
	}

	if inf.Store, err = o.store(ctx, cfg.Store, env("store")); err != nil {
		return nil, fmt.Errorf("infra: open store: %w", err)
	}
	if inf.Bus, err = o.bus(ctx, cfg.Bus, env("bus")); err != nil {
		return nil, fmt.Errorf("infra: open bus: %w", err)
	}
	if inf.KV, err = o.kv(ctx, cfg.KV, env("kv")); err != nil {
		return nil, fmt.Errorf("infra: open kv: %w", err)
	}
	if inf.Blob, err = o.blob(ctx, cfg.Blob, env("blob")); err != nil {
		return nil, fmt.Errorf("infra: open blob: %w", err)
	}
	if inf.TSDB, err = o.tsdb(ctx, cfg.TSDB, tsdb.Env{Env: env("tsdb"), Store: inf.Store}); err != nil {
		return nil, fmt.Errorf("infra: open tsdb: %w", err)
	}
	return inf, nil
}

type component struct {
	name  string
	ping  func(context.Context) error
	close func() error
}

// components lists the parts that are present, in opening order.
func (i *Infra) components() []component {
	var cs []component
	if i.Store != nil {
		cs = append(cs, component{"store", i.Store.Ping, i.Store.Close})
	}
	if i.Bus != nil {
		cs = append(cs, component{"bus", i.Bus.Ping, i.Bus.Close})
	}
	if i.KV != nil {
		cs = append(cs, component{"kv", i.KV.Ping, i.KV.Close})
	}
	if i.Blob != nil {
		cs = append(cs, component{"blob", i.Blob.Ping, i.Blob.Close})
	}
	if i.TSDB != nil {
		cs = append(cs, component{"tsdb", i.TSDB.Ping, i.TSDB.Close})
	}
	return cs
}

// Close closes all parts in reverse opening order and joins their errors.
func (i *Infra) Close() error {
	var errs []error
	for _, c := range slices.Backward(i.components()) {
		if err := c.close(); err != nil {
			errs = append(errs, fmt.Errorf("infra: close %s: %w", c.name, err))
		}
	}
	return errors.Join(errs...)
}

// ReadyError maps the name of each failing component to its error.
type ReadyError struct{ Failures map[string]error }

// Components returns the failing component names, sorted.
func (e *ReadyError) Components() []string { return slices.Sorted(maps.Keys(e.Failures)) }

func (e *ReadyError) Error() string {
	parts := make([]string, 0, len(e.Failures))
	for _, name := range e.Components() {
		parts = append(parts, name+": "+e.Failures[name].Error())
	}
	return "infra: not ready: " + strings.Join(parts, "; ")
}

// Unwrap exposes the component errors to errors.Is and errors.As.
func (e *ReadyError) Unwrap() []error { return slices.Collect(maps.Values(e.Failures)) }

// Ready pings all parts concurrently and returns a *ReadyError when any fails
// or does not answer before ctx ends.
func (i *Infra) Ready(ctx context.Context) error {
	if i.leaving.Load() {
		return &ReadyError{Failures: map[string]error{"shutdown": errors.New("the node is shutting down")}}
	}
	type result struct {
		name string
		err  error
	}
	cs := i.components()
	results := make(chan result, len(cs)) // buffered: late pings must not leak
	pending := make(map[string]bool, len(cs))
	for _, c := range cs {
		pending[c.name] = true
		go func() { results <- result{c.name, c.ping(ctx)} }()
	}
	failures := map[string]error{}
	for len(pending) > 0 {
		select {
		case r := <-results:
			delete(pending, r.name)
			if r.err != nil {
				failures[r.name] = r.err
			}
		case <-ctx.Done():
			for name := range pending {
				failures[name] = ctx.Err()
			}
			clear(pending)
		}
	}
	if len(failures) > 0 {
		return &ReadyError{Failures: failures}
	}
	return nil
}

// OpenBlob opens only the object store, as Open does, for an operator command
// that stores files beside a running server.
func OpenBlob(ctx context.Context, cfg *config.Config, log *slog.Logger) (blob.Store, error) {
	jwt, err := cfg.Security.JWTSecretBytes()
	if err != nil {
		return nil, fmt.Errorf("infra: %w", err)
	}
	signingKey, err := crypto.DeriveKey(jwt, blobSigningLabel)
	if err != nil {
		return nil, fmt.Errorf("infra: derive signing key: %w", err)
	}
	return blob.Open(ctx, cfg.Blob, driver.Env{NodeID: cfg.Node.ID, DataDir: cfg.DataDir, Logger: log,
		PublicURL: cfg.HTTP.PublicURL, SigningKey: signingKey})
}
