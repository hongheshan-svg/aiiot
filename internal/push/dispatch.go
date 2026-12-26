package push

import (
	"context"
	"errors"
	"sync"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushdelivery"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushevent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushphone"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushqueue"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/refreshtoken"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// parallel is how many users are served at once.
const parallel = 8

// Dispatch does one pass over what is due: the events of the outbox, then the
// users who have something to get. Any number of workers may run it.
func (s *Service) Dispatch(ctx context.Context) error {
	all := tenancy.Bypass(ctx, tenancy.Background)
	c, now := s.store.Client(all), s.clock()
	events, err := c.PushEvent.Query().Where(pushevent.Pending(true), pushevent.DueAtLTE(now),
		pushevent.Or(pushevent.ClaimedUntilIsNil(), pushevent.ClaimedUntilLT(now))).
		Order(pushevent.ByDueAt()).Limit(batchLimit).All(all)
	if err != nil {
		return err
	}
	var failed []error
	for _, ev := range events {
		if err := s.resolve(tenancy.WithTenant(all, ev.TenantID), ev.ID); err != nil {
			failed = append(failed, err)
		}
	}
	now = s.clock()
	queues, err := c.PushQueue.Query().Where(pushqueue.DueAtLTE(now),
		pushqueue.Or(pushqueue.ClaimedUntilIsNil(), pushqueue.ClaimedUntilLT(now))).
		Order(pushqueue.ByDueAt()).Limit(batchLimit).All(all)
	if err != nil {
		return errors.Join(append(failed, err)...)
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, parallel)
	for _, q := range queues {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			if err := s.serve(tenancy.WithTenant(all, q.TenantID), q.ID, q.UserID); err != nil {
				mu.Lock()
				defer mu.Unlock()
				failed = append(failed, err)
			}
		})
	}
	wg.Wait()
	return errors.Join(failed...)
}

// Clean removes what is finished and older than the retention, and the phones
// whose sign-in is over.
func (s *Service) Clean(ctx context.Context) error {
	all := tenancy.Bypass(ctx, tenancy.Background)
	c, now := s.store.Client(all), s.clock()
	before := now.Add(-s.cfg.Retention)
	_, err1 := c.PushEvent.Delete().Where(pushevent.Pending(false), pushevent.CreatedAtLT(before)).Exec(all)
	_, err2 := c.PushDelivery.Delete().Where(pushdelivery.StatusNEQ(pushdelivery.StatusPending),
		pushdelivery.UpdatedAtLT(before)).Exec(all)
	_, err3 := c.PushQueue.Delete().Where(pushqueue.DueAtIsNil(), pushqueue.UpdatedAtLT(before)).Exec(all)
	return errors.Join(err1, err2, err3, s.forgetSignedOut(all))
}

// forgetSignedOut removes, a few thousand at a time, the phones of sign-ins
// that have expired or been revoked.
func (s *Service) forgetSignedOut(ctx context.Context) error {
	after := uuid.Nil
	for {
		c := s.store.Client(ctx)
		phones, err := c.PushPhone.Query().Where(pushphone.IDGT(after)).Order(ent.Asc(pushphone.FieldID)).
			Limit(batchLimit).All(ctx)
		if err != nil || len(phones) == 0 {
			return err
		}
		sessions := make([]uuid.UUID, len(phones))
		for i, p := range phones {
			sessions[i] = p.SessionID
		}
		live, err := s.liveSessions(ctx, sessions)
		if err != nil {
			return err
		}
		var gone []uuid.UUID
		for _, p := range phones {
			if !live[p.SessionID] {
				gone = append(gone, p.ID)
			}
		}
		if len(gone) > 0 {
			// Only if it has not been registered again meanwhile.
			if _, err := c.PushPhone.Delete().Where(pushphone.IDIn(gone...),
				pushphone.UpdatedAtLT(s.clock().Add(-lease))).Exec(ctx); err != nil {
				return err
			}
		}
		after = phones[len(phones)-1].ID
	}
}

// liveSessions says which sign-ins still hold.
func (s *Service) liveSessions(ctx context.Context, sessions []uuid.UUID) (map[uuid.UUID]bool, error) {
	var rows []struct {
		FamilyID uuid.UUID `json:"family_id"`
	}
	if err := s.store.Client(ctx).RefreshToken.Query().Where(refreshtoken.FamilyIDIn(sessions...),
		refreshtoken.RevokedAtIsNil(), refreshtoken.ExpiresAtGT(s.clock())).
		Select(refreshtoken.FieldFamilyID).Scan(ctx, &rows); err != nil {
		return nil, err
	}
	out := map[uuid.UUID]bool{}
	for _, r := range rows {
		out[r.FamilyID] = true
	}
	return out, nil
}
