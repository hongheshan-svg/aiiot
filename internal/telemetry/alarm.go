package telemetry

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarmrule"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushevent"
)

// RuleCache keeps the enabled rules of products for a while, so that an edited
// rule takes effect within maxAge. It is not safe for concurrent use.
type RuleCache struct {
	store  *store.Store
	maxAge time.Duration
	byID   map[uuid.UUID]cachedRules
}

type cachedRules struct {
	rules  []*ent.AlarmRule
	loaded time.Time
}

// NewRuleCache returns an empty cache.
func NewRuleCache(s *store.Store, maxAge time.Duration) *RuleCache {
	return &RuleCache{store: s, maxAge: maxAge, byID: map[uuid.UUID]cachedRules{}}
}

// of returns the enabled rules of a product, at most maxAge old. On failure it
// returns the older ones it has, with the error.
func (c *RuleCache) of(ctx context.Context, product uuid.UUID) ([]*ent.AlarmRule, error) {
	cached, ok := c.byID[product]
	if ok && time.Since(cached.loaded) < c.maxAge {
		return cached.rules, nil
	}
	rules, err := c.store.Client(ctx).AlarmRule.Query().
		Where(alarmrule.ProductID(product), alarmrule.Enabled(true)).All(ctx)
	if err != nil {
		return cached.rules, err
	}
	c.byID[product] = cachedRules{rules, time.Now()}
	return rules, nil
}

func (c *RuleCache) forget(product uuid.UUID) { delete(c.byID, product) }

// raises reports whether v meets the condition of the rule.
func raises(r *ent.AlarmRule, v float64) bool {
	switch r.Comparison {
	case alarmrule.ComparisonGt:
		return v > r.Threshold
	case alarmrule.ComparisonGte:
		return v >= r.Threshold
	case alarmrule.ComparisonLt:
		return v < r.Threshold
	case alarmrule.ComparisonLte:
		return v <= r.Threshold
	}
	return false
}

// clears reports whether v is past the clear threshold, on the good side.
func clears(r *ent.AlarmRule, v float64) bool {
	switch r.Comparison {
	case alarmrule.ComparisonGt, alarmrule.ComparisonGte:
		return v < r.ClearThreshold
	}
	return v > r.ClearThreshold
}

// evaluate applies the rules to the new values of a device, in order, within
// the transaction of c, and returns the alarms it raised and cleared. Values
// without a number, and no value at all, leave things as they are.
func evaluate(ctx context.Context, c *ent.Client, rules []*ent.AlarmRule, device core.DeviceRef, values []Current) (Changes, error) {
	var changes Changes
	for _, r := range rules {
		if r.DeviceID != nil && *r.DeviceID != device.DeviceID {
			continue
		}
		var relevant []Current
		for _, v := range values {
			if v.property == r.Property && v.value.number != nil && (raises(r, *v.value.number) || clears(r, *v.value.number)) {
				relevant = append(relevant, v)
			}
		}
		if len(relevant) == 0 {
			continue
		}
		active, err := c.Alarm.Query().Where(alarm.RuleID(r.ID), alarm.DeviceID(device.DeviceID),
			alarm.PropertyEQ(r.Property), alarm.Active(true)).Only(ctx)
		if err != nil && !ent.IsNotFound(err) {
			return changes, err
		}
		dirty := false // active has a count that is not saved yet
		save := func() error {
			if !dirty {
				return nil
			}
			dirty = false
			return c.Alarm.UpdateOneID(active.ID).SetCount(active.Count).SetLastAt(active.LastAt).Exec(ctx)
		}
		for _, v := range relevant {
			n := *v.value.number
			switch {
			case active == nil && raises(r, n):
				active, err = c.Alarm.Create().SetRuleID(r.ID).SetDeviceID(device.DeviceID).SetProperty(r.Property).
					SetSeverity(alarm.Severity(r.Severity)).SetFirstAt(v.at).SetRaisedAt(v.received).SetLastAt(v.at).SetValue(n).Save(ctx)
				if err != nil {
					return changes, err
				}
				// The outbox of the push: in the same transaction, and no more
				// than that, so that raising stays cheap (see internal/push).
				if err := c.PushEvent.Create().SetAlarmID(active.ID).SetStage(pushevent.StageFirst).
					SetDueAt(v.received).Exec(ctx); err != nil {
					return changes, err
				}
				changes.Raised++
			case active != nil && clears(r, n):
				if err := save(); err != nil {
					return changes, err
				}
				if err := c.Alarm.UpdateOneID(active.ID).SetActive(false).SetClearedAt(v.at).Exec(ctx); err != nil {
					return changes, err
				}
				active = nil
				changes.Cleared++
			// The same time again is the same value sent again.
			case active != nil && raises(r, n) && v.at.After(active.LastAt):
				active.Count, active.LastAt, dirty = active.Count+1, v.at, true
			}
		}
		if err := save(); err != nil {
			return changes, err
		}
	}
	return changes, nil
}
