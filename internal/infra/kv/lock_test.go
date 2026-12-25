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

	lock, err := kv.Lock(ctx, s, "k", time.Minute)
	require.NoError(t, err)
	_, err = kv.Lock(ctx, s, "k", time.Minute)
	require.ErrorIs(t, err, kv.ErrLocked)
	require.NoError(t, lock.Unlock(ctx))
	require.ErrorIs(t, lock.Unlock(ctx), kv.ErrLockLost)

	_, err = kv.Lock(ctx, s, "k", 0)
	require.ErrorIs(t, err, kv.ErrInvalidTTL)
}

func TestLockExpiredHolderCannotReleaseSuccessor(t *testing.T) {
	ctx := context.Background()
	s := infratest.NewKV()
	stale, err := kv.Lock(ctx, s, "k", 5*time.Millisecond)
	require.NoError(t, err)
	time.Sleep(20 * time.Millisecond)

	lock, err := kv.Lock(ctx, s, "k", time.Minute)
	require.NoError(t, err)
	require.ErrorIs(t, stale.Refresh(ctx, time.Millisecond), kv.ErrLockLost)
	require.ErrorIs(t, stale.Unlock(ctx), kv.ErrLockLost)
	_, err = kv.Lock(ctx, s, "k", time.Minute)
	require.ErrorIs(t, err, kv.ErrLocked)
	require.NoError(t, lock.Unlock(ctx))
}

func TestLockRefresh(t *testing.T) {
	ctx := context.Background()
	s := infratest.NewKV()
	lock, err := kv.Lock(ctx, s, "k", 200*time.Millisecond)
	require.NoError(t, err)
	require.ErrorIs(t, lock.Refresh(ctx, 0), kv.ErrInvalidTTL)
	require.NoError(t, lock.Refresh(ctx, time.Minute))
	time.Sleep(300 * time.Millisecond)
	_, err = kv.Lock(ctx, s, "k", time.Minute)
	require.ErrorIs(t, err, kv.ErrLocked, "held past the first ttl")
	require.NoError(t, lock.Unlock(ctx))
	require.ErrorIs(t, lock.Refresh(ctx, time.Minute), kv.ErrLockLost)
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
