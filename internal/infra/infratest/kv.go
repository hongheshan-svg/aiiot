// Package infratest provides in-memory fakes of the infrastructure interfaces
// for tests of higher layers, and contract suites (BusSuite, KVSuite,
// BlobSuite) that the fakes and every real driver must pass.
package infratest

import (
	"bytes"
	"context"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
)

type kvEntry struct {
	val     []byte
	expires time.Time // zero: never
}

// KV is a fake kv.Store.
type KV struct {
	mu sync.Mutex
	m  map[string]kvEntry
}

var _ kv.Store = (*KV)(nil)

// NewKV returns an empty fake kv store.
func NewKV() *KV { return &KV{m: map[string]kvEntry{}} }

// live returns the entry unless it is missing or expired. Callers hold mu.
func (s *KV) live(key string) (kvEntry, bool) {
	e, ok := s.m[key]
	if ok && !e.expires.IsZero() && !time.Now().Before(e.expires) {
		delete(s.m, key)
		return kvEntry{}, false
	}
	return e, ok
}

func deadline(ttl time.Duration) time.Time {
	if ttl == 0 {
		return time.Time{}
	}
	return time.Now().Add(max(ttl, time.Millisecond))
}

// Get implements kv.Store.
func (s *KV) Get(_ context.Context, key string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.live(key)
	if !ok {
		return nil, kv.ErrNotFound
	}
	return bytes.Clone(e.val), nil
}

// Set implements kv.Store.
func (s *KV) Set(_ context.Context, key string, val []byte, ttl time.Duration) error {
	if ttl < 0 {
		return kv.ErrInvalidTTL
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[key] = kvEntry{append([]byte{}, val...), deadline(ttl)}
	return nil
}

// SetNX implements kv.Store.
func (s *KV) SetNX(_ context.Context, key string, val []byte, ttl time.Duration) (bool, error) {
	if ttl < 0 {
		return false, kv.ErrInvalidTTL
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.live(key); ok {
		return false, nil
	}
	s.m[key] = kvEntry{append([]byte{}, val...), deadline(ttl)}
	return true, nil
}

// Delete implements kv.Store.
func (s *KV) Delete(_ context.Context, keys ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range keys {
		delete(s.m, k)
	}
	return nil
}

// Expire implements kv.Store.
func (s *KV) Expire(_ context.Context, key string, ttl time.Duration) (bool, error) {
	if ttl < 0 {
		return false, kv.ErrInvalidTTL
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.live(key)
	if !ok {
		return false, nil
	}
	e.expires = deadline(ttl)
	s.m[key] = e
	return true, nil
}

// Incr implements kv.Store.
func (s *KV) Incr(_ context.Context, key string, delta int64, ttl time.Duration) (int64, error) {
	if ttl < 0 {
		return 0, kv.ErrInvalidTTL
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.live(key)
	var n int64
	if ok {
		var err error
		if n, err = strconv.ParseInt(string(e.val), 10, 64); err != nil {
			return 0, kv.ErrNotInteger
		}
	} else {
		e.expires = deadline(ttl)
	}
	if delta > 0 && n > math.MaxInt64-delta || delta < 0 && n < math.MinInt64-delta {
		return 0, kv.ErrNotInteger
	}
	n += delta
	e.val = strconv.AppendInt(nil, n, 10)
	s.m[key] = e
	return n, nil
}

// CompareAndDelete implements kv.Store.
func (s *KV) CompareAndDelete(_ context.Context, key string, expect []byte) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.live(key)
	if !ok || !bytes.Equal(e.val, expect) {
		return false, nil
	}
	delete(s.m, key)
	return true, nil
}

// CompareAndExpire implements kv.Store.
func (s *KV) CompareAndExpire(_ context.Context, key string, expect []byte, ttl time.Duration) (bool, error) {
	if ttl <= 0 {
		return false, kv.ErrInvalidTTL
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.live(key)
	if !ok || !bytes.Equal(e.val, expect) {
		return false, nil
	}
	e.expires = deadline(ttl)
	s.m[key] = e
	return true, nil
}

// Ping implements kv.Store.
func (s *KV) Ping(context.Context) error { return nil }

// Close implements kv.Store.
func (s *KV) Close() error { return nil }
