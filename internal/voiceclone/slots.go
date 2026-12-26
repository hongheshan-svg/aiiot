package voiceclone

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voiceslot"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// ErrSlotTaken: a speaker id is already listed for another set-up of the same
// owner, where it would be given out twice.
var ErrSlotTaken = errors.New("voiceclone: the speaker slot is listed for another set-up")

// SlotCounts says how the bought slots of a set-up are used.
type SlotCounts struct {
	Total, Used, Free int
	// Spent can be trained no more.
	Spent int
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
		if r.Retired {
			continue
		}
		ids = append(ids, r.SpeakerID)
		switch {
		case r.State != voiceslot.StateFree:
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
// uuid.Nil for the platform. A removed slot that holds a voice goes once the
// voice has. ctx carries the transaction of the caller, if any.
func SetSlots(ctx context.Context, s *store.Store, tenant, credentialID uuid.UUID, ids []string) error {
	ctx = slotsCtx(ctx)
	return s.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		owner := voiceslot.TenantIDIsNil()
		if tenant != uuid.Nil {
			owner = voiceslot.TenantID(tenant)
		}
		if len(ids) > 0 {
			taken, err := c.VoiceSlot.Query().Where(owner, voiceslot.CredentialIDNEQ(credentialID),
				voiceslot.SpeakerIDIn(ids...), voiceslot.Retired(false)).Exist(ctx)
			if err != nil {
				return err
			}
			if taken {
				return ErrSlotTaken
			}
		}
		rows, err := c.VoiceSlot.Query().Where(voiceslot.CredentialID(credentialID), voiceslot.Listed(true)).All(ctx)
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, r := range rows {
			known[r.SpeakerID] = true
			keep := slices.Contains(ids, r.SpeakerID)
			switch {
			case keep && r.Retired:
				err = c.VoiceSlot.UpdateOne(r).SetRetired(false).Exec(ctx)
			case keep:
			case r.State == voiceslot.StateFree:
				// Unless it was claimed this moment.
				var n int
				n, err = c.VoiceSlot.Delete().Where(voiceslot.ID(r.ID), voiceslot.StateEQ(voiceslot.StateFree)).Exec(ctx)
				if err == nil && n == 0 {
					err = c.VoiceSlot.UpdateOne(r).SetRetired(true).Exec(ctx)
				}
			default:
				err = c.VoiceSlot.UpdateOne(r).SetRetired(true).Exec(ctx)
			}
			if err != nil {
				return err
			}
		}
		for _, id := range ids {
			if known[id] {
				continue
			}
			known[id] = true
			create := c.VoiceSlot.Create().SetCredentialID(credentialID).SetSpeakerID(id)
			if tenant != uuid.Nil {
				create.SetTenantID(tenant)
			}
			if err := create.Exec(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}
