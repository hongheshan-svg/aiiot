package memkv

import (
	"context"
	"math"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
)

func newTestStore(t testing.TB, interval time.Duration) *store {
	s := newStore(interval)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	return s
}

func openStore(t testing.TB) kv.Store {
	s, err := kv.Open(context.Background(), config.KV{Driver: config.KVMemory}, kv.Env{})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	return s
}

func TestSuite(t *testing.T) {
	infratest.KVSuite(t, func(t *testing.T) kv.Store { return openStore(t) })
}

// size returns the number of stored keys, expired or not.
func (s *store) size() (keys, timed int) {
	for i := range s.shards {
		sh := &s.shards[i]
		sh.mu.RLock()
		keys += len(sh.m)
		timed += len(sh.expiry)
		sh.mu.RUnlock()
	}
	return keys, timed
}

func TestMillisecondExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		s := newStore(time.Hour) // the janitor must not be what hides keys
		defer func() { require.NoError(t, s.Close()) }()
		for _, tc := range []struct{ ttl, lasts time.Duration }{
			{1, time.Millisecond},
			{time.Millisecond, time.Millisecond},
			{1500 * time.Microsecond, 2 * time.Millisecond},
			{37 * time.Millisecond, 37 * time.Millisecond},
		} {
			require.NoError(t, s.Set(ctx, "k", []byte("v"), tc.ttl))
			time.Sleep(tc.lasts - 1)
			_, err := s.Get(ctx, "k")
			require.NoError(t, err, "ttl %v", tc.ttl)
			time.Sleep(time.Nanosecond)
			_, err = s.Get(ctx, "k")
			require.ErrorIs(t, err, kv.ErrNotFound, "ttl %v", tc.ttl)
			ok, err := s.Expire(ctx, "k", time.Hour)
			require.NoError(t, err)
			require.False(t, ok, "an expired key must not be revived")
		}

		require.NoError(t, s.Set(ctx, "k", []byte("v"), math.MaxInt64))
		time.Sleep(1000 * time.Hour)
		_, err := s.Get(ctx, "k")
		require.NoError(t, err)
	})
}

func TestJanitorReclaims(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		s := newStore(time.Second)
		defer func() { require.NoError(t, s.Close()) }()
		const n = 200_000 // enough to need several batches per shard
		for i := range n {
			require.NoError(t, s.Set(ctx, "t"+strconv.Itoa(i), nil, time.Minute))
		}
		require.NoError(t, s.Set(ctx, "keep", []byte("v"), 0))
		require.NoError(t, s.Set(ctx, "later", []byte("v"), time.Hour))
		// Refreshing a TTL must not leave stale heap items behind.
		for range 1000 {
			_, err := s.Expire(ctx, "later", time.Hour)
			require.NoError(t, err)
		}
		keys, timed := s.size()
		require.Equal(t, n+2, keys)
		require.Equal(t, n+1, timed)

		time.Sleep(time.Minute + time.Second)
		synctest.Wait()
		keys, timed = s.size()
		require.Equal(t, 2, keys)
		require.Equal(t, 1, timed)
		for i := range s.shards {
			require.Less(t, s.shards[i].peak, shrinkMin, "shard not rebuilt")
		}
		_, err := s.Get(ctx, "keep")
		require.NoError(t, err)
		time.Sleep(time.Hour)
		synctest.Wait()
		keys, timed = s.size()
		require.Equal(t, 1, keys)
		require.Zero(t, timed)
	})
}

func heapInUse() int64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc)
}

func TestMemoryIsReleased(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t, 10*time.Millisecond)
	base := heapInUse()
	val := make([]byte, 512)
	for i := range 100_000 {
		require.NoError(t, s.Set(ctx, "expiring:"+strconv.Itoa(i), val, 2*time.Second))
		require.NoError(t, s.Set(ctx, "deleted:"+strconv.Itoa(i), val, 0))
	}
	grown := heapInUse() - base
	require.Greater(t, grown, int64(50<<20))
	for i := range 100_000 {
		require.NoError(t, s.Delete(ctx, "deleted:"+strconv.Itoa(i)))
	}
	require.Eventually(t, func() bool { keys, _ := s.size(); return keys == 0 }, 10*time.Second, 20*time.Millisecond)
	// Maps, heaps and values are gone, not just the keys.
	require.Eventually(t, func() bool { return heapInUse()-base < grown/20 }, 5*time.Second, 50*time.Millisecond,
		"grown %d, still held %d", grown, heapInUse()-base)
}

func TestClose(t *testing.T) {
	ctx := context.Background()
	s := newStore(time.Millisecond)
	require.NoError(t, s.Set(ctx, "k", nil, time.Hour))
	require.NoError(t, s.Close())
	require.NoError(t, s.Close())
	select {
	case <-s.done:
	default:
		t.Fatal("janitor still running")
	}
	_, err := s.Get(ctx, "k")
	require.ErrorIs(t, err, errClosed)
	require.ErrorIs(t, s.Set(ctx, "k", nil, 0), errClosed)
	_, err = s.SetNX(ctx, "k", nil, 0)
	require.ErrorIs(t, err, errClosed)
	_, err = s.Incr(ctx, "k", 1, 0)
	require.ErrorIs(t, err, errClosed)
	require.ErrorIs(t, s.Delete(ctx, "k"), errClosed)
	require.ErrorIs(t, s.Ping(ctx), errClosed)
}

func TestCanceledContext(t *testing.T) {
	s := newTestStore(t, time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, s.Set(ctx, "k", nil, 0), context.Canceled)
	_, err := s.Get(ctx, "k")
	require.ErrorIs(t, err, context.Canceled)
}

func TestIncrFormsAndLimits(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t, time.Hour)
	for _, bad := range []string{"", "+1", "01", "-0", " 1", "1 ", "1.0", "9223372036854775808"} {
		require.NoError(t, s.Set(ctx, "k", []byte(bad), 0))
		_, err := s.Incr(ctx, "k", 1, 0)
		require.ErrorIs(t, err, kv.ErrNotInteger, "%q", bad)
	}
	require.NoError(t, s.Delete(ctx, "k"))
	n, err := s.Incr(ctx, "k", math.MinInt64, 0)
	require.NoError(t, err)
	require.EqualValues(t, int64(math.MinInt64), n)
	_, err = s.Incr(ctx, "k", -1, 0)
	require.ErrorIs(t, err, kv.ErrNotInteger)
	got, err := s.Get(ctx, "k")
	require.NoError(t, err)
	require.Equal(t, "-9223372036854775808", string(got), "a failed Incr leaves the value")
}

func TestConcurrentMixed(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t, time.Millisecond)
	const workers, rounds = 32, 2000
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			for i := range rounds {
				key := "k" + strconv.Itoa((w*7+i)%50)
				ttl := time.Duration(i%3) * time.Millisecond
				var err error
				switch i % 8 {
				case 0:
					err = s.Set(ctx, key, []byte(strconv.Itoa(i)), ttl)
				case 1:
					var v []byte
					if v, err = s.Get(ctx, key); err == nil && len(v) > 0 {
						v[0] = 'x' // callers own what they get
					}
				case 2:
					_, err = s.SetNX(ctx, key, []byte("1"), ttl)
				case 3:
					err = s.Delete(ctx, key, "other")
				case 4:
					_, err = s.Expire(ctx, key, ttl)
				case 5:
					_, err = s.Incr(ctx, key, 1, ttl)
				case 6:
					_, err = s.CompareAndDelete(ctx, key, []byte("1"))
				case 7:
					_, err = s.CompareAndExpire(ctx, key, []byte("1"), time.Millisecond)
				}
				if err != nil {
					require.ErrorIs(t, err, kv.ErrNotFound)
				}
				_, err = s.Incr(ctx, "total", 1, 0)
				require.NoError(t, err)
			}
		})
	}
	wg.Wait()
	got, err := s.Get(ctx, "total")
	require.NoError(t, err)
	require.Equal(t, strconv.Itoa(workers*rounds), string(got))
}

func TestLockContention(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t, time.Millisecond)
	for round := range 50 {
		key := "lock" + strconv.Itoa(round)
		var won, lost atomic.Int32
		var wg sync.WaitGroup
		start := make(chan struct{})
		for range 64 {
			wg.Go(func() {
				<-start
				switch _, err := kv.Lock(ctx, s, key, time.Minute); err {
				case nil:
					won.Add(1)
				case kv.ErrLocked:
					lost.Add(1)
				}
			})
		}
		close(start)
		wg.Wait()
		require.EqualValues(t, 1, won.Load())
		require.EqualValues(t, 63, lost.Load())
	}
}

const benchKeys = 1 << 14

func benchStore(b *testing.B) (*store, []string) {
	s := newTestStore(b, sweepInterval)
	keys := make([]string, benchKeys)
	for i := range keys {
		keys[i] = "bench:" + strconv.Itoa(i)
		require.NoError(b, s.Set(context.Background(), keys[i], []byte("1000"), time.Hour))
	}
	b.ReportAllocs()
	b.ResetTimer()
	return s, keys
}

func benchmark(b *testing.B, op func(s *store, key string) error) {
	b.Run("serial", func(b *testing.B) {
		s, keys := benchStore(b)
		for i := 0; b.Loop(); i++ {
			if err := op(s, keys[i%benchKeys]); err != nil {
				b.Fatal(err)
			}
		}
	})
	run := func(name string, mask int) {
		b.Run(name, func(b *testing.B) {
			s, keys := benchStore(b)
			var seq atomic.Int64
			b.RunParallel(func(pb *testing.PB) {
				for i := int(seq.Add(1)) * 997; pb.Next(); i++ {
					if err := op(s, keys[i&mask]); err != nil {
						b.Error(err)
						return
					}
				}
			})
		})
	}
	run("parallel", benchKeys-1)
	run("parallel-one-key", 0)
}

func BenchmarkGet(b *testing.B) {
	ctx := context.Background()
	benchmark(b, func(s *store, key string) error { _, err := s.Get(ctx, key); return err })
}

func BenchmarkSet(b *testing.B) {
	ctx, val := context.Background(), []byte("some session state of modest size")
	benchmark(b, func(s *store, key string) error { return s.Set(ctx, key, val, time.Hour) })
}

func BenchmarkIncr(b *testing.B) {
	ctx := context.Background()
	benchmark(b, func(s *store, key string) error { _, err := s.Incr(ctx, key, 1, time.Hour); return err })
}
