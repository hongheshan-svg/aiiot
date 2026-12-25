// Package memkv implements the in-memory kv driver used by standalone nodes.
//
// Keys are spread over independently locked shards. Expired keys are invisible
// from the moment their TTL ends; a background goroutine reclaims them, and
// rebuilds shards that have shrunk a lot, because Go maps never give memory
// back on their own.
package memkv

import (
	"bytes"
	"container/heap"
	"context"
	"errors"
	"hash/maphash"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
)

func init() {
	kv.Register(config.KVMemory, open)
}

func open(context.Context, config.KV, kv.Env) (kv.Store, error) {
	return newStore(sweepInterval), nil
}

const (
	numShards     = 64 // a power of two
	sweepInterval = time.Second
	// sweepBatch bounds how many keys are reclaimed per lock acquisition.
	sweepBatch = 256
	// Shards that never held this many keys are not worth rebuilding.
	shrinkMin = 1024
)

var errClosed = errors.New("kv: memory store is closed")

type entry struct {
	key     string
	val     []byte
	expires int64 // nanoseconds since store.start; 0 means never
	index   int   // position in the expiry heap, -1 when not in it
}

// expiryHeap orders the entries that have a TTL by their deadline.
type expiryHeap []*entry

func (h expiryHeap) Len() int           { return len(h) }
func (h expiryHeap) Less(i, j int) bool { return h[i].expires < h[j].expires }
func (h expiryHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index, h[j].index = i, j
}

func (h *expiryHeap) Push(x any) {
	e := x.(*entry)
	e.index = len(*h)
	*h = append(*h, e)
}

func (h *expiryHeap) Pop() any {
	old := *h
	n := len(old) - 1
	e := old[n]
	old[n] = nil
	e.index = -1
	*h = old[:n]
	return e
}

type shard struct {
	mu     sync.RWMutex
	m      map[string]*entry // nil once the store is closed
	expiry expiryHeap
	peak   int // largest len(m) since the map was built

	_ [64]byte // keep neighbouring locks on different cache lines
}

type store struct {
	shards [numShards]shard
	seed   maphash.Seed
	start  time.Time // carries the monotonic clock: wall clock jumps do not matter

	stop, done chan struct{}
	close      sync.Once
}

var _ kv.Store = (*store)(nil)

func newStore(interval time.Duration) *store {
	s := &store{seed: maphash.MakeSeed(), start: time.Now(), stop: make(chan struct{}), done: make(chan struct{})}
	for i := range s.shards {
		s.shards[i].m = map[string]*entry{}
	}
	go s.janitor(interval)
	return s
}

func (s *store) now() int64 { return int64(time.Since(s.start)) }

// deadline turns a validated TTL into an expiry time, rounding it up to whole
// milliseconds.
func (s *store) deadline(ttl time.Duration) int64 {
	if ttl == 0 {
		return 0
	}
	if rem := ttl % time.Millisecond; rem != 0 && ttl <= math.MaxInt64-time.Millisecond {
		ttl += time.Millisecond - rem
	}
	now := s.now()
	if int64(ttl) > math.MaxInt64-now {
		return math.MaxInt64
	}
	return now + int64(ttl)
}

func (s *store) shard(key string) *shard {
	return &s.shards[maphash.String(s.seed, key)&(numShards-1)]
}

// lock returns the write-locked shard of key.
func (s *store) lock(ctx context.Context, key string) (*shard, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sh := s.shard(key)
	sh.mu.Lock()
	if sh.m == nil {
		sh.mu.Unlock()
		return nil, errClosed
	}
	return sh, nil
}

func (e *entry) expired(now int64) bool { return e.expires != 0 && now >= e.expires }

// live returns the entry of key, or nil when it is missing or expired. The
// caller holds the write lock.
func (s *store) live(sh *shard, key string) *entry {
	e := sh.m[key]
	if e != nil && e.expires != 0 && e.expired(s.now()) {
		sh.remove(e)
		return nil
	}
	return e
}

func (sh *shard) remove(e *entry) {
	if e.index >= 0 {
		heap.Remove(&sh.expiry, e.index)
	}
	delete(sh.m, e.key)
}

// setExpiry moves e to the given deadline and keeps the heap in step.
func (sh *shard) setExpiry(e *entry, expires int64) {
	e.expires = expires
	switch {
	case expires == 0:
		if e.index >= 0 {
			heap.Remove(&sh.expiry, e.index)
		}
	case e.index >= 0:
		heap.Fix(&sh.expiry, e.index)
	default:
		heap.Push(&sh.expiry, e)
	}
}

// insert adds a key that is not in the shard. val is kept, not copied.
func (sh *shard) insert(key string, val []byte, expires int64) {
	// The key is cloned so that a slice of a large string does not pin it.
	e := &entry{key: strings.Clone(key), val: val, index: -1}
	sh.m[e.key] = e
	sh.setExpiry(e, expires)
	sh.peak = max(sh.peak, len(sh.m))
}

// clone copies b; the result is never nil, like a Redis reply.
func clone(b []byte) []byte { return append([]byte{}, b...) }

// Get implements kv.Store. It only takes the read lock: removing an expired key
// is left to the janitor and to writers.
func (s *store) Get(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sh := s.shard(key)
	sh.mu.RLock()
	defer sh.mu.RUnlock()
	if sh.m == nil {
		return nil, errClosed
	}
	e := sh.m[key]
	if e == nil || e.expires != 0 && e.expired(s.now()) {
		return nil, kv.ErrNotFound
	}
	return clone(e.val), nil
}

// Set implements kv.Store.
func (s *store) Set(ctx context.Context, key string, val []byte, ttl time.Duration) error {
	if ttl < 0 {
		return kv.ErrInvalidTTL
	}
	val = clone(val)
	sh, err := s.lock(ctx, key)
	if err != nil {
		return err
	}
	defer sh.mu.Unlock()
	if e := sh.m[key]; e != nil {
		e.val = val
		sh.setExpiry(e, s.deadline(ttl))
		return nil
	}
	sh.insert(key, val, s.deadline(ttl))
	return nil
}

// SetNX implements kv.Store.
func (s *store) SetNX(ctx context.Context, key string, val []byte, ttl time.Duration) (bool, error) {
	if ttl < 0 {
		return false, kv.ErrInvalidTTL
	}
	sh, err := s.lock(ctx, key)
	if err != nil {
		return false, err
	}
	defer sh.mu.Unlock()
	if s.live(sh, key) != nil {
		return false, nil
	}
	sh.insert(key, clone(val), s.deadline(ttl))
	return true, nil
}

// Delete implements kv.Store.
func (s *store) Delete(ctx context.Context, keys ...string) error {
	for _, key := range keys {
		sh, err := s.lock(ctx, key)
		if err != nil {
			return err
		}
		if e := sh.m[key]; e != nil {
			sh.remove(e)
		}
		sh.mu.Unlock()
	}
	return nil
}

// Expire implements kv.Store.
func (s *store) Expire(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	if ttl < 0 {
		return false, kv.ErrInvalidTTL
	}
	sh, err := s.lock(ctx, key)
	if err != nil {
		return false, err
	}
	defer sh.mu.Unlock()
	e := s.live(sh, key)
	if e == nil {
		return false, nil
	}
	sh.setExpiry(e, s.deadline(ttl))
	return true, nil
}

// parseInt accepts exactly the decimal form Redis accepts: no plus sign, no
// leading zeros, no "-0".
func parseInt(b []byte) (int64, bool) {
	if len(b) == 0 || len(b) > len("-9223372036854775808") {
		return 0, false
	}
	n, err := strconv.ParseInt(string(b), 10, 64)
	var buf [20]byte
	return n, err == nil && bytes.Equal(strconv.AppendInt(buf[:0], n, 10), b)
}

// Incr implements kv.Store.
func (s *store) Incr(ctx context.Context, key string, delta int64, ttl time.Duration) (int64, error) {
	if ttl < 0 {
		return 0, kv.ErrInvalidTTL
	}
	sh, err := s.lock(ctx, key)
	if err != nil {
		return 0, err
	}
	defer sh.mu.Unlock()
	e := s.live(sh, key)
	if e == nil {
		sh.insert(key, strconv.AppendInt(nil, delta, 10), s.deadline(ttl))
		return delta, nil
	}
	n, ok := parseInt(e.val)
	if !ok || delta > 0 && n > math.MaxInt64-delta || delta < 0 && n < math.MinInt64-delta {
		return 0, kv.ErrNotInteger
	}
	n += delta
	// Get copies under the lock, so the value can be rewritten in place.
	e.val = strconv.AppendInt(e.val[:0], n, 10)
	return n, nil
}

// CompareAndDelete implements kv.Store.
func (s *store) CompareAndDelete(ctx context.Context, key string, expect []byte) (bool, error) {
	sh, err := s.lock(ctx, key)
	if err != nil {
		return false, err
	}
	defer sh.mu.Unlock()
	e := s.live(sh, key)
	if e == nil || !bytes.Equal(e.val, expect) {
		return false, nil
	}
	sh.remove(e)
	return true, nil
}

// CompareAndExpire implements kv.Store.
func (s *store) CompareAndExpire(ctx context.Context, key string, expect []byte, ttl time.Duration) (bool, error) {
	if ttl <= 0 {
		return false, kv.ErrInvalidTTL
	}
	sh, err := s.lock(ctx, key)
	if err != nil {
		return false, err
	}
	defer sh.mu.Unlock()
	e := s.live(sh, key)
	if e == nil || !bytes.Equal(e.val, expect) {
		return false, nil
	}
	sh.setExpiry(e, s.deadline(ttl))
	return true, nil
}

// Ping implements kv.Store.
func (s *store) Ping(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	sh := &s.shards[0]
	sh.mu.RLock()
	defer sh.mu.RUnlock()
	if sh.m == nil {
		return errClosed
	}
	return nil
}

// Close implements kv.Store. It stops the janitor and drops all data.
func (s *store) Close() error {
	s.close.Do(func() {
		close(s.stop)
		<-s.done
		for i := range s.shards {
			sh := &s.shards[i]
			sh.mu.Lock()
			sh.m, sh.expiry = nil, nil
			sh.mu.Unlock()
		}
	})
	return nil
}

func (s *store) janitor(interval time.Duration) {
	defer close(s.done)
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
		}
		for i := range s.shards {
			for s.sweep(&s.shards[i]) {
			}
		}
	}
}

// sweep reclaims up to sweepBatch expired keys and reports whether more are
// waiting.
func (s *store) sweep(sh *shard) bool {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	now := s.now()
	for range sweepBatch {
		if len(sh.expiry) == 0 || !sh.expiry[0].expired(now) {
			sh.shrink()
			return false
		}
		sh.remove(sh.expiry[0])
	}
	return true
}

// shrink rebuilds the containers of a shard that lost most of its keys.
func (sh *shard) shrink() {
	if sh.peak < shrinkMin || len(sh.m) >= sh.peak/4 {
		return
	}
	m := make(map[string]*entry, len(sh.m))
	for k, e := range sh.m {
		m[k] = e
	}
	sh.m, sh.peak = m, len(m)
	sh.expiry = append(expiryHeap(nil), sh.expiry...) // same order, so indexes hold
}
