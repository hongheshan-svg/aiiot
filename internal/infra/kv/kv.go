// Package kv is the key-value contract used for sessions, counters, short-lived
// state and locks.
//
// It offers point lookups only, on purpose: there is no scan, list or key
// pattern, and none should be added. Anything that has to be listed or counted,
// such as online devices, belongs in the database.
package kv

import (
	"context"
	"errors"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

// Errors that callers may test with errors.Is.
var (
	// ErrNotFound reports a missing or expired key.
	ErrNotFound = errors.New("kv: not found")
	// ErrNotInteger is returned by Incr when the value is not a decimal int64
	// or the result would overflow.
	ErrNotInteger = errors.New("kv: value is not an integer or out of range")
	// ErrInvalidTTL reports a negative TTL, or a zero one where a TTL is
	// mandatory.
	ErrInvalidTTL = errors.New("kv: invalid ttl")
	// ErrUnavailable reports that the store could not be reached, or could not
	// serve. Drivers over a network wrap such failures in it.
	ErrUnavailable = errors.New("kv: unavailable")
)

// Store is implemented by every kv driver and is safe for concurrent use. Each
// method is atomic, except that Delete is only atomic per key.
//
// TTLs have millisecond resolution; a shorter positive one is rounded up. Zero
// means no expiry and a negative one is rejected with ErrInvalidTTL. Callers
// may reuse slices after a call, and own the slices they get back.
type Store interface {
	// Get returns ErrNotFound when the key does not exist.
	Get(ctx context.Context, key string) ([]byte, error)
	// Set replaces both the value and the TTL.
	Set(ctx context.Context, key string, val []byte, ttl time.Duration) error
	// SetNX sets the key only if it does not exist and reports whether it did.
	SetNX(ctx context.Context, key string, val []byte, ttl time.Duration) (bool, error)
	// Delete removes keys; missing ones are not an error.
	Delete(ctx context.Context, keys ...string) error
	// Expire replaces the TTL and reports whether the key exists. Zero removes
	// the expiry (it does not delete the key, unlike the EXPIRE command).
	Expire(ctx context.Context, key string, ttl time.Duration) (bool, error)
	// Incr adds delta to a decimal integer, which Get returns as text. A missing
	// key counts as 0. ttl is applied only when the key is created.
	Incr(ctx context.Context, key string, delta int64, ttl time.Duration) (int64, error)
	// CompareAndDelete deletes the key if its value equals expect and reports
	// whether it did. A missing key gives false.
	CompareAndDelete(ctx context.Context, key string, expect []byte) (bool, error)
	// CompareAndExpire replaces the TTL if the key's value equals expect and
	// reports whether it did. ttl must be positive. A missing key gives false.
	CompareAndExpire(ctx context.Context, key string, expect []byte, ttl time.Duration) (bool, error)
	// Ping checks that the store is usable.
	Ping(ctx context.Context) error
	// Close releases the store.
	Close() error
}

// Env is what drivers get besides their config.
type Env = driver.Env

// Factory opens a Store.
type Factory func(ctx context.Context, cfg config.KV, env Env) (Store, error)

var registry = driver.NewRegistry[config.KV, Store]("kv")

// Register makes a driver available to Open. It panics on a duplicate name.
func Register(name string, f Factory) { registry.Register(name, driver.Factory[config.KV, Store](f)) }

// Open opens the driver named by cfg.Driver.
func Open(ctx context.Context, cfg config.KV, env Env) (Store, error) {
	return registry.Open(ctx, cfg.Driver, cfg, env)
}
