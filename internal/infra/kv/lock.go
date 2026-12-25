package kv

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"
)

var (
	// ErrLocked is returned by Lock when somebody else holds the lock.
	ErrLocked = errors.New("kv: locked")
	// ErrLockLost is returned by LockHandle methods when the lock is no longer
	// held: it expired, so another holder may be running, or it was unlocked.
	ErrLockLost = errors.New("kv: lock no longer held")
)

// LockHandle is a lock taken by Lock.
type LockHandle struct {
	s     Store
	key   string
	token []byte
}

// Lock takes the lock named key without waiting. It ends with Unlock or after
// ttl, which must be positive; work that may take longer has to call Refresh in
// time.
func Lock(ctx context.Context, s Store, key string, ttl time.Duration) (*LockHandle, error) {
	if ttl <= 0 {
		return nil, ErrInvalidTTL
	}
	token := []byte(rand.Text())
	ok, err := s.SetNX(ctx, key, token, ttl)
	if err != nil {
		return nil, fmt.Errorf("kv: lock %q: %w", key, err)
	}
	if !ok {
		return nil, ErrLocked
	}
	return &LockHandle{s: s, key: key, token: token}, nil
}

// Unlock releases the lock. It returns ErrLockLost when the lock is no longer
// held, and then leaves a successor's lock alone.
func (l *LockHandle) Unlock(ctx context.Context) error {
	ok, err := l.s.CompareAndDelete(ctx, l.key, l.token)
	return l.result("unlock", ok, err)
}

// Refresh makes the lock last for ttl, which must be positive, from now. After
// ErrLockLost the protected work must stop.
func (l *LockHandle) Refresh(ctx context.Context, ttl time.Duration) error {
	if ttl <= 0 {
		return ErrInvalidTTL
	}
	ok, err := l.s.CompareAndExpire(ctx, l.key, l.token, ttl)
	return l.result("refresh lock", ok, err)
}

func (l *LockHandle) result(op string, held bool, err error) error {
	if err != nil {
		return fmt.Errorf("kv: %s %q: %w", op, l.key, err)
	}
	if !held {
		return ErrLockLost
	}
	return nil
}
