package firmware

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otarecord"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// sweepBatch bounds one sweep; the next one takes the rest.
const sweepBatch = 500

// SweepInterval is how often a node should sweep, at least every, for the
// limits to be kept reasonably.
func (s *Service) SweepInterval(every time.Duration) time.Duration {
	return max(min(every, s.o.AttemptTimeout/2, s.o.PendingTimeout/2), 100*time.Millisecond)
}

// Sweep fails the upgrades that have run out of time: an offer after which
// neither the version nor a word came, a restart after which the device did not
// ask again, and one the device never came for. ctx bypasses the tenant
// binding. Several nodes may sweep at once.
func (s *Service) Sweep(ctx context.Context) (int, error) {
	now := s.now()
	stale := otarecord.Or(
		otarecord.And(otarecord.StatusIn(otarecord.StatusOffered, otarecord.StatusDownloading),
			otarecord.OfferedAtLT(now.Add(-s.o.AttemptTimeout))),
		otarecord.And(otarecord.StatusEQ(otarecord.StatusPending), otarecord.AwaitingRestart(true),
			otarecord.RestartedAtLT(now.Add(-s.o.AttemptTimeout))),
		otarecord.And(otarecord.StatusEQ(otarecord.StatusPending), otarecord.RequestedAtLT(now.Add(-s.o.PendingTimeout))),
	)
	rows, err := s.store.Client(ctx).OTARecord.Query().Where(otarecord.Open(true), stale).Limit(sweepBatch).All(ctx)
	if err != nil {
		return 0, fmt.Errorf("firmware: sweep: %w", err)
	}
	total := 0
	campaigns := map[uuid.UUID]uuid.UUID{} // by id, the tenant
	for _, r := range rows {
		code := codeNoReturn
		switch {
		case r.Status == otarecord.StatusPending && r.AwaitingRestart:
			code = codeNoRestart
		case r.Status == otarecord.StatusPending:
			code = codeExpired
		}
		status, failures := otarecord.StatusFailed, 1
		if r.Status == otarecord.StatusPending && waiting(r.Error) {
			// Never offered for want of an encrypted link: not a failure.
			status, failures, code = otarecord.StatusCancelled, 0, r.Error
		}
		of := tenancy.WithTenant(ctx, r.TenantID)
		if r.Status != otarecord.StatusPending && r.Force && r.FetchedAt != nil && sameVersion(r.FromVersion, r.ToVersion) {
			// Fetched whole, and no word: nobody knows how it went.
			status, failures, code = otarecord.StatusUnverified, 0, ""
		}
		// Only if it is still as it was read.
		n, err := s.store.Client(of).OTARecord.Update().
			Where(otarecord.ID(r.ID), otarecord.Open(true), otarecord.StatusEQ(r.Status), stale).
			SetStatus(status).SetOpen(false).SetError(code).AddFailures(failures).SetFinishedAt(now).
			SetAwaitingRestart(false).Save(of)
		if err != nil {
			return total, fmt.Errorf("firmware: sweep: %w", err)
		}
		total += n
		if n > 0 && r.CampaignID != nil {
			campaigns[*r.CampaignID] = r.TenantID
		}
	}
	for id, tenant := range campaigns {
		s.autoPause(tenancy.WithTenant(ctx, tenant), &id)
	}
	return total, nil
}
