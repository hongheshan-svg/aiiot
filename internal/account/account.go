// Package account deletes app accounts: the part of an account's life that
// reaches beyond sign-in, into devices and what the user has stored.
package account

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/character"
	"github.com/hongheshan-svg/aiiot/internal/chat"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/family"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/imagestore"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushdelivery"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushmute"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushphone"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushpreference"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushqueue"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/refreshtoken"
	"github.com/hongheshan-svg/aiiot/internal/voicelib"
)

// Deleter is safe for concurrent use.
type Deleter struct {
	Store      *store.Store
	IAM        *iam.Service
	Devices    *device.Registry
	Characters *character.Service
	Voices     voicelib.Library
	Family     *family.Service
	Chats      *chat.Service
	Images     *imagestore.Store
	Trash      blobtrash.Bin
}

// Delete deletes an active account. The row stays, without anything about the
// person, because activation codes and the audit log refer to it; the phone
// number and email are free again. Every token is revoked, every device unbound,
// and the user's characters, conversations, cloned voices, family members and
// images are deleted. Usage records, which name devices only, and the audit log
// stay.
//
// It returns the devices that were reset, so that the caller can end their
// sessions. ctx is bound to the tenant.
func (d *Deleter) Delete(ctx context.Context, userID uuid.UUID, ip string) (reset []uuid.UUID, err error) {
	return d.delete(ctx, userID, iam.LockUser, iam.Event{ActorType: iam.ActorUser, ActorID: userID,
		Action: "user.delete", TargetType: "end_user", TargetID: userID, IP: ip})
}

// Erase is Delete done by somebody else at the person's request: it also takes
// a disabled account, and e is its audit entry. iam.ErrUserNotFound means that
// there is no account left to delete.
func (d *Deleter) Erase(ctx context.Context, userID uuid.UUID, e iam.Event) (reset []uuid.UUID, err error) {
	return d.delete(ctx, userID, iam.LockUserForErasure, e)
}

func (d *Deleter) delete(ctx context.Context, userID uuid.UUID,
	lock func(context.Context, *ent.Client, uuid.UUID) error, entry iam.Event) (reset []uuid.UUID, err error) {
	var unbound, recordings, samples, images []string
	err = d.Store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		reset, unbound = nil, nil
		// First, so that nothing is added to the account meanwhile.
		if err := lock(ctx, c, userID); err != nil {
			return err
		}
		if err := c.EndUser.Update().Where(enduser.ID(userID)).SetStatus(enduser.StatusDeleted).
			ClearPhone().ClearEmail().ClearPasswordHash().SetNickname("").SetAvatarURL("").
			SetLocale("").SetCountry("").ClearLastLoginAt().ClearDisabledAt().Exec(ctx); err != nil {
			return err
		}
		if _, err := c.RefreshToken.Delete().Where(refreshtoken.UserID(userID)).Exec(ctx); err != nil {
			return err
		}
		if err := forgetPushes(ctx, c, userID); err != nil {
			return err
		}
		devices, err := c.DeviceBinding.Query().Where(devicebinding.UserID(userID)).All(ctx)
		if err != nil {
			return err
		}
		for _, b := range devices {
			done, err := d.Devices.Unbind(ctx, userID, b.DeviceID)
			// Gone with the gateway that was unbound before it.
			if ent.IsNotFound(err) {
				continue
			}
			if err != nil {
				return err
			}
			if done.Reset {
				reset = append(reset, b.DeviceID)
			}
			unbound = append(unbound, done.Discarded...)
		}
		if recordings, err = d.Chats.Forget(ctx, userID); err != nil {
			return err
		}
		if err = d.Characters.DeleteAll(ctx, userID); err != nil {
			return err
		}
		if samples, err = d.Voices.Forget(ctx, userID); err != nil {
			return err
		}
		if err = d.Family.DeleteAll(ctx, userID); err != nil {
			return err
		}
		if images, err = d.Images.Forget(ctx, userID); err != nil {
			return err
		}
		return d.IAM.Audit(ctx, entry)
	})
	if err != nil {
		return nil, fmt.Errorf("account: delete: %w", err)
	}
	d.Family.Notify(ctx, userID)
	d.Trash.Empty(ctx, slices.Concat(unbound, recordings, samples, images)...)
	return reset, nil
}

// forgetPushes removes what the account had for the pushing of alarms.
func forgetPushes(ctx context.Context, c *ent.Client, userID uuid.UUID) error {
	_, err1 := c.PushPhone.Delete().Where(pushphone.UserID(userID)).Exec(ctx)
	_, err2 := c.PushPreference.Delete().Where(pushpreference.UserID(userID)).Exec(ctx)
	_, err3 := c.PushMute.Delete().Where(pushmute.UserID(userID)).Exec(ctx)
	_, err4 := c.PushDelivery.Delete().Where(pushdelivery.UserID(userID)).Exec(ctx)
	_, err5 := c.PushQueue.Delete().Where(pushqueue.UserID(userID)).Exec(ctx)
	return errors.Join(err1, err2, err3, err4, err5)
}
