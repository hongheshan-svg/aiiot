package kv_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
)

// switchable is a store that can be taken away.
type switchable struct {
	*infratest.KV
	down bool
}

var errDown = fmt.Errorf("dial: %w", kv.ErrUnavailable)

func (s *switchable) Incr(ctx context.Context, key string, d int64, ttl time.Duration) (int64, error) {
	if s.down {
		return 0, errDown
	}
	return s.KV.Incr(ctx, key, d, ttl)
}

func (s *switchable) Get(ctx context.Context, key string) ([]byte, error) {
	if s.down {
		return nil, errDown
	}
	return s.KV.Get(ctx, key)
}

func (s *switchable) Delete(ctx context.Context, keys ...string) error {
	if s.down {
		return errDown
	}
	return s.KV.Delete(ctx, keys...)
}

func TestCounterGoesOnWithoutTheStore(t *testing.T) {
	s := &switchable{KV: infratest.NewKV()}
	c := kv.NewCounter(s)
	ctx := t.Context()
	incr := func(key string) int64 {
		n, err := c.Incr(ctx, key, 1, time.Minute)
		require.NoError(t, err)
		return n
	}
	require.EqualValues(t, 1, incr("a"))
	require.EqualValues(t, 2, incr("a"))

	// What this process has counted is not forgotten when the store goes.
	s.down = true
	require.EqualValues(t, 3, incr("a"))
	require.EqualValues(t, 1, incr("b"))
	n, err := c.Value(ctx, "a")
	require.NoError(t, err)
	require.EqualValues(t, 3, n)
	require.ErrorIs(t, c.Reset(ctx, "a"), kv.ErrUnavailable)
	require.EqualValues(t, 1, incr("a"))

	// And the shared count rules again once it is back.
	s.down = false
	require.EqualValues(t, 3, incr("a"))
	n, err = c.Value(ctx, "nothing")
	require.NoError(t, err)
	require.Zero(t, n)
}

// A flood of new subjects cannot grow the memory without end, nor make room for
// more guesses at a subject that is already counted.
func TestCounterWithoutRoomRefusesNewKeys(t *testing.T) {
	s := &switchable{KV: infratest.NewKV(), down: true}
	c := kv.NewCounter(s)
	ctx := t.Context()
	_, err := c.Incr(ctx, "first", 1, time.Hour)
	require.NoError(t, err)
	for i := range kv.MaxLocalCounters {
		_, _ = c.Incr(ctx, strconv.Itoa(i), 1, time.Hour)
	}
	_, err = c.Incr(ctx, "one too many", 1, time.Hour)
	require.ErrorIs(t, err, kv.ErrUnavailable)
	n, err := c.Incr(ctx, "first", 1, time.Hour)
	require.NoError(t, err)
	require.EqualValues(t, 2, n)
}

func TestCounterPassesOtherErrorsOn(t *testing.T) {
	s := infratest.NewKV()
	require.NoError(t, s.Set(t.Context(), "text", []byte("x"), 0))
	_, err := kv.NewCounter(s).Incr(t.Context(), "text", 1, time.Minute)
	require.True(t, errors.Is(err, kv.ErrNotInteger), "%v", err)
}

// Keys come from callers: what is kept of one has a fixed size, and nothing is
// kept for longer than its time, or than a day.
func TestCounterForgets(t *testing.T) {
	s := &switchable{KV: infratest.NewKV(), down: true}
	c := kv.NewCounter(s)
	now := time.Now()
	c.SetClock(func() time.Time { return now })
	ctx := t.Context()
	long := strings.Repeat("x", 1<<20)
	for key, ttl := range map[string]time.Duration{"short": time.Minute, "long": 1000 * time.Hour, long: 0} {
		_, err := c.Incr(ctx, key, 1, ttl)
		require.NoError(t, err)
	}
	require.Equal(t, 3, c.Len())
	now = now.Add(2 * time.Minute)
	_, err := c.Incr(ctx, "other", 1, time.Minute)
	require.NoError(t, err)
	require.Equal(t, 3, c.Len(), "the one that ran out is gone without being asked for")
	now = now.Add(kv.MaxLocalTTL)
	n, err := c.Incr(ctx, long, 1, 0)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	require.Equal(t, 1, c.Len())
}
