// Package voiceprint is what the API and accounts know about voiceprints: what
// may be told about one, what can be done with them, and what removing one
// entails. The voice capability implements it, in its package enrolment, and
// the server's wiring hands that to the API.
//
// Voiceprints are biometric data: they are sealed with the server's master key,
// never logged and never shown to anybody. Recordings are not stored.
//
// Every method needs a context bound to the tenant.
package voiceprint

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmemory"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/familymember"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voicedevicesetting"
	entvoiceprint "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voiceprint"
)

// Recordings is the number of them an enrolment takes.
const Recordings = 3

// State of a member's voiceprint, as the app contract names it.
type State string

// The states.
const (
	None           State = "none"
	Enrolled       State = "enrolled"
	NeedsEnrolment State = "needs_enrolment"
)

// Status is what may be told about a voiceprint.
type Status struct {
	State       State
	ConsentedAt *time.Time
}

// The voice locks of a device, as the app contract names them.
const (
	LockOff    = "off"
	LockSoft   = "soft"
	LockStrict = "strict"
)

// Errors that callers may test with errors.Is.
var (
	ErrNotFound    = errors.New("voiceprint: there is no such member")
	ErrMismatch    = errors.New("voiceprint: the recordings are not of one speaker")
	ErrTooSimilar  = errors.New("voiceprint: the voice cannot be told apart from another member's")
	ErrUnavailable = errors.New("voiceprint: the speaker service is not available")
	ErrNeedsEnrol  = errors.New("voiceprint: nobody has an enrolled voiceprint")

	ErrUnsupported = errors.New("voiceprint: not a mono 16-bit WAV of 16 to 48 kHz")
	ErrTooShort    = errors.New("voiceprint: the recording is too short")
	ErrTooLong     = errors.New("voiceprint: the recording is too long")
	ErrTooNoisy    = errors.New("voiceprint: the recording is too noisy")
)

// Service manages the voiceprints of a tenant's users.
type Service interface {
	// Configured reports whether voiceprints can be made for the tenant.
	Configured(ctx context.Context) (bool, error)
	// Statuses says for each member of the account that has a voiceprint what
	// may be told about it; the others have none.
	Statuses(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]Status, error)
	// Usable reports whether the account has a voiceprint that can be compared.
	Usable(ctx context.Context, userID uuid.UUID) (bool, error)
	// Enrol makes a member's voiceprint from recordings in WAV files, replacing
	// what there was. Nothing changes if it fails.
	Enrol(ctx context.Context, userID, memberID uuid.UUID, recordings [][]byte, consented time.Time) error
	// Delete removes a member's voiceprint, if there is one.
	Delete(ctx context.Context, userID, memberID uuid.UUID) error
	// VoiceLocks returns the voice lock of those devices that have one other
	// than off.
	VoiceLocks(ctx context.Context, deviceIDs []uuid.UUID) (map[uuid.UUID]string, error)
	// SetLock sets the voice lock of a device that the account owns. A lock
	// needs a usable voiceprint: ask Usable first, which may call the speaker
	// service and so does not belong in a transaction, and call Changed
	// afterwards.
	SetLock(ctx context.Context, userID, deviceID uuid.UUID, lock string) error
	// Changed tells every node that the family of the account has changed.
	Changed(ctx context.Context, userID uuid.UUID)
}

// Forget removes what was remembered of a member by their voice: their own
// memory, and whose the things were that they surely said. The messages keep
// the name, and belong to nobody's memory any more.
func Forget(ctx context.Context, db *ent.Client, memberID uuid.UUID) error {
	// An enrolment under way must not bring back what is being taken away.
	if err := db.FamilyMember.UpdateOneID(memberID).AddVoiceRevision(1).Exec(ctx); err != nil {
		return fmt.Errorf("voiceprint: note the deletion: %w", err)
	}
	if _, err := db.ChatMemory.Delete().Where(chatmemory.MemberID(memberID)).Exec(ctx); err != nil {
		return fmt.Errorf("voiceprint: forget a member: %w", err)
	}
	if err := db.ChatMessage.Update().Where(chatmessage.SpeakerMemberID(memberID)).ClearSpeakerMemberID().Exec(ctx); err != nil {
		return fmt.Errorf("voiceprint: forget who spoke: %w", err)
	}
	return nil
}

// Unlock turns the voice lock of the account's devices off if the account has
// no voiceprint left that model computed; "" counts all. It belongs in the
// transaction that removes one.
func Unlock(ctx context.Context, c *ent.Client, userID uuid.UUID, model string) error {
	q := c.Voiceprint.Query().Where(entvoiceprint.HasMemberWith(familymember.OwnerUserID(userID)))
	if model != "" {
		q.Where(entvoiceprint.Model(model))
	}
	left, err := q.Exist(ctx)
	if err != nil || left {
		return err
	}
	var ids []uuid.UUID
	if err := c.DeviceBinding.Query().
		Where(devicebinding.UserID(userID), devicebinding.RoleEQ(devicebinding.RoleOwner)).
		Select(devicebinding.FieldDeviceID).Scan(ctx, &ids); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	return c.VoiceDeviceSetting.Update().
		Where(voicedevicesetting.DeviceIDIn(ids...), voicedevicesetting.VoiceLockNEQ(voicedevicesetting.VoiceLockOff)).
		SetVoiceLock(voicedevicesetting.VoiceLockOff).Exec(ctx)
}
