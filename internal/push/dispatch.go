package push

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushdelivery"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushevent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushphone"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushqueue"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/refreshtoken"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

const (
	// parallel is how many users a lane serves at once, and tenantParallel how
	// many of them may be of one tenant.
	parallel       = 16
	tenantParallel = 8
)

// lane is one of the two ways through: that of the critical alarms and that of
// the rest.
type lane struct {
	slots chan struct{}

	mu      sync.Mutex
	busy    map[uuid.UUID]bool // queues listed and not yet served
	tenants map[uuid.UUID]chan struct{}
}

func newLane() *lane {
	return &lane{slots: make(chan struct{}, parallel), busy: map[uuid.UUID]bool{}, tenants: map[uuid.UUID]chan struct{}{}}
}

// claim notes a queue as in hand, if it is not already.
func (l *lane) claim(queue uuid.UUID) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.busy[queue] {
		return false
	}
	l.busy[queue] = true
	return true
}

func (l *lane) free(queue uuid.UUID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.busy, queue)
}

func (l *lane) tenant(id uuid.UUID) chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.tenants[id] == nil {
		l.tenants[id] = make(chan struct{}, tenantParallel)
	}
	return l.tenants[id]
}

// Pass is one pass of a lane. The users it took up are served after it has
// returned.
type Pass struct {
	log  *slog.Logger
	ctx  context.Context
	wg   sync.WaitGroup
	mu   sync.Mutex
	errs []error
}

func (p *Pass) fail(err error) {
	if err == nil {
		return
	}
	if p.ctx.Err() == nil {
		p.log.Warn("could not push alarms", "error", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.errs = append(p.errs, err)
}

// Wait waits for the users of the pass and returns what failed.
func (p *Pass) Wait() error {
	p.wg.Wait()
	p.mu.Lock()
	defer p.mu.Unlock()
	return errors.Join(p.errs...)
}

// Dispatch does one pass of both lanes, the critical alarms first, and waits
// for it. Any number of workers may run it.
func (s *Service) Dispatch(ctx context.Context) error {
	err := s.Urgent(ctx).Wait()
	return errors.Join(err, s.Rest(ctx).Wait())
}

// Urgent turns the events of critical alarms into deliveries and begins to
// serve the users who have a critical one waiting.
func (s *Service) Urgent(ctx context.Context) *Pass {
	p := &Pass{log: s.log, ctx: ctx}
	p.fail(s.events(ctx, true))
	p.fail(s.queues(ctx, s.urgent, p, s.urgentTenants, s.urgentQueues))
	return p
}

// Rest does the same for everything else that is due.
func (s *Service) Rest(ctx context.Context) *Pass {
	p := &Pass{log: s.log, ctx: ctx}
	p.fail(s.events(ctx, false))
	p.fail(s.queues(ctx, s.rest, p, s.dueTenants, s.dueQueues))
	return p
}

type tenantRow struct {
	TenantID uuid.UUID `json:"tenant_id"`
}

// events works off the outbox. Each tenant with something due gets a part of
// the pass, and they take turns.
func (s *Service) events(ctx context.Context, critical bool) error {
	all := tenancy.Bypass(ctx, tenancy.Background)
	now := s.clock()
	severe := pushevent.HasAlarmWith(alarm.SeverityEQ(alarm.SeverityCritical))
	if !critical {
		severe = pushevent.Not(severe)
	}
	due := []predicate.PushEvent{pushevent.Pending(true), pushevent.DueAtLTE(now), severe,
		pushevent.Or(pushevent.ClaimedUntilIsNil(), pushevent.ClaimedUntilLT(now))}
	var tenants []tenantRow
	if err := s.store.Client(all).PushEvent.Query().Where(due...).GroupBy(pushevent.FieldTenantID).
		Scan(all, &tenants); err != nil {
		return err
	}
	var failed []error
	lists := make([][]*ent.PushEvent, len(tenants))
	for i, t := range tenants {
		bound := tenancy.WithTenant(all, t.TenantID)
		list, err := s.store.Client(bound).PushEvent.Query().Where(due...).Order(pushevent.ByDueAt()).
			Limit(max(batchLimit/len(tenants), 1)).All(bound)
		failed, lists[i] = append(failed, err), list
	}
	for turn, more := 0, true; more; turn++ {
		more = false
		for _, list := range lists {
			if turn < len(list) && ctx.Err() == nil {
				more = true
				failed = append(failed, s.resolve(tenancy.WithTenant(all, list[turn].TenantID), list[turn].ID, critical))
			}
		}
	}
	return errors.Join(failed...)
}

// queues begins to serve the users of a lane, each tenant on its own.
func (s *Service) queues(ctx context.Context, l *lane, p *Pass,
	tenants func(context.Context) ([]tenantRow, error),
	list func(ctx context.Context, limit int) ([]*ent.PushQueue, error)) error {
	all := tenancy.Bypass(ctx, tenancy.Background)
	due, err := tenants(all)
	if err != nil {
		return err
	}
	var failed []error
	for _, t := range due {
		bound := tenancy.WithTenant(all, t.TenantID)
		found, err := list(bound, batchLimit)
		if err != nil {
			failed = append(failed, err)
			continue
		}
		found = slices.DeleteFunc(found, func(q *ent.PushQueue) bool { return !l.claim(q.ID) })
		if len(found) == 0 {
			continue
		}
		p.wg.Add(1)
		s.running.Add(1)
		go func(own chan struct{}) {
			defer s.running.Done()
			defer p.wg.Done()
			for i, q := range found {
				select {
				case own <- struct{}{}:
				case <-ctx.Done():
				}
				if ctx.Err() == nil {
					select {
					case l.slots <- struct{}{}:
					case <-ctx.Done():
					}
				}
				if ctx.Err() != nil {
					for _, left := range found[i:] {
						l.free(left.ID)
					}
					return
				}
				p.wg.Add(1)
				s.running.Add(1)
				go func() {
					defer s.running.Done()
					defer p.wg.Done()
					defer func() { <-l.slots; <-own; l.free(q.ID) }()
					p.fail(s.serve(bound, q.ID, q.UserID))
				}()
			}
		}(l.tenant(t.TenantID))
	}
	return errors.Join(failed...)
}

// free is what may be claimed of the queues.
func freeQueue(now time.Time) []predicate.PushQueue {
	return []predicate.PushQueue{pushqueue.DueAtLTE(now),
		pushqueue.Or(pushqueue.ClaimedUntilIsNil(), pushqueue.ClaimedUntilLT(now))}
}

func (s *Service) dueTenants(ctx context.Context) ([]tenantRow, error) {
	var out []tenantRow
	err := s.store.Client(ctx).PushQueue.Query().Where(freeQueue(s.clock())...).GroupBy(pushqueue.FieldTenantID).
		Scan(ctx, &out)
	return out, err
}

func (s *Service) dueQueues(ctx context.Context, limit int) ([]*ent.PushQueue, error) {
	return s.store.Client(ctx).PushQueue.Query().Where(freeQueue(s.clock())...).Order(pushqueue.ByDueAt()).
		Limit(limit).All(ctx)
}

// urgentDeliveries are the critical ones that are due.
func urgentDeliveries(now time.Time) []predicate.PushDelivery {
	return []predicate.PushDelivery{pushdelivery.StatusEQ(pushdelivery.StatusPending), pushdelivery.DueAtLTE(now),
		pushdelivery.HasAlarmWith(alarm.SeverityEQ(alarm.SeverityCritical))}
}

func (s *Service) urgentTenants(ctx context.Context) ([]tenantRow, error) {
	var out []tenantRow
	err := s.store.Client(ctx).PushDelivery.Query().Where(urgentDeliveries(s.clock())...).
		GroupBy(pushdelivery.FieldTenantID).Scan(ctx, &out)
	return out, err
}

func (s *Service) urgentQueues(ctx context.Context, limit int) ([]*ent.PushQueue, error) {
	now := s.clock()
	var users []struct {
		UserID uuid.UUID `json:"user_id"`
	}
	if err := s.store.Client(ctx).PushDelivery.Query().Where(urgentDeliveries(now)...).Limit(limit).Unique(true).
		Select(pushdelivery.FieldUserID).Scan(ctx, &users); err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(users))
	for i, u := range users {
		ids[i] = u.UserID
	}
	return s.store.Client(ctx).PushQueue.Query().Where(append(freeQueue(now), pushqueue.UserIDIn(ids...))...).All(ctx)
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
