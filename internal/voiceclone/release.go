package voiceclone

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voiceslot"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

func releasable(now time.Time) predicate.VoiceSlot {
	return voiceslot.And(voiceslot.StateEQ(voiceslot.StateReleasing),
		voiceslot.Or(voiceslot.ReleaseAtIsNil(), voiceslot.ReleaseAtLTE(now)))
}

func (s *Service) release(ctx context.Context, only ...predicate.VoiceSlot) error {
	all := slotsCtx(ctx)
	rows, err := s.store.Client(all).VoiceSlot.Query().Where(releasable(s.now())).Where(only...).
		Order(voiceslot.ByReleaseAt(), voiceslot.ByID()).Limit(batch).All(all)
	if err != nil {
		return fmt.Errorf("voiceclone: slots to release: %w", err)
	}
	var failed []error
	for _, row := range rows {
		now := s.now()
		n, err := s.store.Client(all).VoiceSlot.Update().Where(voiceslot.ID(row.ID), releasable(now)).
			SetReleaseAt(now.Add(s.o.Lease)).Save(all)
		if err == nil && n == 1 {
			err = s.releaseOne(ctx, row)
		}
		if err != nil {
			failed = append(failed, fmt.Errorf("voiceclone: release a slot: %w", err))
		}
	}
	return errors.Join(failed...)
}

// Release releases the slot of a deleted voice at once, if nothing keeps it.
// What fails is tried again by Run, so the error matters to nobody.
func (s *Service) Release(ctx context.Context, voiceID uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := s.release(ctx, voiceslot.VoiceID(voiceID)); err != nil {
		s.o.Log.Warn("could not release a voice slot, it will be retried", "error", err)
	}
}

func (s *Service) releaseOne(ctx context.Context, row *ent.VoiceSlot) error {
	all := slotsCtx(ctx)
	c := s.store.Client(all)
	kept, left := false, -1
	retry := func(cause error) error {
		backoff := s.o.Retry << min(row.Attempts, 10)
		s.releaseFailed.WithLabelValues(row.Provider).Inc()
		return errors.Join(cause, c.VoiceSlot.UpdateOneID(row.ID).AddAttempts(1).
			SetReleaseAt(s.now().Add(min(backoff, maxBackoff))).Exec(all))
	}
	// A slot no recording was handed over for holds no voice of anybody.
	if row.Trained || !row.Listed {
		platform := tenancy.Bypass(ctx, tenancy.ServiceDefaults)
		credential, err := s.store.Client(platform).ProviderCredential.Query().
			Where(providercredential.ID(row.CredentialID)).Only(platform)
		switch {
		case ent.IsNotFound(err):
			// There is no account left to ask: the slot is never used again.
			kept = row.Listed
			s.o.Log.Warn("the set-up of a voice to delete is gone: delete it in the vendor's console",
				"credential_id", row.CredentialID, "speaker_id", row.SpeakerID)
		case err != nil:
			return err
		case !credential.Enabled:
			return retry(nil)
		default:
			p, err := s.open(ctx, credential)
			if err != nil {
				return retry(err)
			}
			if p != nil {
				call, cancel := context.WithTimeout(ctx, s.o.Lease*3/4)
				defer cancel()
				switch left, err = forget(ctx, call, s.store, p, row); {
				case errors.Is(err, core.ErrCloneKept):
					kept = true
				case err != nil:
					return retry(err)
				}
			}
		}
	}
	if !row.Listed {
		return c.VoiceSlot.DeleteOneID(row.ID).Exec(all)
	}
	free := c.VoiceSlot.UpdateOneID(row.ID).SetState(voiceslot.StateFree).ClearVoiceID().ClearReleaseAt().
		SetAttempts(0).SetTrained(false).ClearOverwriteBefore().SetFreeAfter(s.now().Add(s.o.Quarantine))
	if kept {
		s.o.Log.Warn("a deleted voice stays at the vendor: its slot is not used again", "speaker_id", row.SpeakerID)
		free.SetUnusable(true)
	}
	if left >= 0 {
		free.SetTrainingsLeft(left)
	}
	return free.Exec(all)
}

// forget has the vendor forget what is in a slot and returns how often the slot
// can then be trained, -1 if unsaid. The overwriting uses a training, so what
// is about to be done is noted first: after a lost answer the vendor is asked,
// and nothing is done twice.
func forget(ctx, call context.Context, s *store.Store, p core.CloneVendor, row *ent.VoiceSlot) (left int, err error) {
	if !row.Listed { // an id of our own, deleted and not used again
		return -1, p.DeleteClone(call, row.SpeakerID)
	}
	status, err := p.CloneStatus(call, row.SpeakerID)
	switch {
	case errors.Is(err, core.ErrSlotUnusable): // not the account's: ask to delete
	case err != nil:
		return -1, err
	case row.OverwriteBefore != nil && status.TrainingsLeft >= 0 && status.TrainingsLeft < *row.OverwriteBefore:
		return status.TrainingsLeft, nil
	default:
		all := slotsCtx(ctx)
		if err := s.Client(all).VoiceSlot.UpdateOneID(row.ID).SetOverwriteBefore(status.TrainingsLeft).Exec(all); err != nil {
			return -1, err
		}
	}
	if err := p.DeleteClone(call, row.SpeakerID); err != nil {
		return -1, err
	}
	if status, err := p.CloneStatus(call, row.SpeakerID); err == nil {
		return status.TrainingsLeft, nil
	}
	return -1, nil
}

// overwriteWithin bounds how long the deletion of a set-up waits for its
// vendor.
const overwriteWithin = 20 * time.Second

// Overwrite has the vendor, p, forget the voices in the slots of a set-up that
// is about to be deleted, as far as that works in good time. A slot it does not
// reach is never used again once the set-up is gone.
func Overwrite(ctx context.Context, s *store.Store, p core.CloneVendor, credentialID uuid.UUID) error {
	call, cancel := context.WithTimeout(ctx, overwriteWithin)
	defer cancel()
	all := slotsCtx(ctx)
	rows, err := s.Client(all).VoiceSlot.Query().Where(voiceslot.CredentialID(credentialID), voiceslot.Listed(true),
		voiceslot.Trained(true), voiceslot.Unusable(false)).Order(voiceslot.ByID()).All(all)
	if err != nil {
		return fmt.Errorf("voiceclone: slots to overwrite: %w", err)
	}
	var failed []error
	for _, row := range rows {
		left, err := forget(ctx, call, s, p, row)
		up := s.Client(all).VoiceSlot.UpdateOneID(row.ID)
		switch {
		case errors.Is(err, core.ErrCloneKept):
			up.SetUnusable(true)
		case err != nil:
			failed = append(failed, err)
			continue
		default:
			up.SetTrained(false).ClearOverwriteBefore()
			if left >= 0 {
				up.SetTrainingsLeft(left)
			}
		}
		if err := up.Exec(all); err != nil {
			return err
		}
	}
	return errors.Join(failed...)
}
