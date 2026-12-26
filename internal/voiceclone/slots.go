package voiceclone

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voiceslot"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// ErrSlotTaken: a speaker id is listed for another set-up, or somebody else's
// voice is in it.
var ErrSlotTaken = errors.New("voiceclone: the speaker slot is listed for another set-up")

// SlotCounts says how the bought slots of a set-up are used.
type SlotCounts struct {
	Total, Used, Free int
	// Spent can be trained no more.
	Spent int
	// Retired still have a deleted voice at the vendor and are never used
	// again.
	Retired int
}

func slotsCtx(ctx context.Context) context.Context { return tenancy.Bypass(ctx, tenancy.VoiceSlots) }

// Slots returns the listed speaker ids of a set-up and how they are used. The
// caller has checked that the set-up is one the operator may see.
func Slots(ctx context.Context, s *store.Store, credentialID uuid.UUID) ([]string, SlotCounts, error) {
	ctx = slotsCtx(ctx)
	rows, err := s.Client(ctx).VoiceSlot.Query().
		Where(voiceslot.CredentialID(credentialID), voiceslot.Listed(true)).Order(voiceslot.ByID()).All(ctx)
	if err != nil {
		return nil, SlotCounts{}, fmt.Errorf("voiceclone: slots: %w", err)
	}
	ids, n := []string{}, SlotCounts{}
	for _, r := range rows {
		if r.State != voiceslot.StateFree {
			n.Used++
		}
		if r.Removed {
			continue
		}
		ids = append(ids, r.SpeakerID)
		switch {
		case r.State != voiceslot.StateFree:
		case r.Unusable:
			n.Retired++
		case r.TrainingsLeft == 0:
			n.Spent++
		default:
			n.Free++
		}
	}
	n.Total = len(ids)
	return ids, n, nil
}

// SetSlots replaces the list of speaker ids of a set-up, whose owner is tenant,
// uuid.Nil for the platform. A speaker id has one row whatever lists it, so
// that moving it between set-ups keeps the voice that is in it and what is
// known of it. ctx carries the transaction of the caller, if any.
func SetSlots(ctx context.Context, s *store.Store, tenant, credentialID uuid.UUID, ids []string) error {
	ctx = slotsCtx(ctx)
	err := s.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		off := c.VoiceSlot.Update().Where(voiceslot.CredentialID(credentialID), voiceslot.Listed(true))
		if len(ids) > 0 {
			off.Where(voiceslot.SpeakerIDNotIn(ids...))
		}
		if err := off.SetRemoved(true).Exec(ctx); err != nil || len(ids) == 0 {
			return err
		}
		credential, err := c.ProviderCredential.Get(ctx, credentialID)
		if err != nil {
			return err
		}
		done := map[string]bool{}
		for _, id := range ids {
			if done[id] {
				continue
			}
			done[id] = true
			if err := list(ctx, c, tenant, credential, id); err != nil {
				return err
			}
		}
		return nil
	})
	if ent.IsConstraintError(err) {
		return ErrSlotTaken // another set-up listed it this moment
	}
	return err
}

// list puts one speaker id on the list of a set-up.
func list(ctx context.Context, c *ent.Client, tenant uuid.UUID, credential *ent.ProviderCredential, id string) error {
	create := func() *ent.VoiceSlotCreate {
		create := c.VoiceSlot.Create().SetCredentialID(credential.ID).SetProvider(credential.Provider).SetSpeakerID(id)
		if tenant != uuid.Nil {
			create.SetTenantID(tenant)
		}
		return create
	}
	row, err := c.VoiceSlot.Query().Where(voiceslot.Provider(credential.Provider), voiceslot.SpeakerID(id)).Only(ctx)
	switch {
	case ent.IsNotFound(err):
		return create().Exec(ctx)
	case err != nil:
		return err
	case !row.Listed:
		return ErrSlotTaken // the platform made it up for a voice
	case row.CredentialID == credential.ID:
		return c.VoiceSlot.UpdateOne(row).SetRemoved(false).Exec(ctx)
	}
	if !row.Removed {
		there, err := c.ProviderCredential.Query().Where(providercredential.ID(row.CredentialID)).Exist(ctx)
		if err != nil {
			return err
		}
		if there {
			return ErrSlotTaken
		}
	}
	owner := uuid.Nil
	if row.TenantID != nil {
		owner = *row.TenantID
	}
	if owner == tenant {
		n, err := c.VoiceSlot.Update().Where(voiceslot.ID(row.ID), voiceslot.CredentialID(row.CredentialID)).
			SetCredentialID(credential.ID).SetRemoved(false).Save(ctx)
		if err == nil && n == 0 {
			return ErrSlotTaken
		}
		return err
	}
	// The row passes to another owner, which only an empty slot may.
	n, err := c.VoiceSlot.Delete().Where(voiceslot.ID(row.ID), voiceslot.StateEQ(voiceslot.StateFree)).Exec(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrSlotTaken
	}
	return create().SetTrainingsLeft(row.TrainingsLeft).SetUnusable(row.Unusable).
		SetNillableFreeAfter(row.FreeAfter).Exec(ctx)
}
