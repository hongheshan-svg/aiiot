package iam

import (
	"context"
	"fmt"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/auditlog"
)

// AuditFilter narrows the audit log; a zero field matches everything.
type AuditFilter struct {
	ActorType  string
	ActorID    uuid.UUID
	Action     string
	TargetType string
	TargetID   string
	Outcome    string
	// From is included, To is not.
	From, To time.Time
}

// AuditEntries lists up to limit entries of the tenant ctx is bound to, newest
// first, before the id before unless that is uuid.Nil.
func (s *Service) AuditEntries(ctx context.Context, f AuditFilter, before uuid.UUID, limit int) ([]*ent.AuditLog, error) {
	q := s.store.Client(ctx).AuditLog.Query().Order(auditlog.ByID(sql.OrderDesc())).Limit(limit)
	if before != uuid.Nil {
		q.Where(auditlog.IDLT(before))
	}
	if f.ActorType != "" {
		q.Where(auditlog.ActorTypeEQ(auditlog.ActorType(f.ActorType)))
	}
	if f.ActorID != uuid.Nil {
		q.Where(auditlog.ActorID(f.ActorID.String()))
	}
	if f.Action != "" {
		q.Where(auditlog.Action(f.Action))
	}
	if f.TargetType != "" {
		q.Where(auditlog.TargetType(f.TargetType))
	}
	if f.TargetID != "" {
		q.Where(auditlog.TargetID(f.TargetID))
	}
	if f.Outcome != "" {
		q.Where(auditlog.OutcomeEQ(auditlog.Outcome(f.Outcome)))
	}
	if !f.From.IsZero() {
		q.Where(auditlog.CreatedAtGTE(f.From))
	}
	if !f.To.IsZero() {
		q.Where(auditlog.CreatedAtLT(f.To))
	}
	out, err := q.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("iam: read the audit log: %w", err)
	}
	return out, nil
}
