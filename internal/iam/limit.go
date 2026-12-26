package iam

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// RateLimited reports that a limit is reached.
type RateLimited struct{ RetryAfter time.Duration }

func (e *RateLimited) Error() string { return "iam: rate limited" }

// Limit allows limit calls per window for one subject of the given kind. It is
// a fixed window, counted in the key-value store and so shared by all nodes.
func (s *Service) Limit(ctx context.Context, kind, subject string, limit int, window time.Duration) error {
	key, rest := s.window(kind, subject, window)
	n, err := s.counts.Incr(ctx, key, 1, window)
	if err != nil {
		return fmt.Errorf("iam: count %s: %w", kind, err)
	}
	if n > int64(limit) {
		return &RateLimited{RetryAfter: rest}
	}
	return nil
}

// window returns the counter of the current window and how long it still lasts.
// Subjects are hashed: they may be phone numbers or addresses.
func (s *Service) window(kind, subject string, window time.Duration) (string, time.Duration) {
	now := s.now()
	index := now.UnixNano() / int64(window)
	end := time.Unix(0, (index+1)*int64(window))
	return fmt.Sprintf("iam:limit:%s:%s:%d", kind, digest(subject), index), end.Sub(now)
}

// Failed sign-ins per account before ErrTooManyAttempts.
const (
	attemptLimit  = 10
	attemptWindow = 15 * time.Minute
)

// attempt reserves one password check for an account before it is made, so
// that parallel guesses cannot pass the limit, and returns how to clear the
// count after a success. It works the same for accounts that do not exist.
func (s *Service) attempt(ctx context.Context, account string) (clear func(), err error) {
	if err := s.Limit(ctx, "password", account, attemptLimit, attemptWindow); err != nil {
		if limited, ok := errors.AsType[*RateLimited](err); ok {
			return nil, &TooMany{limited.RetryAfter}
		}
		return nil, err
	}
	key, _ := s.window("password", account, attemptWindow)
	return func() {
		if err := s.counts.Reset(ctx, key); err != nil {
			s.log.Warn("cannot clear a sign-in counter", "error", err)
		}
	}, nil
}

// TooMany is ErrTooManyAttempts with the time to wait.
type TooMany struct{ RetryAfter time.Duration }

func (e *TooMany) Error() string { return ErrTooManyAttempts.Error() }

// Is makes errors.Is(err, ErrTooManyAttempts) true.
func (e *TooMany) Is(target error) bool { return target == ErrTooManyAttempts }
