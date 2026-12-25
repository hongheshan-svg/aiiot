package downlink

// The desired values of a device are those on their way to it. They are written
// together with the command that takes them there, and must not outlive it: a
// user would wait for a change that nothing will make. What is given up is noted
// in the shadow, so that the user can be told why.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/deviceshadow"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/schema"
)

// shadowAttempts bounds the retries against other writers of a shadow.
const shadowAttempts = 10

// The codes of a Failure for a command that ended without one of its own. The
// others are those recorded for commands.
const (
	ReasonExpired   = "expired"
	ReasonCancelled = "cancelled"
	// ReasonRefused: the device refused without a code that can be recorded.
	ReasonRefused = "refused"
	// ReasonUnknown: the command has been removed before its code was noted.
	ReasonUnknown = "unknown"
)

// Failure is why the last change of a property was given up.
type Failure struct {
	Code string
	At   time.Time
}

// Withdraw takes the values of a command that has ended, or is about to end,
// without success out of the desired values of its device, and notes the
// failure of each. A value stays if it is not the one of this command any more,
// or if another command that is still open carries the property. A command of
// another kind has no values.
//
// The outcome of the command need not be recorded yet: the code of a failure is
// read from the command when it is asked for.
func Withdraw(ctx context.Context, s *store.Store, cmd *ent.PendingCommand) error {
	if cmd.Kind != pendingcommand.KindPropertySet {
		return nil
	}
	var values map[string]json.RawMessage
	if json.Unmarshal(cmd.Arguments, &values) != nil || len(values) == 0 {
		return nil // it could not be sent either
	}
	return changeShadow(ctx, s, cmd.DeviceID, func(ctx context.Context, row *ent.DeviceShadow, next *shadowChange) error {
		var ids []string
		for id, v := range row.Desired {
			if mine, ok := values[id]; ok && device.SameValue(mine, v) {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		// After the row: whoever adds a command changes the row with it, and
		// then this attempt fails.
		open, err := s.Client(ctx).PendingCommand.Query().Where(
			pendingcommand.DeviceID(cmd.DeviceID), pendingcommand.IDNEQ(cmd.ID),
			pendingcommand.KindEQ(pendingcommand.KindPropertySet),
			pendingcommand.StatusIn(pendingcommand.StatusPending, pendingcommand.StatusDelivered)).All(ctx)
		if err != nil {
			return err
		}
		carried := map[string]json.RawMessage{}
		for _, o := range open {
			var more map[string]json.RawMessage
			if json.Unmarshal(o.Arguments, &more) == nil {
				maps.Copy(carried, more)
			}
		}
		at := time.Now().UTC().Truncate(time.Millisecond)
		for _, id := range ids {
			if _, ok := carried[id]; ok {
				continue
			}
			next.drop(id)
			// A value that the device has reported is not a failed change.
			was, reported := row.Reported[id]
			if !reported || !device.SameValue(was, row.Desired[id]) {
				next.note(id, schema.FailedChange{Command: cmd.ID, At: at, Was: was})
			}
		}
		return nil
	})
}

// Settle clears the desired values of a device that it has reported, and keeps
// with its failures what is only known from their commands, which are removed
// after a while.
func Settle(ctx context.Context, s *store.Store, deviceID uuid.UUID) error {
	return changeShadow(ctx, s, deviceID, func(ctx context.Context, row *ent.DeviceShadow, next *shadowChange) error {
		for id, v := range row.Desired {
			if reported, ok := row.Reported[id]; ok && device.SameValue(reported, v) {
				next.drop(id)
				next.forget(id)
			}
		}
		codes, err := reasons(ctx, s, row.Failed)
		if err != nil {
			return err
		}
		for id, f := range row.Failed {
			switch code, ok := codes[id]; {
			case over(row, id, f):
				next.forget(id)
			case ok && f.Code == "" && code != ReasonUnknown:
				f.Code = code
				next.note(id, f)
			}
		}
		return nil
	})
}

// ClearFailed forgets why earlier changes of the properties were given up, which
// is what whoever writes them again does.
func ClearFailed(ctx context.Context, s *store.Store, deviceID uuid.UUID, properties []string) error {
	return changeShadow(ctx, s, deviceID, func(_ context.Context, _ *ent.DeviceShadow, next *shadowChange) error {
		for _, id := range properties {
			next.forget(id)
		}
		return nil
	})
}

// Failures are the changes of a device that were given up and still say
// something: the device has not reported another value since.
func Failures(ctx context.Context, s *store.Store, row *ent.DeviceShadow) (map[string]Failure, error) {
	codes, err := reasons(ctx, s, row.Failed)
	if err != nil {
		return nil, fmt.Errorf("downlink: why changes failed: %w", err)
	}
	out := map[string]Failure{}
	for id, f := range row.Failed {
		if code, ok := codes[id]; ok && !over(row, id, f) {
			out[id] = Failure{Code: code, At: f.At.UTC()}
		}
	}
	return out, nil
}

// over reports whether the device has reported something else since the failure.
func over(row *ent.DeviceShadow, id string, f schema.FailedChange) bool {
	now, reported := row.Reported[id]
	if !reported {
		return false
	}
	return f.Was == nil || !device.SameValue(now, f.Was)
}

// reasons are the codes of the failures, without those of commands whose outcome
// is not recorded yet.
func reasons(ctx context.Context, s *store.Store, failed map[string]schema.FailedChange) (map[string]string, error) {
	out := map[string]string{}
	var ask []uuid.UUID
	for id, f := range failed {
		if f.Code != "" {
			out[id] = f.Code
		} else if !slices.Contains(ask, f.Command) {
			ask = append(ask, f.Command)
		}
	}
	if len(ask) == 0 {
		return out, nil
	}
	rows, err := s.Client(ctx).PendingCommand.Query().Where(pendingcommand.IDIn(ask...)).All(ctx)
	if err != nil {
		return nil, err
	}
	commands := map[uuid.UUID]*ent.PendingCommand{}
	for _, c := range rows {
		commands[c.ID] = c
	}
	for id, f := range failed {
		if f.Code != "" {
			continue
		}
		c, ok := commands[f.Command]
		if !ok {
			out[id] = ReasonUnknown
			continue
		}
		switch c.Status {
		case pendingcommand.StatusFailed:
			out[id] = cmp.Or(c.ErrorCode, ReasonRefused)
		case pendingcommand.StatusExpired:
			out[id] = ReasonExpired
		case pendingcommand.StatusCancelled:
			out[id] = ReasonCancelled
		case pendingcommand.StatusPending:
			if !c.ExpiresAt.After(time.Now()) {
				out[id] = ReasonExpired
			}
		}
	}
	return out, nil
}

// shadowChange collects what changeShadow is to write.
type shadowChange struct {
	desired map[string]json.RawMessage
	failed  map[string]schema.FailedChange
	changed bool
}

func (c *shadowChange) drop(id string) {
	if _, ok := c.desired[id]; ok {
		delete(c.desired, id)
		c.changed = true
	}
}

func (c *shadowChange) forget(id string) {
	if _, ok := c.failed[id]; ok {
		delete(c.failed, id)
		c.changed = true
	}
}

func (c *shadowChange) note(id string, f schema.FailedChange) {
	c.failed[id], c.changed = f, true
}

// changeShadow has choose change the shadow of a device, taking turns with its
// other writers on its version.
func changeShadow(ctx context.Context, s *store.Store, deviceID uuid.UUID,
	choose func(context.Context, *ent.DeviceShadow, *shadowChange) error) error {
	db := s.Client(ctx)
	for range shadowAttempts {
		row, err := db.DeviceShadow.Query().Where(deviceshadow.DeviceID(deviceID)).Only(ctx)
		if ent.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("downlink: read the shadow: %w", err)
		}
		next := &shadowChange{desired: map[string]json.RawMessage{}, failed: map[string]schema.FailedChange{}}
		maps.Copy(next.desired, row.Desired)
		maps.Copy(next.failed, row.Failed)
		if err := choose(ctx, row, next); err != nil {
			return fmt.Errorf("downlink: desired values: %w", err)
		}
		if !next.changed {
			return nil
		}
		n, err := db.DeviceShadow.Update().Where(deviceshadow.ID(row.ID), deviceshadow.Version(row.Version)).
			SetDesired(next.desired).SetFailed(next.failed).SetVersion(row.Version + 1).Save(ctx)
		if err != nil {
			return fmt.Errorf("downlink: write the shadow: %w", err)
		}
		if n == 1 {
			return nil
		}
	}
	return errors.New("downlink: the shadow keeps changing")
}
