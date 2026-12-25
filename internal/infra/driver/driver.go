// Package driver holds what the bus, kv and blob packages share: the
// environment handed to driver factories and the registry behind their
// Register and Open functions.
package driver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
)

// ErrNotImplemented is returned by drivers that are only placeholders so far.
var ErrNotImplemented = errors.New("not implemented")

// Env carries process-level facts a driver may need besides its own config.
type Env struct {
	// NodeID identifies this process, for example as a connection name.
	NodeID string
	// DataDir is the root for files the process keeps locally.
	DataDir string
	// Logger is never nil when the driver is opened through a Registry.
	Logger *slog.Logger
	// PublicURL is the base URL under which devices reach aiiotd over HTTP.
	PublicURL string
	// SigningKey is a 32-byte HMAC key reserved for signed URLs. Never log it.
	SigningKey []byte
}

// Factory opens a driver of type T from its config section C.
type Factory[C, T any] func(ctx context.Context, cfg C, env Env) (T, error)

// Registry maps driver names to factories. It is safe for concurrent use.
type Registry[C, T any] struct {
	kind string
	mu   sync.RWMutex
	m    map[string]Factory[C, T]
}

// NewRegistry returns an empty registry; kind ("bus") prefixes its messages.
func NewRegistry[C, T any](kind string) *Registry[C, T] {
	return &Registry[C, T]{kind: kind, m: map[string]Factory[C, T]{}}
}

// Register adds a driver. It panics on an empty name, a nil factory or a
// duplicate, all of which are programming errors.
func (r *Registry[C, T]) Register(name string, f Factory[C, T]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if name == "" || f == nil {
		panic(r.kind + ": Register needs a driver name and a factory")
	}
	if _, dup := r.m[name]; dup {
		panic(fmt.Sprintf("%s: driver %q registered twice", r.kind, name))
	}
	r.m[name] = f
}

// Open runs the factory registered under name.
func (r *Registry[C, T]) Open(ctx context.Context, name string, cfg C, env Env) (T, error) {
	var zero T
	r.mu.RLock()
	f, ok := r.m[name]
	known := slices.Sorted(maps.Keys(r.m))
	r.mu.RUnlock()
	if !ok {
		list := "none"
		if len(known) > 0 {
			list = strings.Join(known, ", ")
		}
		return zero, fmt.Errorf("%s: unknown driver %q (registered: %s)", r.kind, name, list)
	}
	if env.Logger == nil {
		env.Logger = slog.New(slog.DiscardHandler)
	}
	v, err := f(ctx, cfg, env)
	if err != nil {
		return zero, fmt.Errorf("%s driver %q: %w", r.kind, name, err)
	}
	return v, nil
}
