package chat

// What the console sees of conversations.

import (
	"context"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatsession"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
)

// current keeps the conversations that belong to the account that owns their
// device now. What was said for an earlier owner, or for nobody, is shown to no
// one, also if a deletion has missed it.
func current() predicate.ChatSession {
	return func(s *sql.Selector) {
		b := sql.Table(devicebinding.Table)
		s.Where(sql.Exists(sql.Select(b.C(devicebinding.FieldID)).From(b).Where(sql.And(
			sql.ColumnsEQ(b.C(devicebinding.FieldDeviceID), s.C(chatsession.FieldDeviceID)),
			sql.ColumnsEQ(b.C(devicebinding.FieldUserID), s.C(chatsession.FieldUserID)),
			sql.EQ(b.C(devicebinding.FieldRole), string(devicebinding.RoleOwner)),
		))))
	}
}

// ConsoleFilter narrows conversations; uuid.Nil matches any.
type ConsoleFilter struct {
	Device, User uuid.UUID
}

// ConsoleList lists conversations, newest first, before the id before unless
// that is uuid.Nil, with their characters and devices.
func (s *Service) ConsoleList(ctx context.Context, f ConsoleFilter, before uuid.UUID, limit int) ([]*ent.ChatSession, error) {
	q := s.Store.Client(ctx).ChatSession.Query().Where(current())
	if f.Device != uuid.Nil {
		q.Where(chatsession.DeviceID(f.Device))
	}
	if f.User != uuid.Nil {
		q.Where(chatsession.UserID(f.User))
	}
	if before != uuid.Nil {
		q.Where(chatsession.IDLT(before))
	}
	return q.WithAgent().WithDevice().Order(chatsession.ByID(sql.OrderDesc())).Limit(limit).All(ctx)
}

// ConsoleGet returns one conversation; ent's not-found error means that there
// is none to show.
func (s *Service) ConsoleGet(ctx context.Context, id uuid.UUID) (*ent.ChatSession, error) {
	return s.Store.Client(ctx).ChatSession.Query().Where(chatsession.ID(id), current()).
		WithAgent().WithDevice().Only(ctx)
}
