package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/deviceshadow"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/telemetrystate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/schema"
)

// applyAttempts is how often an update is tried against other writers.
const applyAttempts = 10

// errConflict: somebody else has written in between.
var errConflict = errors.New("telemetry: concurrent update")

// Changes is what a Record did: the alarms that it raised and cleared, and
// whether the reports may go into the history, see Keeps.
type Changes struct {
	Raised, Cleared int
	decided         bool
	since           *time.Time
}

// Keeps reports whether a report that the server received at that time is one of
// the device as it now is held and placed, so that its samples are to be stored.
// False when Record refused the reporter or failed before it knew.
func (c Changes) Keeps(received time.Time) bool {
	return c.decided && (c.since == nil || !received.Before(*c.since))
}

// Record records those values of one device that are not older than the latest
// known, and evaluates the alarm rules of its product on them, in one
// transaction. Writers for the same device take turns on the version of its
// state, so that the alarms follow the latest values. When the rules cannot be
// read, the values are recorded all the same, and the error says so.
//
// It shares the lock on the device row, which a change of hands takes alone, so
// that neither runs during the other; values that the server received before the
// present holding of the device began are dropped, as are those of a device that
// is no more and those of a reporter that is not device.Via, the gateway that
// the device is now behind. The samples of a report follow the same decision,
// so Record is called first, with no values if there are none. Locks are taken in the order of internal/device (see hands.go):
// the device, its state, its shadow, its alarms.
func Record(ctx context.Context, s *store.Store, rules *RuleCache, device core.DeviceRef, values []Current) (Changes, error) {
	var err error
	for range applyAttempts {
		var list []*ent.AlarmRule
		var rulesErr error
		if len(values) > 0 {
			list, rulesErr = rules.of(ctx, device.ProductID)
		}
		var changes Changes
		err = s.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
			changes = Changes{}
			held, err := store.Share(s, c.Device.Query().Where(entdevice.ID(device.DeviceID))).
				Select(entdevice.FieldID, entdevice.FieldHeldSince, entdevice.FieldParentID).Only(ctx)
			if ent.IsNotFound(err) {
				return nil
			}
			if err != nil {
				return err
			}
			// A gateway that the device has left no longer speaks for it, and
			// neither does a connection of its own once it is behind one.
			if parent := held.ParentID; parent == nil && device.Via != uuid.Nil || parent != nil && *parent != device.Via {
				return nil
			}
			changes.decided, changes.since = true, held.HeldSince
			current := values
			if since := held.HeldSince; since != nil {
				current = nil
				for _, v := range values {
					if !v.received.Before(*since) {
						current = append(current, v)
					}
				}
			}
			accepted, err := record(ctx, c, device, current)
			if err != nil || len(accepted) == 0 {
				return err
			}
			changed, err := evaluate(ctx, c, list, device, accepted)
			changes.Raised, changes.Cleared = changed.Raised, changed.Cleared
			return err
		})
		switch {
		case err == nil:
			if rulesErr != nil {
				return changes, fmt.Errorf("telemetry: read the alarm rules: %w", rulesErr)
			}
			return changes, nil
		case errors.Is(err, errConflict) || store.IsDuplicate(err):
		case store.IsBadReference(err):
			rules.forget(device.ProductID) // a rule, or the device, is gone
		default:
			return Changes{}, fmt.Errorf("telemetry: record: %w", err)
		}
	}
	return Changes{}, fmt.Errorf("telemetry: record: gave up: %w", err)
}

// compact removes the spaces that a database may have added to stored JSON.
func compact(raw json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return raw
	}
	return b.Bytes()
}

// record puts the newer values into the state and the shadow of the device, and
// returns them in their order.
func record(ctx context.Context, c *ent.Client, device core.DeviceRef, values []Current) ([]Current, error) {
	state, err := c.TelemetryState.Query().Where(telemetrystate.DeviceID(device.DeviceID)).Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return nil, err
	}
	at := map[string]schema.PropertyState{}
	if state != nil {
		maps.Copy(at, state.Properties)
	}
	var accepted []Current
	latest := map[string]json.RawMessage{}
	for _, v := range values {
		ms := v.at.UnixMilli()
		if old, ok := at[v.property]; ok && ms < old.AtMs {
			continue
		}
		at[v.property] = schema.PropertyState{AtMs: ms, ReceivedMs: v.received.UnixMilli(), Quality: string(v.quality)}
		latest[v.property] = v.value.raw
		accepted = append(accepted, v)
	}
	if len(accepted) == 0 {
		return nil, nil
	}

	// This write comes first: it locks the row, so that what is read after it
	// does not change before the commit.
	if state == nil {
		err = c.TelemetryState.Create().SetDeviceID(device.DeviceID).SetProperties(at).Exec(ctx)
	} else {
		var n int
		n, err = c.TelemetryState.Update().
			Where(telemetrystate.ID(state.ID), telemetrystate.Version(state.Version)).
			SetProperties(at).SetVersion(state.Version + 1).Save(ctx)
		if err == nil && n == 0 {
			err = errConflict
		}
	}
	if err != nil {
		return nil, err
	}

	shadow, err := c.DeviceShadow.Query().Where(deviceshadow.DeviceID(device.DeviceID)).Only(ctx)
	if ent.IsNotFound(err) {
		return accepted, c.DeviceShadow.Create().SetDeviceID(device.DeviceID).SetReported(latest).Exec(ctx)
	}
	if err != nil {
		return nil, err
	}
	reported := map[string]json.RawMessage{}
	maps.Copy(reported, shadow.Reported)
	changed := false
	for id, v := range latest {
		if old, ok := reported[id]; !ok || !bytes.Equal(compact(old), compact(v)) {
			reported[id], changed = v, true
		}
	}
	failed, forgot := outlived(shadow.Failed, latest, accepted)
	if !changed && !forgot {
		return accepted, nil
	}
	n, err := c.DeviceShadow.Update().
		Where(deviceshadow.ID(shadow.ID), deviceshadow.Version(shadow.Version)).
		SetReported(reported).SetFailed(failed).SetVersion(shadow.Version + 1).Save(ctx)
	if err == nil && n == 0 {
		err = errConflict
	}
	return accepted, err
}

// outlived returns the failed changes without those that a report has ended for
// good: of a property that is reported with a time after the failure, or with
// another value than at the failure, whatever the time the device gives it.
// Were the entry left, it would show again once the value came back to what it
// was then.
func outlived(failed map[string]schema.FailedChange, latest map[string]json.RawMessage,
	accepted []Current) (map[string]schema.FailedChange, bool) {
	out := map[string]schema.FailedChange{}
	maps.Copy(out, failed)
	forgot := false
	for _, v := range accepted {
		f, ok := out[v.property]
		if !ok {
			continue
		}
		if v.at.After(f.At) || f.Was == nil || !device.SameValue(latest[v.property], f.Was) {
			delete(out, v.property)
			forgot = true
		}
	}
	return out, forgot
}
