package downlink

// The desired values of a device are those on their way to it. They are written
// together with the command that takes them there, and must not outlive it: a
// user would wait for a change that nothing will make.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/deviceshadow"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
)

// shadowAttempts bounds the retries against other writers of a shadow.
const shadowAttempts = 10

// Withdraw takes the values of a command that has ended, or is about to end,
// without success out of the desired values of its device. A value stays if it
// is not the one of this command any more, or if another command that is still
// open carries the property. A command of another kind has no values.
func Withdraw(ctx context.Context, s *store.Store, cmd *ent.PendingCommand) error {
	if cmd.Kind != pendingcommand.KindPropertySet {
		return nil
	}
	var values map[string]json.RawMessage
	if json.Unmarshal(cmd.Arguments, &values) != nil || len(values) == 0 {
		return nil // it could not be sent either
	}
	return clearDesired(ctx, s, cmd.DeviceID, func(ctx context.Context, row *ent.DeviceShadow) ([]string, error) {
		var ids []string
		for id, v := range row.Desired {
			if mine, ok := values[id]; ok && device.SameValue(mine, v) {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return nil, nil
		}
		// After the row: whoever adds a command changes the row with it, and
		// then this attempt fails.
		open, err := s.Client(ctx).PendingCommand.Query().Where(
			pendingcommand.DeviceID(cmd.DeviceID), pendingcommand.IDNEQ(cmd.ID),
			pendingcommand.KindEQ(pendingcommand.KindPropertySet),
			pendingcommand.StatusIn(pendingcommand.StatusPending, pendingcommand.StatusDelivered)).All(ctx)
		if err != nil {
			return nil, err
		}
		carried := map[string]json.RawMessage{}
		for _, o := range open {
			var more map[string]json.RawMessage
			if json.Unmarshal(o.Arguments, &more) == nil {
				maps.Copy(carried, more)
			}
		}
		left := ids[:0]
		for _, id := range ids {
			if _, ok := carried[id]; !ok {
				left = append(left, id)
			}
		}
		return left, nil
	})
}

// Settle clears the desired values of a device that it has reported.
func Settle(ctx context.Context, s *store.Store, deviceID uuid.UUID) error {
	return clearDesired(ctx, s, deviceID, func(_ context.Context, row *ent.DeviceShadow) ([]string, error) {
		var ids []string
		for id, v := range row.Desired {
			if reported, ok := row.Reported[id]; ok && device.SameValue(reported, v) {
				ids = append(ids, id)
			}
		}
		return ids, nil
	})
}

// clearDesired removes the desired values that choose picks, taking turns with
// the other writers of the shadow on its version.
func clearDesired(ctx context.Context, s *store.Store, deviceID uuid.UUID,
	choose func(context.Context, *ent.DeviceShadow) ([]string, error)) error {
	db := s.Client(ctx)
	for range shadowAttempts {
		row, err := db.DeviceShadow.Query().Where(deviceshadow.DeviceID(deviceID)).Only(ctx)
		if ent.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("downlink: read the shadow: %w", err)
		}
		ids, err := choose(ctx, row)
		if err != nil {
			return fmt.Errorf("downlink: desired values: %w", err)
		}
		if len(ids) == 0 {
			return nil
		}
		desired := maps.Clone(row.Desired)
		for _, id := range ids {
			delete(desired, id)
		}
		n, err := db.DeviceShadow.Update().Where(deviceshadow.ID(row.ID), deviceshadow.Version(row.Version)).
			SetDesired(desired).SetVersion(row.Version + 1).Save(ctx)
		if err != nil {
			return fmt.Errorf("downlink: write the shadow: %w", err)
		}
		if n == 1 {
			return nil
		}
	}
	return errors.New("downlink: the shadow keeps changing")
}
