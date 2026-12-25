package iam

// Refresh tokens. App users and console accounts keep theirs in two tables;
// the rules are written once against refreshTable.

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type refreshRow struct {
	id, family, owner uuid.UUID
	expires           time.Time
	used, revoked     *time.Time
}

type refreshTable interface {
	// find returns nil when there is no such token.
	find(ctx context.Context, hash string) (*refreshRow, error)
	// hold locks a row that is not revoked, and reports whether there is one.
	hold(ctx context.Context, id uuid.UUID, now time.Time) (bool, error)
	markUsed(ctx context.Context, id uuid.UUID, now time.Time) error
	insert(ctx context.Context, hash string, family, owner uuid.UUID, expires time.Time, c Client) error
	// revoke revokes what is not yet revoked of one family and returns how
	// many rows that were.
	revoke(ctx context.Context, family uuid.UUID, now time.Time) (int, error)
}

const maxUserAgent = 256

// newSecret returns 256 random bits in a URL-safe spelling.
func newSecret() string {
	b := make([]byte, 32)
	rand.Read(b) // never fails
	return base64.RawURLEncoding.EncodeToString(b)
}

// startSession stores the first refresh token of a new sign-in.
func (s *Service) startSession(ctx context.Context, t refreshTable, prefix string, owner uuid.UUID, c Client) (token string, family uuid.UUID, err error) {
	family = uuid.Must(uuid.NewV7())
	token = prefix + newSecret()
	err = t.insert(ctx, digest(token), family, owner, s.utc().Add(RefreshTTL), c)
	return token, family, err
}

// revokeFamily ends one sign-in. The second pass catches a successor that a
// rotation running at the same time committed while the first one waited.
func (s *Service) revokeFamily(ctx context.Context, t refreshTable, family uuid.UUID) error {
	for range 2 {
		if _, err := t.revoke(ctx, family, s.utc()); err != nil {
			return fmt.Errorf("iam: revoke a session: %w", err)
		}
	}
	return nil
}

// usable returns the row of a presented token if it may be exchanged. A token
// used longer ago than the grace period is being replayed: that revokes its
// family, and theft reports it.
func (s *Service) usable(ctx context.Context, t refreshTable, token string) (row *refreshRow, theft bool, err error) {
	row, err = t.find(ctx, digest(token))
	if err != nil {
		return nil, false, fmt.Errorf("iam: find a refresh token: %w", err)
	}
	now := s.utc()
	switch {
	case row == nil || row.revoked != nil || !now.Before(row.expires):
		return nil, false, ErrRefreshInvalid
	case row.used != nil && now.Sub(*row.used) > ReuseGrace:
		if err := s.revokeFamily(ctx, t, row.family); err != nil {
			return nil, false, err
		}
		return row, true, ErrRefreshInvalid
	}
	return row, false, nil
}

// rotate exchanges a usable token for its successor.
func (s *Service) rotate(ctx context.Context, t refreshTable, prefix string, row *refreshRow, c Client) (string, error) {
	token := prefix + newSecret()
	err := s.tx(ctx, func(ctx context.Context) error {
		now := s.utc()
		live, err := t.hold(ctx, row.id, now)
		if err != nil {
			return err
		}
		if !live { // revoked meanwhile
			return ErrRefreshInvalid
		}
		if err := t.markUsed(ctx, row.id, now); err != nil {
			return err
		}
		return t.insert(ctx, digest(token), row.family, row.owner, now.Add(RefreshTTL), c)
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

func clip(s string, n int) string {
	if len(s) > n {
		s = s[:n]
	}
	return toValidUTF8(s)
}
