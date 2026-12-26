// Package voicelib is what app users see of the voices: the preset voices of the
// tenant and their own cloned ones. Making a cloned voice is the work of
// package voiceclone; deleting one is here.
//
// Every method needs a context bound to the tenant.
package voicelib

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/agent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voice"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voiceslot"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// ErrPreset: preset voices cannot be deleted.
var ErrPreset = errors.New("voicelib: a preset voice cannot be deleted")

// Library is safe for concurrent use.
type Library struct {
	Store *store.Store
	Trash blobtrash.Bin
	// Audit, if set, runs in the transaction that deletes a voice for its user.
	Audit func(ctx context.Context, userID, voiceID uuid.UUID) error
}

// Filter narrows a list.
type Filter struct {
	// Language is a BCP 47 tag; "zh" also matches "zh-CN". Empty matches all.
	Language string
}

func (f Filter) predicates() []predicate.Voice {
	if f.Language == "" {
		return nil
	}
	return []predicate.Voice{voice.Or(voice.Language(f.Language), voice.LanguageHasPrefix(f.Language+"-"))}
}

func visible(userID uuid.UUID) predicate.Voice {
	return voice.Or(
		voice.And(voice.KindEQ(voice.KindPreset), voice.Enabled(true)),
		voice.And(voice.KindEQ(voice.KindCloned), voice.OwnerUserID(userID)),
	)
}

// Get returns an enabled preset voice or one of the user's cloned voices.
// ent's not-found error means that there is none.
func (l Library) Get(ctx context.Context, userID, id uuid.UUID) (*ent.Voice, error) {
	return l.Store.Client(ctx).Voice.Query().Where(voice.ID(id), visible(userID)).Only(ctx)
}

// Choosable reports whether a character of the user may speak with the voice.
func (l Library) Choosable(ctx context.Context, userID, id uuid.UUID, cloning bool) (bool, error) {
	v, err := l.Get(ctx, userID, id)
	if ent.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("voicelib: %w", err)
	}
	return v.Status == voice.StatusReady && (v.Kind == voice.KindPreset || cloning), nil
}

// Cloned lists the user's cloned voices, newest first, after the id after.
func (l Library) Cloned(ctx context.Context, userID, after uuid.UUID, limit int, f Filter) ([]*ent.Voice, error) {
	q := l.Store.Client(ctx).Voice.Query().
		Where(voice.KindEQ(voice.KindCloned), voice.OwnerUserID(userID)).Where(f.predicates()...)
	if after != uuid.Nil {
		q.Where(voice.IDLT(after))
	}
	return q.Order(voice.ByID(sql.OrderDesc())).Limit(limit).All(ctx)
}

// Presets lists the enabled preset voices, oldest first, after the id after.
func (l Library) Presets(ctx context.Context, after uuid.UUID, limit int, f Filter) ([]*ent.Voice, error) {
	q := l.Store.Client(ctx).Voice.Query().
		Where(voice.KindEQ(voice.KindPreset), voice.Enabled(true)).Where(f.predicates()...)
	if after != uuid.Nil {
		q.Where(voice.IDGT(after))
	}
	return q.Order(voice.ByID()).Limit(limit).All(ctx)
}

// Delete removes a cloned voice of the user, in any state: with it go the
// recording and the sample, and characters that used it get the default voice.
// Its speaker slot is released: the vendor is asked to delete the voice in the
// background, and the slot is not used again before.
func (l Library) Delete(ctx context.Context, userID, id uuid.UUID) error {
	v, err := l.Get(ctx, userID, id)
	if err != nil {
		return err
	}
	if v.Kind == voice.KindPreset {
		return ErrPreset
	}
	var keys []string
	err = l.Store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		var err error
		if keys, err = l.remove(ctx, voice.ID(v.ID)); err != nil || l.Audit == nil {
			return err
		}
		return l.Audit(ctx, userID, v.ID)
	})
	if err != nil {
		return fmt.Errorf("voicelib: delete: %w", err)
	}
	l.Trash.Empty(ctx, keys...)
	return nil
}

// Forget deletes every cloned voice of a user, inside the caller's
// transaction, and returns the object keys of their recordings and samples,
// which it has discarded: empty the trash of them once the transaction has been
// committed.
func (l Library) Forget(ctx context.Context, userID uuid.UUID) ([]string, error) {
	return l.remove(ctx, voice.And(voice.KindEQ(voice.KindCloned), voice.OwnerUserID(userID)))
}

func (l Library) remove(ctx context.Context, which predicate.Voice) (keys []string, err error) {
	err = l.Store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		keys = nil
		// The write first: a worker that is finishing one of them then waits,
		// and what is read below is its last state.
		if err := c.Voice.Update().Where(which).SetUpdatedAt(time.Now()).Exec(ctx); err != nil {
			return err
		}
		list, err := c.Voice.Query().Where(which).All(ctx)
		if err != nil || len(list) == 0 {
			return err
		}
		ids := make([]uuid.UUID, len(list))
		for i, v := range list {
			ids[i] = v.ID
			keys = append(keys, Objects(v)...)
			if err := releaseSlot(ctx, c, v); err != nil {
				return err
			}
		}
		if err := l.Trash.Discard(ctx, keys...); err != nil {
			return err
		}
		if err := c.Agent.Update().Where(agent.VoiceIDIn(ids...)).ClearVoiceID().Exec(ctx); err != nil {
			return err
		}
		_, err = c.Voice.Delete().Where(voice.IDIn(ids...)).Exec(ctx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("voicelib: remove: %w", err)
	}
	return keys, nil
}

// Objects are the keys of everything stored of a cloned voice.
func Objects(v *ent.Voice) []string {
	keys := []string{v.SampleKey, v.RecordingKey}
	for _, k := range v.FillerKeys {
		keys = append(keys, k...)
	}
	return slices.DeleteFunc(keys, func(k string) bool { return k == "" })
}

// releaseSlot hands the speaker slot of a voice to the release job. A node
// that may still be telling the vendor about the voice is waited for.
func releaseSlot(ctx context.Context, c *ent.Client, v *ent.Voice) error {
	at := time.Now().UTC()
	if v.Status == voice.StatusTraining && v.LeaseUntil != nil && v.LeaseUntil.After(at) {
		at = *v.LeaseUntil
	}
	ctx = tenancy.Bypass(ctx, tenancy.VoiceSlots)
	return c.VoiceSlot.Update().Where(voiceslot.VoiceID(v.ID)).
		SetState(voiceslot.StateReleasing).SetReleaseAt(at).Exec(ctx)
}
