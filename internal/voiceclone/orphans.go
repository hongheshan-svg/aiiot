package voiceclone

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/agent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voice"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voiceslot"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/voicelib"
)

// orphans ends the voices whose set-up has been deleted: they cannot speak any
// more, have to be made again and count towards no limit. ctx says which
// voices are looked at, narrowed by only.
func (s *Service) orphans(ctx context.Context, only ...predicate.Voice) error {
	live := append([]predicate.Voice{voice.KindEQ(voice.KindCloned), voice.StatusNEQ(voice.StatusFailed),
		voice.CredentialIDNotNil()}, only...)
	var used []struct {
		CredentialID uuid.UUID `json:"credential_id"`
	}
	err := s.store.Client(ctx).Voice.Query().Where(live...).GroupBy(voice.FieldCredentialID).Scan(ctx, &used)
	if err != nil {
		return fmt.Errorf("voiceclone: set-ups of voices: %w", err)
	}
	if len(used) == 0 {
		return nil
	}
	gone := make([]uuid.UUID, len(used))
	for i, u := range used {
		gone[i] = u.CredentialID
	}
	platform := tenancy.Bypass(ctx, tenancy.ServiceDefaults)
	there, err := s.store.Client(platform).ProviderCredential.Query().Where(providercredential.IDIn(gone...)).IDs(platform)
	if err != nil {
		return fmt.Errorf("voiceclone: set-ups of voices: %w", err)
	}
	gone = slices.DeleteFunc(gone, func(id uuid.UUID) bool { return slices.Contains(there, id) })
	if len(gone) == 0 {
		return nil
	}
	rows, err := s.store.Client(ctx).Voice.Query().Where(live...).Where(voice.CredentialIDIn(gone...)).Limit(batch).All(ctx)
	if err != nil {
		return fmt.Errorf("voiceclone: voices without a set-up: %w", err)
	}
	for _, v := range rows {
		if err := s.orphan(tenancy.WithTenant(ctx, v.TenantID), v.ID); err != nil {
			return fmt.Errorf("voiceclone: voice %s: %w", v.ID, err)
		}
	}
	return nil
}

func (s *Service) orphan(ctx context.Context, id uuid.UUID) error {
	var keys []string
	err := s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		// The write first, as when a voice is deleted: a worker that is
		// finishing it then waits, and what is read is its last state.
		n, err := c.Voice.Update().Where(voice.ID(id), voice.StatusNEQ(voice.StatusFailed)).SetUpdatedAt(s.now()).Save(ctx)
		if err != nil || n == 0 {
			return err
		}
		v, err := c.Voice.Get(ctx, id)
		if err != nil {
			return err
		}
		keys = voicelib.Objects(v)
		if err := c.Voice.UpdateOneID(id).SetStatus(voice.StatusFailed).SetFailureCode(core.CloneProviderError).
			SetProviderVoiceID(id.String()).SetRecordingKey("").SetSampleKey("").ClearFillerKeys().ClearFillerDue().
			ClearLeaseUntil().Exec(ctx); err != nil {
			return err
		}
		if err := s.trash.Discard(ctx, keys...); err != nil {
			return err
		}
		if err := c.Agent.Update().Where(agent.VoiceID(id)).ClearVoiceID().Exec(ctx); err != nil {
			return err
		}
		all := slotsCtx(ctx)
		return c.VoiceSlot.Update().Where(voiceslot.VoiceID(id)).
			SetState(voiceslot.StateReleasing).SetReleaseAt(s.now()).Exec(all)
	})
	if err != nil {
		return err
	}
	s.trash.Empty(ctx, keys...)
	return nil
}
