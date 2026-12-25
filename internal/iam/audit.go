package iam

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/auditlog"
)

// The kinds of actors of the audit log.
const (
	ActorAdmin  = "admin"
	ActorUser   = "user"
	ActorSystem = "system"
)

// Event is one entry of the audit log: who did what to which, from where, and
// whether it succeeded. Nothing in it may be a secret, and Detail holds no
// password, code or token.
type Event struct {
	ActorType  string
	ActorID    uuid.UUID // uuid.Nil when unknown
	Action     string    // such as "account.create"
	TargetType string
	TargetID   uuid.UUID
	IP         string
	Failed     bool
	Detail     map[string]any
}

// Audit appends to the log of the tenant ctx is bound to, or, under a bypass,
// to that of the platform. Inside a transaction it is part of it, so that a
// change and its entry are written together.
func (s *Service) Audit(ctx context.Context, e Event) error {
	return audit(ctx, s.store, e)
}

func audit(ctx context.Context, st *store.Store, e Event) error {
	id := func(u uuid.UUID) string {
		if u == uuid.Nil {
			return ""
		}
		return u.String()
	}
	c := st.Client(ctx).AuditLog.Create().SetActorType(auditlog.ActorType(e.ActorType)).SetActorID(id(e.ActorID)).
		SetAction(e.Action).SetTargetType(e.TargetType).SetTargetID(id(e.TargetID)).SetIP(e.IP)
	if e.Failed {
		c.SetOutcome(auditlog.OutcomeFailure)
	}
	if e.Detail != nil {
		c.SetDetail(e.Detail)
	}
	if err := c.Exec(ctx); err != nil {
		return fmt.Errorf("iam: write the audit log: %w", err)
	}
	return nil
}
