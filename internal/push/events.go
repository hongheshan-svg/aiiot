package push

import (
	"bytes"
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushdelivery"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushevent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushqueue"
)

const (
	// lease is how long a worker holds what it has claimed without renewing.
	lease = 2 * time.Minute
	// batchLimit is how much one pass takes up.
	batchLimit = 500
	// criticalPause is the longest wait before a critical alarm is tried
	// again, and before an event that failed is.
	criticalPause = 5 * time.Minute
	// criticalMerge is how long a critical alarm waits for others to go with.
	criticalMerge = 2 * time.Second
	// soonPause is the wait for a phone that changed while it was sent to.
	soonPause = 5 * time.Second
	// finishLimit is what a stopping worker has to write down what it did.
	finishLimit = 5 * time.Second
	// conflictTries is how often an event is expanded at once when the
	// database reports a clash with another worker.
	conflictTries = 6
)

// backoff is the pause before the next of the tries.
func backoff(attempts int) time.Duration {
	return min(time.Minute<<max(min(attempts, 10)-1, 0), time.Hour)
}

// eventBackoff is the pause after an event failed; a critical one is tried
// again within seconds at first.
func eventBackoff(attempts int, critical bool) time.Duration {
	if !critical {
		return min(backoff(attempts), criticalPause)
	}
	switch attempts {
	case 1:
		return 5 * time.Second
	case 2:
		return 15 * time.Second
	case 3:
		return time.Minute
	}
	return criticalPause
}

// resolve turns one event of the outbox into deliveries. ctx is bound to the
// event's tenant.
func (s *Service) resolve(ctx context.Context, id uuid.UUID, critical bool) error {
	c := s.store.Client(ctx)
	now, claim := s.clock(), store.NewID()
	n, err := c.PushEvent.Update().Where(pushevent.ID(id), pushevent.Pending(true), pushevent.DueAtLTE(now),
		pushevent.Or(pushevent.ClaimedUntilIsNil(), pushevent.ClaimedUntilLT(now))).
		SetClaim(claim).SetClaimedUntil(now.Add(lease)).AddAttempts(1).Save(ctx)
	if err != nil || n == 0 {
		return err
	}
	ev, err := c.PushEvent.Query().Where(pushevent.ID(id)).Only(ctx)
	if err == nil {
		// A clash with another worker is over in a moment.
		for try := 1; ; try++ {
			err = s.expand(ctx, ev, claim)
			if err == nil || try == conflictTries || !store.IsConflict(err) && !store.IsDuplicate(err) {
				break
			}
			select {
			case <-ctx.Done():
			case <-time.After(time.Duration(try) * (5*time.Millisecond + rand.N(20*time.Millisecond))):
			}
		}
	}
	if err == nil {
		return nil
	}
	// An event is never given up for an error: nothing it says can cause one,
	// and it ends when it is expanded or its alarm is over or too old.
	attempts := 1
	if ev != nil {
		attempts = ev.Attempts
	}
	ctx, cancel := finishing(ctx)
	defer cancel()
	u := c.PushEvent.Update().Where(pushevent.ID(id), pushevent.Claim(claim)).
		ClearClaim().ClearClaimedUntil().SetDueAt(now.Add(eventBackoff(attempts, critical)))
	return errors.Join(err, u.Exec(ctx))
}

// expand writes down who is to be told. The first push of an alarm goes to the
// owner; the repeat of a critical one to everybody with access.
func (s *Service) expand(ctx context.Context, ev *ent.PushEvent, claim uuid.UUID) error {
	now := s.clock()
	done := func(ctx context.Context, c *ent.Client) error {
		return c.PushEvent.Update().Where(pushevent.ID(ev.ID), pushevent.Claim(claim)).
			SetPending(false).ClearClaim().ClearClaimedUntil().Exec(ctx)
	}
	a, err := s.store.Client(ctx).Alarm.Query().Where(alarm.ID(ev.AlarmID)).Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return err
	}
	if a == nil || !a.Active || a.AcknowledgedAt != nil || now.Sub(a.RaisedAt) > s.cfg.MaxAge {
		if a != nil && a.Active && a.AcknowledgedAt == nil && a.Severity == alarm.SeverityCritical {
			s.drop("event_expired", a.ID)
		}
		return done(ctx, s.store.Client(ctx))
	}
	watchers, err := s.devices.Watchers(ctx, a.DeviceID)
	if err != nil {
		return err
	}
	// One order for everybody, so that two events with the same watchers cannot
	// wait for each other.
	slices.SortFunc(watchers, func(a, b device.Access) int {
		x, y := a.User(), b.User()
		return bytes.Compare(x[:], y[:])
	})
	merge := s.cfg.MergeWindow
	if a.Severity == alarm.SeverityCritical {
		merge = min(merge, criticalMerge)
	}
	rule := ""
	if a.RuleID != nil {
		rule = a.RuleID.String()
	}
	return s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		for _, w := range watchers {
			if a.RaisedAt.Before(w.Since) || ev.Stage == pushevent.StageFirst && !w.Owner() {
				continue
			}
			stage := pushdelivery.Stage(ev.Stage)
			// The queue row first: writing it keeps the sender of this user
			// from concluding that nothing is left while this is uncommitted.
			if err := touchQueue(ctx, c, w.User()); err != nil {
				return err
			}
			have, err := c.PushDelivery.Query().Where(pushdelivery.AlarmID(a.ID), pushdelivery.UserID(w.User()),
				pushdelivery.StageEQ(stage)).Exist(ctx)
			if err != nil || have {
				if err != nil {
					return err
				}
				continue
			}
			due := now.Add(merge)
			if err := c.PushDelivery.Create().SetAlarmID(a.ID).SetUserID(w.User()).SetStage(stage).
				SetRepeatKey(rule + "|" + a.DeviceID.String() + "|" + a.Property).SetDueAt(due).Exec(ctx); err != nil {
				return err
			}
			if err := c.PushQueue.Update().Where(pushqueue.UserID(w.User()),
				pushqueue.Or(pushqueue.DueAtIsNil(), pushqueue.DueAtGT(due))).SetDueAt(due).Exec(ctx); err != nil {
				return err
			}
		}
		if ev.Stage == pushevent.StageFirst && a.Severity == alarm.SeverityCritical {
			have, err := c.PushEvent.Query().Where(pushevent.AlarmID(a.ID), pushevent.StageEQ(pushevent.StageRepeat)).Exist(ctx)
			if err != nil {
				return err
			}
			if !have {
				if err := c.PushEvent.Create().SetAlarmID(a.ID).SetStage(pushevent.StageRepeat).
					SetDueAt(now.Add(s.cfg.RepeatAfter)).Exec(ctx); err != nil {
					return err
				}
			}
		}
		return done(ctx, c)
	})
}

// touchQueue writes the queue row of a user, creating it if there is none. A
// creation that runs into another fails, and the event is tried again.
func touchQueue(ctx context.Context, c *ent.Client, userID uuid.UUID) error {
	n, err := c.PushQueue.Update().Where(pushqueue.UserID(userID)).SetUpdatedAt(time.Now()).Save(ctx)
	if err != nil || n > 0 {
		return err
	}
	return c.PushQueue.Create().SetUserID(userID).Exec(ctx)
}
