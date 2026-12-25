package device

// Returning a device to "never activated", for an operator.

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/activationcode"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/auditlog"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatsession"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
)

// ErrBound: somebody is bound to the device, and the reset, which deletes what
// is theirs, has not been confirmed.
var ErrBound = errors.New("device: it is bound to a user")

// ResetResult counts what a reset deletes, or with ErrBound would delete.
type ResetResult struct {
	Bindings      int
	Conversations int
	Messages      int
	Recordings    int
	// Commands counts the waiting commands, which are cancelled.
	Commands int
	// Discarded are the object keys of the recordings: empty the trash of them
	// after the reset, or leave them to the sweep of the worker.
	Discarded []string
}

// Reset returns a device to "never activated", so that the next client that
// checks in under its key gets an activation code (on a preregistered product:
// is activated by its next connection). Everything that unbinding by the owner
// deletes is deleted, the client id is forgotten, unused codes are void and
// tokens are revoked. The device keeps its product, serial number, group and
// name, and a disabled one stays disabled.
//
// A bound device is reset only if confirmed is set; otherwise nothing changes,
// and the error is ErrBound with what would be deleted. The other error to
// expect is ErrUnknownDevice. A running session ends when it next renews its
// presence; the caller may end it sooner (downlink.Client.Disconnect). The
// audit entry names actor.
func (r *Registry) Reset(ctx context.Context, deviceID uuid.UUID, actor iam.Actor, confirmed bool) (out ResetResult, err error) {
	err = r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		out = ResetResult{}
		done, err := r.changeHands(ctx, c, deviceID, handing{end: true}, func() error {
			if err := detach(c, deviceID).SetClientID("").Exec(ctx); err != nil {
				return err
			}
			// With the device locked, what is counted cannot change any more.
			if err := count(ctx, c, deviceID, &out); err != nil {
				return err
			}
			row, err := c.Device.Query().Where(entdevice.ID(deviceID)).Only(ctx)
			if err != nil {
				return err
			}
			used, err := inUse(ctx, c, row, out.Bindings)
			if err != nil {
				return err
			}
			if used && !confirmed {
				return ErrBound // rolls the change to the device back
			}
			return release(ctx, c, deviceID)
		})
		if err != nil {
			return err
		}
		out.Discarded = done.discarded
		// endHolding withdraws the unused codes; the used ones are history of
		// the activation that is forgotten.
		if _, err := c.ActivationCode.Delete().Where(activationcode.DeviceID(deviceID)).Exec(ctx); err != nil {
			return err
		}
		return audit(ctx, c, "device.reset", deviceID, actor, out.detail())
	})
	switch {
	case err == nil:
		return out, nil
	case errors.Is(err, ErrBound):
		return out, ErrBound
	case errors.Is(err, ErrUnknownDevice):
		return ResetResult{}, ErrUnknownDevice
	}
	return ResetResult{}, fmt.Errorf("device: reset: %w", err)
}

// count fills in what belongs to the use of a device, before it is wiped.
func count(ctx context.Context, c *ent.Client, deviceID uuid.UUID, out *ResetResult) (err error) {
	if out.Bindings, err = c.DeviceBinding.Query().Where(devicebinding.DeviceID(deviceID)).Count(ctx); err != nil {
		return err
	}
	if out.Conversations, err = c.ChatSession.Query().Where(chatsession.DeviceID(deviceID)).Count(ctx); err != nil {
		return err
	}
	ofDevice := chatmessage.HasSessionWith(chatsession.DeviceID(deviceID))
	if out.Messages, err = c.ChatMessage.Query().Where(ofDevice).Count(ctx); err != nil {
		return err
	}
	if out.Recordings, err = c.ChatMessage.Query().Where(ofDevice, chatmessage.AudioKeyNotNil()).Count(ctx); err != nil {
		return err
	}
	out.Commands, err = c.PendingCommand.Query().Where(pendingcommand.DeviceID(deviceID),
		pendingcommand.StatusEQ(pendingcommand.StatusPending)).Count(ctx)
	return err
}

func (out ResetResult) detail() map[string]any {
	return map[string]any{"bindings": out.Bindings, "conversations": out.Conversations,
		"messages": out.Messages, "recordings": out.Recordings, "commands": out.Commands}
}

// inUse reports whether a user holds the device: by a binding of its own, or
// through the gateway it is behind.
func inUse(ctx context.Context, c *ent.Client, d *ent.Device, own int) (bool, error) {
	if own > 0 || d.ParentID == nil {
		return own > 0, nil
	}
	return c.DeviceBinding.Query().Where(devicebinding.DeviceID(*d.ParentID)).Exist(ctx)
}

// audit writes an entry about a device as iam.Service.Audit would, which needs
// a whole Service that a command-line tool does not have.
func audit(ctx context.Context, c *ent.Client, action string, deviceID uuid.UUID, actor iam.Actor, detail map[string]any) error {
	kind, id := iam.ActorAdmin, actor.ID.String()
	if actor.ID == uuid.Nil {
		kind, id = iam.ActorSystem, ""
	}
	return c.AuditLog.Create().SetActorType(auditlog.ActorType(kind)).SetActorID(id).SetIP(actor.IP).
		SetAction(action).SetTargetType("device").SetTargetID(deviceID.String()).SetDetail(detail).Exec(ctx)
}
