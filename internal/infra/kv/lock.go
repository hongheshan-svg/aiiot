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
	// ErrLockLost is returned by unlock when the lock expired before it was
	// released, so another holder may have run at the same time.
	ErrLockLost = errors.New("kv: lock expired before unlock")
)

// Lock takes the lock named key without waiting. It is released by unlock or
// after ttl, which must be positive and longer than the protected work: the
// lock is not renewed.
func Lock(ctx context.Context, s Store, key string, ttl time.Duration) (unlock func(context.Context) error, err error) {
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
	return func(ctx context.Context) error {
		ok, err := s.CompareAndDelete(ctx, key, token)
		if err != nil {
			return fmt.Errorf("kv: unlock %q: %w", key, err)
		}
		if !ok {
			return ErrLockLost
		}
		return nil
	}, nil
}
