package voiceclone

import (
	"context"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voiceslot"
)

// claim gives the voice a speaker id of the set-up, inside the caller's
// transaction. Two claims of one slot cannot both succeed: the update is
// conditional, and waits for one that is under way.
func (s *Service) claim(ctx context.Context, c *ent.Client, v vendor, voiceID uuid.UUID) (string, error) {
	ctx = slotsCtx(ctx)
	if !v.cloner.NeedsSlots() {
		speaker := "v" + compact(store.NewID().String())
		create := c.VoiceSlot.Create().SetCredentialID(v.row.ID).SetProvider(v.row.Provider).SetSpeakerID(speaker).
			SetListed(false).SetState(voiceslot.StateHeld).SetVoiceID(voiceID)
		if v.row.TenantID != nil {
			create.SetTenantID(*v.row.TenantID)
		}
		return speaker, create.Exec(ctx)
	}
	now := s.now()
	free, err := c.VoiceSlot.Query().Where(voiceslot.CredentialID(v.row.ID), voiceslot.StateEQ(voiceslot.StateFree),
		voiceslot.Provider(v.row.Provider), voiceslot.Listed(true), voiceslot.Removed(false), voiceslot.Unusable(false),
		voiceslot.TrainingsLeftNEQ(0),
		voiceslot.Or(voiceslot.FreeAfterIsNil(), voiceslot.FreeAfterLTE(now))).
		Order(voiceslot.ByID()).All(ctx)
	if err != nil {
		return "", err
	}
	for _, slot := range free {
		n, err := c.VoiceSlot.Update().Where(voiceslot.ID(slot.ID), voiceslot.StateEQ(voiceslot.StateFree),
			voiceslot.CredentialID(v.row.ID), voiceslot.Removed(false)).SetState(voiceslot.StateHeld).SetVoiceID(voiceID).Save(ctx)
		if err != nil {
			return "", err
		}
		if n == 1 {
			return slot.SpeakerID, nil
		}
	}
	return "", ErrUnavailable
}
