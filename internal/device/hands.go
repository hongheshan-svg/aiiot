package device

// What happens when a device changes hands. Whatever can change who holds a
// device (binding, unbinding, moving, reset, delete) does it through
// changeHands, so that nothing of one holder reaches the next.

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatsession"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicemanifest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/deviceshadow"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otarecord"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/telemetrystate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voicedevicesetting"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakecheckconsent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakeconsent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakesample"
)

// handing is how changeHands is to go about it.
type handing struct {
	// gateway is one that the change puts the device behind.
	gateway *uuid.UUID
	// end ends what belongs to the present use of the device even if its holder
	// stays.
	end bool
}

// handed is what a change of hands did.
type handed struct {
	// taken reports that somebody held the device, or one behind it, and does
	// not any more.
	taken bool
	// discarded are the object keys of the recordings of the deleted
	// conversations and wake words.
	discarded []string
}

// changeHands runs change, which may alter who holds a device and those behind
// it, inside the transaction of c, and ends what belonged to a holder that is
// one no longer.
//
// It first locks the rows, so that nothing done for the holder before is still
// on its way. Whoever writes about a device takes its locks in this order:
// device rows (its gateway, the device, what is behind it), then commands, the
// telemetry state, the shadow and the alarms. WhileBound has the device rows
// alone as here; telemetry.Record shares that of the device it records for.
//
// The holder of a device is the owner of its gateway, or of itself when it is
// behind none. A device behind a gateway keeps no binding of its own. When the
// holder stays the same, so does everything else; those who had access to a
// device that moves keep it from when it began.
//
// The number of statements does not depend on how many devices are behind one.
func (r *Registry) changeHands(ctx context.Context, c *ent.Client, deviceID uuid.UUID, how handing, change func() error) (out handed, err error) {
	children, err := r.lockHands(ctx, c, deviceID, how.gateway)
	if err != nil {
		return out, err
	}
	row := func() (*ent.Device, error) { return c.Device.Query().Where(entdevice.ID(deviceID)).Only(ctx) }
	old, err := row()
	if err != nil {
		return out, err
	}
	// Who holds the device, and who holds it for what is behind it.
	owners := func() (self, behind uuid.UUID, err error) {
		if self, err = ownerOf(ctx, c, deviceID); err != nil {
			return self, behind, err
		}
		behind, err = boundOwner(ctx, c, deviceID)
		return self, behind, err
	}
	before, behindBefore, err := owners()
	if err != nil {
		return out, err
	}
	access, err := c.DeviceBinding.Query().Where(devicebinding.DeviceID(holder(old))).All(ctx)
	if err != nil {
		return out, err
	}
	if err := change(); err != nil {
		return out, err
	}
	now, err := row()
	if err != nil {
		return out, err
	}
	if now.ParentID != nil {
		if _, err := c.DeviceBinding.Delete().Where(devicebinding.DeviceID(deviceID)).Exec(ctx); err != nil {
			return out, err
		}
	}
	for ids := range slices.Chunk(children, chunk) {
		if _, err := c.DeviceBinding.Delete().Where(devicebinding.DeviceIDIn(ids...)).Exec(ctx); err != nil {
			return out, err
		}
	}
	after, behindAfter, err := owners()
	if err != nil {
		return out, err
	}

	// One time for all of them.
	// Not the registry's clock: it is compared with when values arrived and
	// bindings were made, which is by the clock of the system.
	at := time.Now().UTC().Truncate(time.Microsecond)
	apply := func(ids []uuid.UUID, before, after uuid.UUID, end bool) error {
		held, changed := before != uuid.Nil, before != after
		out.taken = out.taken || len(ids) > 0 && held && changed
		switch {
		case end || held && changed:
			discarded, err := r.endHolding(ctx, c, ids, held, at)
			out.discarded = append(out.discarded, discarded...)
			return err
		case changed:
			// Nothing was anybody's, but what was recorded so far is not the
			// new holder's either.
			return r.beginHolding(ctx, c, ids, at)
		}
		return nil
	}
	if err := apply([]uuid.UUID{deviceID}, before, after, how.end); err != nil {
		return out, err
	}
	if err := apply(children, behindBefore, behindAfter, false); err != nil {
		return out, err
	}
	moved := now.ParentID != nil && (old.ParentID == nil || *old.ParentID != *now.ParentID)
	if !moved {
		return out, nil
	}
	carried := map[string]time.Time{}
	if before == after && before != uuid.Nil {
		bound, err := c.DeviceBinding.Query().Where(devicebinding.DeviceID(*now.ParentID)).All(ctx)
		if err != nil {
			return out, err
		}
		for _, was := range access {
			if slices.ContainsFunc(bound, func(b *ent.DeviceBinding) bool { return b.UserID == was.UserID }) {
				carried[was.UserID.String()] = accessTo(old, was).Since
			}
		}
	}
	u := c.Device.UpdateOneID(deviceID)
	if len(carried) == 0 {
		u.ClearCarried()
	} else {
		u.SetCarried(carried)
	}
	return out, u.Exec(ctx)
}

// chunk is how many ids one statement names.
const chunk = 1000

// lockHands locks the rows that a change of hands of a device concerns and
// returns those behind it. ErrUnknownDevice if there is no such device.
func (r *Registry) lockHands(ctx context.Context, c *ent.Client, deviceID uuid.UUID, gateway *uuid.UUID) ([]uuid.UUID, error) {
	lock := func(id uuid.UUID) (int, error) {
		return c.Device.Update().Where(entdevice.ID(id)).SetUpdatedAt(r.now()).Save(ctx)
	}
	parent := func() (*uuid.UUID, error) {
		d, err := c.Device.Query().Where(entdevice.ID(deviceID)).Only(ctx)
		if ent.IsNotFound(err) {
			return nil, ErrUnknownDevice
		}
		if err != nil {
			return nil, err
		}
		return d.ParentID, nil
	}
	locked := map[uuid.UUID]bool{deviceID: true}
	old, err := parent()
	if err != nil {
		return nil, err
	}
	var gateways []uuid.UUID
	for _, id := range []*uuid.UUID{old, gateway} {
		if id != nil && !locked[*id] {
			locked[*id] = true
			gateways = append(gateways, *id)
		}
	}
	slices.SortFunc(gateways, compareIDs)
	for _, id := range gateways {
		if _, err := lock(id); err != nil {
			return nil, err
		}
	}
	if n, err := lock(deviceID); err != nil || n == 0 {
		if err == nil {
			err = ErrUnknownDevice
		}
		return nil, err
	}
	// It may have moved before it was locked.
	now, err := parent()
	if err != nil {
		return nil, err
	}
	if now != nil && !locked[*now] {
		if _, err := lock(*now); err != nil {
			return nil, err
		}
	}
	children, err := c.Device.Query().Where(entdevice.ParentID(deviceID)).IDs(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(children, compareIDs)
	for ids := range slices.Chunk(children, chunk) {
		if _, err := c.Device.Update().Where(entdevice.IDIn(ids...)).SetUpdatedAt(r.now()).Save(ctx); err != nil {
			return nil, err
		}
	}
	return children, nil
}

func compareIDs(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) }

// ownerOf is who holds a device, uuid.Nil if nobody.
func ownerOf(ctx context.Context, c *ent.Client, deviceID uuid.UUID) (uuid.UUID, error) {
	d, err := c.Device.Query().Where(entdevice.ID(deviceID)).Only(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	return boundOwner(ctx, c, holder(d))
}

// boundOwner is who is bound to a device as its owner, uuid.Nil if nobody.
func boundOwner(ctx context.Context, c *ent.Client, deviceID uuid.UUID) (uuid.UUID, error) {
	b, err := c.DeviceBinding.Query().
		Where(devicebinding.DeviceID(deviceID), devicebinding.RoleEQ(devicebinding.RoleOwner)).Only(ctx)
	if ent.IsNotFound(err) {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, err
	}
	return b.UserID, nil
}

// endHolding deletes what belonged to the holder of devices and returns the
// object keys of the recordings, recorded as trash. held says that there was a
// holder, whose names for the devices go too.
func (r *Registry) endHolding(ctx context.Context, c *ent.Client, devices []uuid.UUID, held bool, at time.Time) ([]string, error) {
	var discarded []string
	for ids := range slices.Chunk(devices, chunk) {
		if held {
			if err := c.Device.Update().Where(entdevice.IDIn(ids...)).SetName("").Exec(ctx); err != nil {
				return nil, err
			}
		}
		keys, err := c.ChatMessage.Query().Where(chatmessage.AudioKeyNotNil(),
			chatmessage.HasSessionWith(chatsession.DeviceIDIn(ids...))).Select(chatmessage.FieldAudioKey).Strings(ctx)
		if err != nil {
			return nil, err
		}
		if err := (blobtrash.Bin{Store: r.store}).Discard(ctx, keys...); err != nil {
			return nil, err
		}
		discarded = append(discarded, keys...)
		// The messages go with their sessions.
		if _, err := c.ChatSession.Delete().Where(chatsession.DeviceIDIn(ids...)).Exec(ctx); err != nil {
			return nil, err
		}
		if err := withdrawUnused(ctx, c, ids...); err != nil {
			return nil, err
		}
		if _, err := c.VoiceDeviceSetting.Delete().Where(voicedevicesetting.DeviceIDIn(ids...)).Exec(ctx); err != nil {
			return nil, err
		}
		// The holder's consents end, and what was recorded was theirs.
		samples, err := endWakeConsents(ctx, c, ids, at)
		if err != nil {
			return nil, err
		}
		if err := (blobtrash.Bin{Store: r.store}).Discard(ctx, samples...); err != nil {
			return nil, err
		}
		discarded = append(discarded, samples...)
		// The next holder's device says again what it offers.
		if _, err := c.DeviceManifest.Delete().Where(devicemanifest.DeviceIDIn(ids...)).Exec(ctx); err != nil {
			return nil, err
		}
		if err := c.PendingCommand.Update().Where(pendingcommand.DeviceIDIn(ids...),
			pendingcommand.StatusEQ(pendingcommand.StatusPending)).
			SetStatus(pendingcommand.StatusCancelled).SetFinishedAt(r.now()).Exec(ctx); err != nil {
			return nil, err
		}
		// An upgrade that the holder started is theirs; a campaign goes on.
		if err := c.OTARecord.Update().Where(otarecord.DeviceIDIn(ids...), otarecord.Open(true),
			otarecord.SourceEQ(otarecord.SourceOwner)).SetStatus(otarecord.StatusCancelled).SetOpen(false).
			SetError("device_changed_hands").SetAwaitingRestart(false).SetFinishedAt(r.now()).Exec(ctx); err != nil {
			return nil, err
		}
	}
	return discarded, r.beginHolding(ctx, c, devices, at)
}

// endWakeConsents ends the owners' consents about the wake words of devices,
// to the second check and to recordings, deletes what was recorded and returns
// the object keys of it, not yet discarded. The consents stay as the record
// that they were given.
func endWakeConsents(ctx context.Context, c *ent.Client, ids []uuid.UUID, at time.Time) ([]string, error) {
	if err := c.WakeCheckConsent.Update().Where(wakecheckconsent.DeviceIDIn(ids...), wakecheckconsent.RevokedAtIsNil()).
		SetRevokedAt(at).Exec(ctx); err != nil {
		return nil, err
	}
	// The consent first: whoever records writes it, and waits.
	if err := c.WakeConsent.Update().Where(wakeconsent.DeviceIDIn(ids...), wakeconsent.RevokedAtIsNil()).
		SetRevokedAt(at).Exec(ctx); err != nil {
		return nil, err
	}
	keys, err := c.WakeSample.Query().Where(wakesample.DeviceIDIn(ids...)).Select(wakesample.FieldBlobKey).Strings(ctx)
	if err != nil {
		return nil, err
	}
	_, err = c.WakeSample.Delete().Where(wakesample.DeviceIDIn(ids...)).Exec(ctx)
	return keys, err
}

// EndWakeConsentsOf does the same for every device on which a consent of a user
// is in force, as when their account is disabled. Call it in the transaction
// that writes the user's row first; it returns the object keys of the deleted
// recordings, recorded as trash.
func (r *Registry) EndWakeConsentsOf(ctx context.Context, userID uuid.UUID) ([]string, error) {
	c := r.store.Client(ctx)
	var recording, checking []struct {
		DeviceID uuid.UUID `json:"device_id"`
	}
	if err := c.WakeConsent.Query().Where(wakeconsent.UserID(userID), wakeconsent.RevokedAtIsNil()).
		Select(wakeconsent.FieldDeviceID).Scan(ctx, &recording); err != nil {
		return nil, err
	}
	if err := c.WakeCheckConsent.Query().Where(wakecheckconsent.UserID(userID), wakecheckconsent.RevokedAtIsNil()).
		Select(wakecheckconsent.FieldDeviceID).Scan(ctx, &checking); err != nil {
		return nil, err
	}
	var devices []uuid.UUID
	for _, row := range append(recording, checking...) {
		devices = append(devices, row.DeviceID)
	}
	slices.SortFunc(devices, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	var discarded []string
	for ids := range slices.Chunk(slices.Compact(devices), chunk) {
		keys, err := endWakeConsents(ctx, c, ids, r.now())
		if err != nil {
			return nil, err
		}
		if err := (blobtrash.Bin{Store: r.store}).Discard(ctx, keys...); err != nil {
			return nil, err
		}
		discarded = append(discarded, keys...)
	}
	return discarded, nil
}

// beginHolding marks on devices that a new holding, or none, starts at at: the
// values known so far are forgotten, the alarms going on are closed (a
// condition that still holds raises a new one with the next report), and no
// claim code made before is of use.
func (r *Registry) beginHolding(ctx context.Context, c *ent.Client, devices []uuid.UUID, at time.Time) error {
	for ids := range slices.Chunk(devices, chunk) {
		if _, err := c.TelemetryState.Delete().Where(telemetrystate.DeviceIDIn(ids...)).Exec(ctx); err != nil {
			return err
		}
		if _, err := c.DeviceShadow.Delete().Where(deviceshadow.DeviceIDIn(ids...)).Exec(ctx); err != nil {
			return err
		}
		if err := c.Alarm.Update().Where(alarm.DeviceIDIn(ids...), alarm.Active(true)).
			SetActive(false).SetClearedAt(at).Exec(ctx); err != nil {
			return err
		}
		if _, err := revokeClaims(ctx, c, r.now(), ids...); err != nil {
			return err
		}
		if err := c.Device.Update().Where(entdevice.IDIn(ids...)).SetHeldSince(at).ClearCarried().Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}
