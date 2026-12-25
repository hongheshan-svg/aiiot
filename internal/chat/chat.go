// Package chat is what app users see of the conversations of their devices.
//
// A conversation belongs to the account that owned the device when it took
// place. It is seen by those who are bound to the device while that account is
// its owner: the owner and, once there are any, members. A new owner never sees
// the conversations of an earlier one.
//
// Every method needs a context bound to the tenant. ent's not-found error means
// that there is nothing the user may see.
package chat

import (
	"context"
	"fmt"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatsession"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
)

// Service is safe for concurrent use.
type Service struct {
	Store *store.Store
	Trash blobtrash.Bin
}

// access is how a user stands towards a device.
type access struct {
	// owner of the device, uuid.Nil when it has none.
	owner uuid.UUID
}

func (s *Service) access(ctx context.Context, userID, deviceID uuid.UUID) (access, error) {
	c := s.Store.Client(ctx)
	own, err := c.DeviceBinding.Query().
		Where(devicebinding.UserID(userID), devicebinding.DeviceID(deviceID)).Only(ctx)
	if err != nil {
		return access{}, err
	}
	if own.Role == devicebinding.RoleOwner {
		return access{owner: userID}, nil
	}
	owner, err := c.DeviceBinding.Query().
		Where(devicebinding.DeviceID(deviceID), devicebinding.RoleEQ(devicebinding.RoleOwner)).Only(ctx)
	if ent.IsNotFound(err) {
		return access{}, nil
	}
	if err != nil {
		return access{}, err
	}
	return access{owner: owner.UserID}, nil
}

// List returns the conversations of a device of the user, newest first, after
// the id after, with their characters.
func (s *Service) List(ctx context.Context, userID, deviceID, after uuid.UUID, limit int) ([]*ent.ChatSession, error) {
	a, err := s.access(ctx, userID, deviceID)
	if err != nil || a.owner == uuid.Nil {
		return nil, err
	}
	q := s.Store.Client(ctx).ChatSession.Query().
		Where(chatsession.DeviceID(deviceID), chatsession.UserID(a.owner))
	if after != uuid.Nil {
		q.Where(chatsession.IDLT(after))
	}
	return q.WithAgent().Order(chatsession.ByID(sql.OrderDesc())).Limit(limit).All(ctx)
}

// Get returns one conversation with its character, and whether the user owns
// its device.
func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (*ent.ChatSession, bool, error) {
	session, err := s.Store.Client(ctx).ChatSession.Query().Where(chatsession.ID(id)).WithAgent().Only(ctx)
	if err != nil {
		return nil, false, err
	}
	a, err := s.access(ctx, userID, session.DeviceID)
	if err != nil {
		return nil, false, err
	}
	if session.UserID == nil || *session.UserID != a.owner {
		// The same error as for a conversation that does not exist.
		_, err = s.Store.Client(ctx).ChatSession.Query().Where(chatsession.ID(uuid.Nil)).Only(ctx)
		return nil, false, err
	}
	return session, a.owner == userID, nil
}

// Messages lists the messages of a conversation that Get has returned, oldest
// first, after the id after.
func (s *Service) Messages(ctx context.Context, sessionID, after uuid.UUID, limit int) ([]*ent.ChatMessage, error) {
	q := s.Store.Client(ctx).ChatMessage.Query().Where(chatmessage.SessionID(sessionID))
	if after != uuid.Nil {
		q.Where(chatmessage.IDGT(after))
	}
	return q.Order(chatmessage.ByID()).Limit(limit).All(ctx)
}

// Delete removes a conversation that Get has returned, with its messages and
// recordings. Whether the user may is for the caller to check.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	var keys []string
	err := s.Store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		var err error
		keys, err = c.ChatMessage.Query().
			Where(chatmessage.SessionID(id), chatmessage.AudioKeyNotNil()).Select(chatmessage.FieldAudioKey).Strings(ctx)
		if err != nil {
			return err
		}
		if err := s.Trash.Discard(ctx, keys...); err != nil {
			return err
		}
		// The messages go with the session.
		_, err = c.ChatSession.Delete().Where(chatsession.ID(id)).Exec(ctx)
		return err
	})
	if err != nil {
		return fmt.Errorf("chat: delete: %w", err)
	}
	s.Trash.Empty(ctx, keys...)
	return nil
}

// Forget deletes every conversation of a user, inside the caller's transaction,
// and returns the object keys of the recordings, which it has discarded: empty
// the trash of them once the transaction has been committed.
func (s *Service) Forget(ctx context.Context, userID uuid.UUID) ([]string, error) {
	c := s.Store.Client(ctx)
	keys, err := c.ChatMessage.Query().Where(chatmessage.AudioKeyNotNil(),
		chatmessage.HasSessionWith(chatsession.UserID(userID))).Select(chatmessage.FieldAudioKey).Strings(ctx)
	if err != nil {
		return nil, fmt.Errorf("chat: list recordings: %w", err)
	}
	if err := s.Trash.Discard(ctx, keys...); err != nil {
		return nil, err
	}
	if _, err := c.ChatSession.Delete().Where(chatsession.UserID(userID)).Exec(ctx); err != nil {
		return nil, fmt.Errorf("chat: forget: %w", err)
	}
	return keys, nil
}
