package kv_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
)

func TestLock(t *testing.T) {
	ctx := context.Background()
	s := infratest.NewKV()

	unlock, err := kv.Lock(ctx, s, "k", time.Minute)
	require.NoError(t, err)
	_, err = kv.Lock(ctx, s, "k", time.Minute)
	require.ErrorIs(t, err, kv.ErrLocked)
	require.NoError(t, unlock(ctx))
	require.ErrorIs(t, unlock(ctx), kv.ErrLockLost)

	_, err = kv.Lock(ctx, s, "k", 0)
	require.ErrorIs(t, err, kv.ErrInvalidTTL)
}

func TestLockExpiredHolderCannotReleaseSuccessor(t *testing.T) {
	ctx := context.Background()
	s := infratest.NewKV()
	stale, err := kv.Lock(ctx, s, "k", 5*time.Millisecond)
	require.NoError(t, err)
	time.Sleep(20 * time.Millisecond)

	unlock, err := kv.Lock(ctx, s, "k", time.Minute)
	require.NoError(t, err)
	require.ErrorIs(t, stale(ctx), kv.ErrLockLost)
	_, err = kv.Lock(ctx, s, "k", time.Minute)
	require.ErrorIs(t, err, kv.ErrLocked)
	require.NoError(t, unlock(ctx))
}

func TestLockIsExclusive(t *testing.T) {
	s := infratest.NewKV()
	var won atomic.Int32
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if _, err := kv.Lock(context.Background(), s, "k", time.Minute); err == nil {
				won.Add(1)
			}
		})
	}
	wg.Wait()
	require.EqualValues(t, 1, won.Load())
}
