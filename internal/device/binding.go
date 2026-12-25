package device

// Binding devices to app users and unbinding them.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/activationcode"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatsession"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicemanifest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/deviceshadow"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/telemetrystate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voicedevicesetting"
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
		// Writing the device rows first is what locks: Unbind and SetParent do
		// the same. The gateway comes first, as in SetParent.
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
// binding only. When the owner leaves, the device is reset: every binding, its
// conversations, name, character, shadow, latest values, reported services,
// unused activation code and waiting commands go, its tokens are revoked and it is inactive again (a
// disabled device stays disabled). ent's not-found error means that the device
// is not the user's.
func (r *Registry) Unbind(ctx context.Context, userID, deviceID uuid.UUID) (out Unbinding, err error) {
	err = r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		out = Unbinding{}
		b, err := c.DeviceBinding.Query().
			Where(devicebinding.UserID(userID), devicebinding.DeviceID(deviceID)).Only(ctx)
		if err != nil {
			return err
		}
		if b.Role != devicebinding.RoleOwner {
			return c.DeviceBinding.DeleteOne(b).Exec(ctx)
		}
		out.Reset = true
		// Device before code: the lock order of record.
		if err := detach(c, deviceID).SetName("").Exec(ctx); err != nil {
			return err
		}
		// With the device locked: the same request made twice must not reset
		// what a new owner has bound in between.
		if _, err := c.DeviceBinding.Query().Where(devicebinding.ID(b.ID)).Only(ctx); err != nil {
			return err
		}
		out.Discarded, err = r.wipe(ctx, c, deviceID)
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

// wipe deletes, inside a transaction that has detached the device, what belongs
// to the use of it: the bindings, the conversations and everything else an
// owner leaves behind. It makes the device inactive unless it is disabled, and
// returns the object keys of the recordings, recorded as trash.
func (r *Registry) wipe(ctx context.Context, c *ent.Client, deviceID uuid.UUID) ([]string, error) {
	if err := c.Device.Update().Where(entdevice.ID(deviceID), entdevice.StatusEQ(entdevice.StatusActive)).
		SetStatus(entdevice.StatusInactive).Exec(ctx); err != nil {
		return nil, err
	}
	// The bindings before the conversations: deleting them waits for a turn
	// that is being saved, which the next statements then see.
	if _, err := c.DeviceBinding.Delete().Where(devicebinding.DeviceID(deviceID)).Exec(ctx); err != nil {
		return nil, err
	}
	discarded, err := c.ChatMessage.Query().Where(chatmessage.AudioKeyNotNil(),
		chatmessage.HasSessionWith(chatsession.DeviceID(deviceID))).Select(chatmessage.FieldAudioKey).Strings(ctx)
	if err != nil {
		return nil, err
	}
	if err := (blobtrash.Bin{Store: r.store}).Discard(ctx, discarded...); err != nil {
		return nil, err
	}
	// The messages go with their sessions.
	if _, err := c.ChatSession.Delete().Where(chatsession.DeviceID(deviceID)).Exec(ctx); err != nil {
		return nil, err
	}
	if err := withdrawUnused(ctx, c, deviceID); err != nil {
		return nil, err
	}
	if _, err := revokeClaims(ctx, c, deviceID, r.now()); err != nil {
		return nil, err
	}
	if _, err := c.VoiceDeviceSetting.Delete().Where(voicedevicesetting.DeviceID(deviceID)).Exec(ctx); err != nil {
		return nil, err
	}
	if err := r.forget(ctx, c, deviceID); err != nil {
		return nil, err
	}
	// What is behind a gateway was the owner's too.
	children, err := c.Device.Query().Where(entdevice.ParentID(deviceID)).IDs(ctx)
	if err != nil {
		return nil, err
	}
	for _, id := range children {
		if _, err := c.DeviceBinding.Delete().Where(devicebinding.DeviceID(id)).Exec(ctx); err != nil {
			return nil, err
		}
		if err := r.forget(ctx, c, id); err != nil {
			return nil, err
		}
	}
	return discarded, nil
}

// forget deletes what was known of a device's values and offers, and cancels
// what was waiting to be sent to it.
func (r *Registry) forget(ctx context.Context, c *ent.Client, deviceID uuid.UUID) error {
	if _, err := c.DeviceShadow.Delete().Where(deviceshadow.DeviceID(deviceID)).Exec(ctx); err != nil {
		return err
	}
	// The next owner's device says again what it offers.
	if _, err := c.DeviceManifest.Delete().Where(devicemanifest.DeviceID(deviceID)).Exec(ctx); err != nil {
		return err
	}
	if _, err := c.TelemetryState.Delete().Where(telemetrystate.DeviceID(deviceID)).Exec(ctx); err != nil {
		return err
	}
	return c.PendingCommand.Update().Where(pendingcommand.DeviceID(deviceID),
		pendingcommand.StatusEQ(pendingcommand.StatusPending)).
		SetStatus(pendingcommand.StatusCancelled).SetFinishedAt(r.now()).Exec(ctx)
}

// revokeQueued cancels what app users have queued for a device that changes
// its place, and forgets the values they had asked for: whoever had it there
// must not reach it at the new place.
func (r *Registry) revokeQueued(ctx context.Context, c *ent.Client, deviceID uuid.UUID) error {
	n, err := c.PendingCommand.Update().Where(pendingcommand.DeviceID(deviceID),
		pendingcommand.StatusEQ(pendingcommand.StatusPending), pendingcommand.CreatedByHasPrefix(AppActor)).
		SetStatus(pendingcommand.StatusCancelled).SetFinishedAt(r.now()).Save(ctx)
	if err != nil || n == 0 {
		return err
	}
	return c.DeviceShadow.Update().Where(deviceshadow.DeviceID(deviceID)).
		SetDesired(map[string]json.RawMessage{}).AddVersion(1).Exec(ctx)
}
