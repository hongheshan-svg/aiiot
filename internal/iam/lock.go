package iam

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
)

// LockUser writes to the row of an active app user, which serializes the
// transactions that call it for the same user until they end: it makes a limit
// per user safe, and nothing is added to an account that is being deleted. c is
// the client of a transaction. ErrTokenInvalid means that there is no such
// active account.
func LockUser(ctx context.Context, c *ent.Client, id uuid.UUID) error {
	n, err := c.EndUser.Update().Where(enduser.ID(id), enduser.StatusEQ(enduser.StatusActive)).
		SetUpdatedAt(time.Now().UTC().Truncate(time.Microsecond)).Save(ctx)
	if err != nil {
		return fmt.Errorf("iam: lock the user: %w", err)
	}
	if n != 1 {
		return ErrTokenInvalid
	}
	return nil
}

// LockUserForErasure is LockUser for deleting an account, which may be done to
// a disabled one too. ErrUserNotFound means that there is no account left.
func LockUserForErasure(ctx context.Context, c *ent.Client, id uuid.UUID) error {
	n, err := c.EndUser.Update().Where(enduser.ID(id), enduser.StatusNEQ(enduser.StatusDeleted)).
		SetUpdatedAt(time.Now().UTC().Truncate(time.Microsecond)).Save(ctx)
	if err != nil {
		return fmt.Errorf("iam: lock the user: %w", err)
	}
	if n != 1 {
		return ErrUserNotFound
	}
	return nil
}
