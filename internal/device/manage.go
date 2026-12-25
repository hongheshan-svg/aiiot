package device

// What an operator changes about a device that exists.

import (
	"context"
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicegroup"
)

// MaxName bounds the name of a device or a group, and the kind of a group, in
// characters.
const MaxName = 100

// ValidName reports whether s can be stored as a name: at most MaxName
// characters of text without control characters or space around it. It may be
// empty.
func ValidName(s string) bool {
	return utf8.RuneCountInString(s) <= MaxName && plain(s, len(s))
}

// Change is what can be changed about a device; nil leaves it.
type Change struct {
	Name     *string
	Disabled *bool
	// Regroup puts the device into Group, or with a nil Group takes it out.
	Regroup bool
	Group   *uuid.UUID
	// ProtocolConfig has been checked with the adapter by the caller.
	ProtocolConfig json.RawMessage
}

// Update applies a change. Enabling a device makes it active again if it has
// been active before, and inactive otherwise. The errors are ErrUnknownDevice,
// ErrInvalid and ErrNoGroup.
func (r *Registry) Update(ctx context.Context, id uuid.UUID, in Change) (out *ent.Device, err error) {
	if in.Name != nil && !ValidName(*in.Name) {
		return nil, fmt.Errorf("%w: name", ErrInvalid)
	}
	err = r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		current, err := c.Device.Query().Where(entdevice.ID(id)).Only(ctx)
		if ent.IsNotFound(err) {
			return ErrUnknownDevice
		}
		if err != nil {
			return err
		}
		u := c.Device.UpdateOneID(id)
		if in.Name != nil {
			u.SetName(*in.Name)
		}
		if in.Disabled != nil {
			switch {
			case *in.Disabled:
				u.SetStatus(entdevice.StatusDisabled)
			case current.Status != entdevice.StatusDisabled:
			case current.ActivatedAt != nil:
				u.SetStatus(entdevice.StatusActive)
			default:
				u.SetStatus(entdevice.StatusInactive)
			}
		}
		if in.Regroup {
			if in.Group == nil {
				u.ClearGroupID()
			} else {
				if err := groupExists(ctx, c, *in.Group); err != nil {
					return err
				}
				u.SetGroupID(*in.Group)
			}
		}
		if in.ProtocolConfig != nil {
			u.SetProtocolConfig(in.ProtocolConfig)
		}
		out, err = u.Save(ctx)
		return err
	})
	return out, err
}

func groupExists(ctx context.Context, c *ent.Client, id uuid.UUID) error {
	ok, err := c.DeviceGroup.Query().Where(devicegroup.ID(id)).Exist(ctx)
	if err == nil && !ok {
		return ErrNoGroup
	}
	return err
}
