package rediskv

import (
	"context"
	"crypto/rand"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
)

// The integration tests are skipped unless a server is named:
//
//	AIIOT_TEST_REDIS_ADDR            a single node, host:port
//	AIIOT_TEST_REDIS_PASSWORD        its password, if it has one
//	AIIOT_TEST_REDIS_CLUSTER_ADDRS   Redis Cluster seeds, comma separated
//	AIIOT_TEST_REDIS_SENTINEL_ADDRS  Sentinels, comma separated
//	AIIOT_TEST_REDIS_SENTINEL_MASTER the master name they watch
//	AIIOT_TEST_REDIS_SENTINEL_PASSWORD        password of the Sentinels
//	AIIOT_TEST_REDIS_SENTINEL_REDIS_PASSWORD  password of the watched servers
func topologies() map[string]config.Redis {
	m := map[string]config.Redis{}
	if addr := os.Getenv("AIIOT_TEST_REDIS_ADDR"); addr != "" {
		m["single"] = config.Redis{Addrs: []string{addr}, Password: config.Secret(os.Getenv("AIIOT_TEST_REDIS_PASSWORD"))}
	}
	if addrs := os.Getenv("AIIOT_TEST_REDIS_CLUSTER_ADDRS"); addrs != "" {
		m["cluster"] = config.Redis{Addrs: strings.Split(addrs, ",")}
	}
	if addrs := os.Getenv("AIIOT_TEST_REDIS_SENTINEL_ADDRS"); addrs != "" {
		m["sentinel"] = config.Redis{
			Addrs:            strings.Split(addrs, ","),
			MasterName:       os.Getenv("AIIOT_TEST_REDIS_SENTINEL_MASTER"),
			Password:         config.Secret(os.Getenv("AIIOT_TEST_REDIS_SENTINEL_REDIS_PASSWORD")),
			SentinelPassword: config.Secret(os.Getenv("AIIOT_TEST_REDIS_SENTINEL_PASSWORD")),
		}
	}
	return m
}

func openRedis(t testing.TB, cfg config.Redis) *store {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s, err := kv.Open(ctx, config.KV{Driver: config.KVRedis, Redis: cfg}, kv.Env{NodeID: "test-node"})
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, s.Close())
		require.NoError(t, s.Close())
	})
	return s.(*store)
}

func TestServer(t *testing.T) {
	all := topologies()
	for _, name := range []string{"single", "cluster", "sentinel"} {
		t.Run(name, func(t *testing.T) {
			cfg, ok := all[name]
			if !ok {
				t.Skip("no server configured")
			}
			infratest.KVSuite(t, func(t *testing.T) kv.Store { return openRedis(t, cfg) })
			t.Run("Extra", func(t *testing.T) { testExtra(t, openRedis(t, cfg)) })
		})
	}
}

// testExtra covers what is specific to Redis and the shared suite leaves out.
func testExtra(t *testing.T, s *store) {
	ctx := context.Background()
	prefix := "test:" + rand.Text() + ":"

	t.Run("ClientName", func(t *testing.T) {
		name, err := s.c.Do(ctx, "client", "getname").Text()
		require.NoError(t, err)
		require.Equal(t, "test-node", name)
	})
	t.Run("DeleteManyKeys", func(t *testing.T) {
		keys := make([]string, 200) // spread over every node of a cluster
		for i := range keys {
			keys[i] = prefix + "del:" + strconv.Itoa(i)
			require.NoError(t, s.Set(ctx, keys[i], []byte("v"), time.Minute))
		}
		require.NoError(t, s.Delete(ctx, append(keys, prefix+"missing")...))
		for _, k := range keys {
			_, err := s.Get(ctx, k)
			require.ErrorIs(t, err, kv.ErrNotFound)
		}
	})
	t.Run("ScriptsAfterFlush", func(t *testing.T) {
		require.NoError(t, s.c.ScriptFlush(ctx).Err())
		for i := range 20 { // several slots, so several nodes of a cluster
			k := prefix + "flush:" + strconv.Itoa(i)
			n, err := s.Incr(ctx, k, 1, time.Minute)
			require.NoError(t, err)
			require.EqualValues(t, 1, n)
			ok, err := s.CompareAndDelete(ctx, k, []byte("1"))
			require.NoError(t, err)
			require.True(t, ok)
		}
	})
	t.Run("IncrLimits", func(t *testing.T) {
		k := prefix + "limits"
		n, err := s.Incr(ctx, k, 1<<60+1, time.Minute) // beyond float64 precision
		require.NoError(t, err)
		require.EqualValues(t, int64(1<<60+1), n)
		n, err = s.Incr(ctx, k, 1, 0)
		require.NoError(t, err)
		require.EqualValues(t, int64(1<<60+2), n)
		_, err = s.Incr(ctx, k, math.MaxInt64, 0)
		require.ErrorIs(t, err, kv.ErrNotInteger)
		for _, bad := range []string{"", "+1", "01", "-0", " 1", "1.0"} {
			require.NoError(t, s.Set(ctx, k, []byte(bad), time.Minute))
			_, err = s.Incr(ctx, k, 1, 0)
			require.ErrorIs(t, err, kv.ErrNotInteger, "%q", bad)
		}
		require.NoError(t, s.Delete(ctx, k))
	})
	t.Run("HugeTTLAndEmptyValues", func(t *testing.T) {
		k := prefix + "huge"
		require.NoError(t, s.Set(ctx, k, nil, math.MaxInt64))
		ok, err := s.CompareAndExpire(ctx, k, nil, math.MaxInt64)
		require.NoError(t, err)
		require.True(t, ok)
		ok, err = s.Expire(ctx, k, math.MaxInt64)
		require.NoError(t, err)
		require.True(t, ok)
		ok, err = s.CompareAndDelete(ctx, k, []byte{})
		require.NoError(t, err)
		require.True(t, ok)
		n, err := s.Incr(ctx, k, 1, math.MaxInt64)
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
		require.NoError(t, s.Delete(ctx, k))
	})
	t.Run("Contention", func(t *testing.T) {
		counter, lock := prefix+"counter", prefix+"lock"
		var wg sync.WaitGroup
		var mu sync.Mutex
		won := 0
		for range 32 {
			wg.Go(func() {
				for range 20 {
					_, err := s.Incr(ctx, counter, 1, time.Minute)
					require.NoError(t, err)
				}
				if _, err := kv.Lock(ctx, s, lock, time.Minute); err == nil {
					mu.Lock()
					won++
					mu.Unlock()
				} else {
					require.ErrorIs(t, err, kv.ErrLocked)
				}
			})
		}
		wg.Wait()
		require.Equal(t, 1, won)
		got, err := s.Get(ctx, counter)
		require.NoError(t, err)
		require.Equal(t, "640", string(got))
		require.NoError(t, s.Delete(ctx, counter, lock))
	})
}
