package device

// Binding devices to app users and unbinding them.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/activationcode"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
)

// disconnectedPrefix marks a connection id that no session has. A session
// whose device carries one finds at its next renewal that it is not current
// any more and ends.
const disconnectedPrefix = "unbound-"

// AppActor starts the record of who did something as an app user, followed by
// the user's id, such as in the commands queued for a device.
const AppActor = "app:"

// Bind confirms an activation code for a user, who becomes the owner of the
// device, and gives it a name in the same transaction; an empty name leaves it
// unnamed. A user who already owns the device of the code gets it back as it is. The errors are those of Confirm, iam.ErrTokenInvalid for an account
// that is not active, and ErrDisabled when the operator has disabled the device
// of the code.
func (r *Registry) Bind(ctx context.Context, code string, userID uuid.UUID, name string) (*ent.Device, error) {
	d, err := r.confirmAs(ctx, code, userID, name)
	if errors.Is(err, ErrAlreadyBound) {
		own, qerr := r.ownedByCode(ctx, code, userID)
		if qerr != nil {
			return nil, fmt.Errorf("device: bind: %w", qerr)
		}
		if own != nil {
			if own.Status == entdevice.StatusDisabled {
				return nil, ErrDisabled
			}
			return own, nil
		}
		disabled, qerr := r.store.Client(ctx).ActivationCode.Query().Where(activationcode.Code(strings.TrimSpace(code)),
			activationcode.UsedAtIsNil(), activationcode.HasDeviceWith(entdevice.StatusEQ(entdevice.StatusDisabled))).Exist(ctx)
		if qerr != nil {
			return nil, fmt.Errorf("device: bind: %w", qerr)
		}
		if disabled {
			return nil, ErrDisabled
		}
	}
	return d, err
}

// ownedByCode is the device that userID has bound with code and still owns, or
// nil: binding it again succeeds and changes nothing.
func (r *Registry) ownedByCode(ctx context.Context, code string, userID uuid.UUID) (*ent.Device, error) {
	used, err := r.store.Client(ctx).ActivationCode.Query().Where(activationcode.Code(strings.TrimSpace(code)),
		activationcode.UsedBy(userID), activationcode.UsedAtNotNil(), activationcode.ExpiresAtGT(r.now()),
		activationcode.HasDeviceWith(entdevice.HasBindingsWith(devicebinding.UserID(userID),
			devicebinding.RoleEQ(devicebinding.RoleOwner)))).
		WithDevice(func(q *ent.DeviceQuery) { q.WithProduct() }).
		Order(activationcode.ByID(sql.OrderDesc())).First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return used.Edges.Device, nil
}

// ErrNotBound: the user is not, or no longer, bound to the device as needed.
var ErrNotBound = errors.New("device: the user is not bound to the device")

// WhileBound runs fn in a transaction during which userID has access to the
// device (see Access), as its owner when owner is set, and cannot lose it:
// unbinding waits, as does moving the device or another WhileBound of it.
// Otherwise it returns ErrNotBound and does not run fn.
func (r *Registry) WhileBound(ctx context.Context, userID, deviceID uuid.UUID, owner bool, fn func(ctx context.Context) error) error {
	return r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		d, err := c.Device.Query().Where(entdevice.ID(deviceID)).Only(ctx)
		if ent.IsNotFound(err) {
			return ErrNotBound
		}
		if err != nil {
			return fmt.Errorf("device: lock: %w", err)
		}
		held := holder(d)
		// Writing the device rows first is what locks: changeHands does
		// the same. The gateway comes first, as there.
		for _, id := range []uuid.UUID{held, deviceID} {
			if _, err := c.Device.Update().Where(entdevice.ID(id)).SetUpdatedAt(r.now()).Save(ctx); err != nil {
				return fmt.Errorf("device: lock: %w", err)
			}
			if held == deviceID {
				break
			}
		}
		// It may have moved before it was locked.
		if d, err = c.Device.Query().Where(entdevice.ID(deviceID)).Only(ctx); ent.IsNotFound(err) || err == nil && holder(d) != held {
			return ErrNotBound
		} else if err != nil {
			return fmt.Errorf("device: lock: %w", err)
		}
		b, err := bindingOf(ctx, c, userID, held)
		if ent.IsNotFound(err) || err == nil && owner && b.Role != devicebinding.RoleOwner {
			return ErrNotBound
		}
		if err != nil {
			return fmt.Errorf("device: binding: %w", err)
		}
		return fn(ctx)
	})
}

// Rename gives a device a name.
func (r *Registry) Rename(ctx context.Context, deviceID uuid.UUID, name string) error {
	return r.store.Client(ctx).Device.UpdateOneID(deviceID).SetName(name).Exec(ctx)
}

// Unbinding is what unbinding a device did.
type Unbinding struct {
	// Reset reports that the owner left and the device was reset: its session is
	// to be told to end.
	Reset bool
	// Discarded are the object keys of the recordings of the deleted
	// conversations: empty the trash of them once the transaction that Unbind
	// ran in has been committed.
	Discarded []string
}

// Unbind removes the device from the account of a user. A member loses their own
// binding only. When the owner leaves, the device is reset: every binding, what
// belonged to the owner of it and of those behind it (see changeHands) goes, its
// tokens are revoked and it is inactive again (a disabled device stays
// disabled). ent's not-found error means that the device is not the user's.
func (r *Registry) Unbind(ctx context.Context, userID, deviceID uuid.UUID) (out Unbinding, err error) {
	err = r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		out = Unbinding{}
		mine := c.DeviceBinding.Query().
			Where(devicebinding.UserID(userID), devicebinding.DeviceID(deviceID))
		b, err := mine.Clone().Only(ctx)
		if err != nil {
			return err
		}
		if b.Role != devicebinding.RoleOwner {
			return c.DeviceBinding.DeleteOne(b).Exec(ctx)
		}
		out.Reset = true
		done, err := r.changeHands(ctx, c, deviceID, handing{}, func() error {
			// With the device locked: the same request made twice must not
			// reset what a new owner has bound in between.
			if _, err := c.DeviceBinding.Query().Where(devicebinding.ID(b.ID)).Only(ctx); err != nil {
				return err
			}
			if err := detach(c, deviceID).Exec(ctx); err != nil {
				return err
			}
			return release(ctx, c, deviceID)
		})
		out.Discarded = done.discarded
		return err
	})
	if err != nil {
		return Unbinding{}, fmt.Errorf("device: unbind: %w", err)
	}
	return out, nil
}

// detach is the change to the device row that ends an activation: its tokens
// are revoked and its connection is no longer the current one. Writing the row
// also locks it against check-ins, bindings and unbindings, so it comes first.
func detach(c *ent.Client, deviceID uuid.UUID) *ent.DeviceUpdateOne {
	return c.Device.UpdateOneID(deviceID).ClearActivatedAt().AddCredentialEpoch(1).
		SetOnline(false).SetConnectionID(disconnectedPrefix + store.NewID().String())
}

// release takes a detached device from everybody: its bindings go and it is
// inactive unless it is disabled.
func release(ctx context.Context, c *ent.Client, deviceID uuid.UUID) error {
	if err := c.Device.Update().Where(entdevice.ID(deviceID), entdevice.StatusEQ(entdevice.StatusActive)).
		SetStatus(entdevice.StatusInactive).Exec(ctx); err != nil {
		return err
	}
	// Deleting the bindings waits for a turn of a conversation that is being
	// saved, which what follows then sees.
	_, err := c.DeviceBinding.Delete().Where(devicebinding.DeviceID(deviceID)).Exec(ctx)
	return err
}
