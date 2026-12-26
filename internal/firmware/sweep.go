package firmware

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otacampaign"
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
// ask again, and one the device never came for. Of a campaign, only the time in
// which it was offering counts towards the last, and an offer that it stopped
// standing for before the file was fetched is taken back. ctx bypasses the
// tenant binding. Several nodes may sweep at once.
func (s *Service) Sweep(ctx context.Context) (int, error) {
	now := s.now()
	stale := otarecord.Or(
		otarecord.And(otarecord.StatusIn(otarecord.StatusOffered, otarecord.StatusDownloading),
			otarecord.OfferedAtLT(now.Add(-s.o.AttemptTimeout))),
		otarecord.And(otarecord.StatusEQ(otarecord.StatusPending), otarecord.AwaitingRestart(true),
			otarecord.RestartedAtLT(now.Add(-s.o.AttemptTimeout))),
		otarecord.And(otarecord.StatusEQ(otarecord.StatusPending), otarecord.RequestedAtLT(now.Add(-s.o.PendingTimeout)),
			otarecord.Or(otarecord.SourceNEQ(otarecord.SourceCampaign),
				otarecord.HasCampaignWith(otacampaign.StatusNEQ(otacampaign.StatusPaused)))),
	)
	total := 0
	campaigns := map[uuid.UUID]uuid.UUID{} // by id, the tenant
	zones := map[uuid.UUID]string{}        // by tenant
	var after uuid.UUID
	// By pages, so that records which only look stale hold up no others.
	for total < sweepBatch {
		rows, err := s.store.Client(ctx).OTARecord.Query().Where(otarecord.Open(true), otarecord.IDGT(after), stale).
			WithCampaign().Order(ent.Asc(otarecord.FieldID)).Limit(sweepBatch).All(ctx)
		if err != nil {
			return total, fmt.Errorf("firmware: sweep: %w", err)
		}
		for _, r := range rows {
			after = r.ID
			of := tenancy.WithTenant(ctx, r.TenantID)
			var k *ent.OTACampaign // nil for one that somebody started
			if r.Source == otarecord.SourceCampaign {
				k = r.Edges.Campaign
			}
			zone, known := zones[r.TenantID]
			if k != nil && !known {
				t, err := s.store.Client(of).Tenant.Get(of, r.TenantID)
				if err != nil {
					return total, fmt.Errorf("firmware: sweep: %w", err)
				}
				zone, zones[r.TenantID] = t.Timezone, t.Timezone
			}
			code := codeNoReturn
			switch {
			case r.Status != otarecord.StatusPending:
				if k != nil && r.FetchedAt == nil && r.OfferedAt != nil && (k.Status != otacampaign.StatusRunning ||
					openTime(k, zone, *r.OfferedAt, r.OfferedAt.Add(s.o.AttemptTimeout), s.o.AttemptTimeout) < s.o.AttemptTimeout) {
					if err := s.takeBack(of, r); err != nil {
						return total, fmt.Errorf("firmware: sweep: %w", err)
					}
					continue
				}
			case r.AwaitingRestart && r.RestartedAt != nil && r.RestartedAt.Before(now.Add(-s.o.AttemptTimeout)):
				code = codeNoRestart
			case k != nil && openTime(k, zone, r.RequestedAt, now, s.o.PendingTimeout) < s.o.PendingTimeout:
				continue
			default:
				code = codeExpired
			}
			status, failures := otarecord.StatusFailed, 1
			if r.Status == otarecord.StatusPending && waiting(r.Error) {
				// Never offered for want of an encrypted link: not a failure.
				status, failures, code = otarecord.StatusCancelled, 0, r.Error
			}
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
		if len(rows) < sweepBatch {
			break
		}
	}
	for id, tenant := range campaigns {
		s.autoPause(tenancy.WithTenant(ctx, tenant), &id)
	}
	return total, nil
}
