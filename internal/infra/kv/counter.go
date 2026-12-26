package kv

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"
)

// What a Counter keeps in this process is bounded: so many counts, each of a
// fixed size whatever its key, and none for longer than MaxLocalTTL.
const (
	MaxLocalCounters = 100_000
	MaxLocalTTL      = 24 * time.Hour
)

// purgeEvery is how often the counts that have run out are removed.
const purgeEvery = time.Minute

// counterPatience is how long a count waits for the store before this process
// goes by its own.
const counterPatience = 500 * time.Millisecond

// Counter counts what limits something: requests, wrong passwords, wrong codes.
// The count is kept in the store, so that all nodes share it, and in this
// process as well. While the store is unreachable the process goes by its own,
// so that a limit neither refuses everything nor stops limiting: it then holds
// for each node separately, and starts from what this node has seen.
//
// It is not for anything that must happen once; that needs the store itself.
type Counter struct {
	s Store

	mu     sync.Mutex
	local  map[keyDigest]tally
	purged time.Time
	now    func() time.Time
}

// keyDigest stands for a key, which may hold what a caller sent.
type keyDigest = [sha256.Size]byte

type tally struct {
	n     int64
	until time.Time
}

// NewCounter counts in s.
func NewCounter(s Store) *Counter { return &Counter{s: s, local: map[keyDigest]tally{}, now: time.Now} }

// Incr is Store.Incr. It fails only if the store is unreachable and there is no
// room to count a new key here, or for an error that is not of reaching it.
func (c *Counter) Incr(ctx context.Context, key string, delta int64, ttl time.Duration) (int64, error) {
	own, counted := c.add(key, delta, ttl)
	bounded, cancel := context.WithTimeout(ctx, counterPatience)
	defer cancel()
	n, err := c.s.Incr(bounded, key, delta, ttl)
	if err == nil {
		return n, nil
	}
	if !counted || ctx.Err() != nil || !errors.Is(err, ErrUnavailable) {
		return 0, err
	}
	return own, nil
}

// Value is the count of a key, 0 if there is none.
func (c *Counter) Value(ctx context.Context, key string) (int64, error) {
	bounded, cancel := context.WithTimeout(ctx, counterPatience)
	defer cancel()
	b, err := c.s.Get(bounded, key)
	switch {
	case err == nil:
		n, err := strconv.ParseInt(string(b), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%w: %w", ErrNotInteger, err)
		}
		return n, nil
	case errors.Is(err, ErrNotFound):
		return 0, nil
	case ctx.Err() != nil || !errors.Is(err, ErrUnavailable):
		return 0, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.live(sha256.Sum256([]byte(key)), c.now()).n, nil
}

// Reset forgets a count. The error is of the store; this process has forgotten
// it either way.
func (c *Counter) Reset(ctx context.Context, key string) error {
	c.mu.Lock()
	delete(c.local, sha256.Sum256([]byte(key)))
	c.mu.Unlock()
	bounded, cancel := context.WithTimeout(ctx, counterPatience)
	defer cancel()
	return c.s.Delete(bounded, key)
}

// live is the tally of a key unless it has run out. The caller holds mu.
func (c *Counter) live(key keyDigest, now time.Time) tally {
	t, ok := c.local[key]
	if ok && !now.Before(t.until) {
		delete(c.local, key)
		return tally{}
	}
	return t
}

// purge removes what has run out: once in a while, and sooner, but not on every
// call, while there is no room. The caller holds mu.
func (c *Counter) purge(now time.Time) {
	since := now.Sub(c.purged)
	if since < time.Second || since < purgeEvery && len(c.local) < MaxLocalCounters {
		return
	}
	c.purged = now
	for k := range c.local {
		c.live(k, now)
	}
}

func (c *Counter) add(key string, delta int64, ttl time.Duration) (int64, bool) {
	digest := sha256.Sum256([]byte(key))
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	c.purge(now)
	t := c.live(digest, now)
	if _, ok := c.local[digest]; !ok {
		if len(c.local) >= MaxLocalCounters {
			return 0, false
		}
		if ttl <= 0 || ttl > MaxLocalTTL {
			ttl = MaxLocalTTL
		}
		t.until = now.Add(ttl)
	}
	t.n += delta
	c.local[digest] = t
	return t.n, true
}
