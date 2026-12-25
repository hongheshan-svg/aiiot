package device

// Removing a device altogether.

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
)

// ErrDevicesBehind: a gateway with devices behind it cannot be deleted.
var ErrDevicesBehind = errors.New("device: it has devices behind it")

// Delete removes a device: everything that unbinding by the owner deletes, the
// waiting commands, alarms, rules narrowed to it and upgrade records, and the
// row itself. Usage and the audit log stay. Time series are not in this
// database: the caller deletes them (tsdb.Store.DeleteDevice) after this has
// succeeded, and ends an open session as after Reset.
//
// A bound device is deleted only if confirmed is set; otherwise nothing
// changes, and the error is ErrBound with what would be deleted. The other
// errors to expect are ErrUnknownDevice and ErrDevicesBehind. The audit entry
// names actor.
func (r *Registry) Delete(ctx context.Context, deviceID uuid.UUID, actor iam.Actor, confirmed bool) (out ResetResult, err error) {
	err = r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		out = ResetResult{}
		if err := r.lockGateway(ctx, c, deviceID); err != nil {
			return err
		}
		// The device row first, as in Reset. It also makes whoever puts a
		// device behind this one wait.
		if err := detach(c, deviceID).Exec(ctx); err != nil {
			if ent.IsNotFound(err) {
				return ErrUnknownDevice
			}
			return err
		}
		behind, err := c.Device.Query().Where(entdevice.ParentID(deviceID)).Exist(ctx)
		if err != nil {
			return err
		}
		if behind {
			return ErrDevicesBehind
		}
		row, err := c.Device.Query().Where(entdevice.ID(deviceID)).Only(ctx)
		if err != nil {
			return err
		}
		if err := count(ctx, c, deviceID, &out); err != nil {
			return err
		}
		used, err := inUse(ctx, c, row, out.Bindings)
		if err != nil {
			return err
		}
		if used && !confirmed {
			return ErrBound
		}
		if out.Discarded, err = r.wipe(ctx, c, deviceID); err != nil {
			return err
		}
		// Before the rules that are narrowed to the device, which go with it.
		if _, err := c.Alarm.Delete().Where(alarm.DeviceID(deviceID)).Exec(ctx); err != nil {
			return err
		}
		detail := out.detail()
		detail["device_key"], detail["product_id"] = row.DeviceKey, row.ProductID.String()
		if err := c.Device.DeleteOneID(deviceID).Exec(ctx); err != nil {
			return err
		}
		return audit(ctx, c, "device.delete", deviceID, actor, detail)
	})
	switch {
	case err == nil:
		return out, nil
	case errors.Is(err, ErrBound):
		return out, ErrBound
	case errors.Is(err, ErrUnknownDevice):
		return ResetResult{}, ErrUnknownDevice
	case errors.Is(err, ErrDevicesBehind), store.IsBadReference(err):
		return ResetResult{}, ErrDevicesBehind
	}
	return ResetResult{}, fmt.Errorf("device: delete: %w", err)
}
