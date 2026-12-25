// Package voicelib is what app users see of the voices: the preset voices of the
// tenant and their own cloned ones. Cloning itself is not built yet.
//
// Every method needs a context bound to the tenant.
package voicelib

import (
	"context"
	"errors"
	"fmt"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/agent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voice"
)

// ErrPreset: preset voices cannot be deleted.
var ErrPreset = errors.New("voicelib: a preset voice cannot be deleted")

// Library is safe for concurrent use.
type Library struct {
	Store *store.Store
	Trash blobtrash.Bin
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

// Delete removes a cloned voice of the user. Characters that used it get the
// default voice. There is no vendor backend yet; once there is, the voice held
// by the provider has to be removed here too.
func (l Library) Delete(ctx context.Context, userID, id uuid.UUID) error {
	v, err := l.Get(ctx, userID, id)
	if err != nil {
		return err
	}
	if v.Kind == voice.KindPreset {
		return ErrPreset
	}
	keys, err := l.remove(ctx, []*ent.Voice{v})
	if err != nil {
		return err
	}
	l.Trash.Empty(ctx, keys...)
	return nil
}

// Forget deletes every cloned voice of a user, inside the caller's
// transaction, and returns the object keys of their recordings, which it has
// discarded: empty the trash of them once the transaction has been committed.
func (l Library) Forget(ctx context.Context, userID uuid.UUID) ([]string, error) {
	list, err := l.Store.Client(ctx).Voice.Query().
		Where(voice.KindEQ(voice.KindCloned), voice.OwnerUserID(userID)).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("voicelib: list: %w", err)
	}
	return l.remove(ctx, list)
}

func (l Library) remove(ctx context.Context, list []*ent.Voice) (keys []string, err error) {
	if len(list) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, len(list))
	for i, v := range list {
		ids[i] = v.ID
		if v.SampleKey != "" {
			keys = append(keys, v.SampleKey)
		}
	}
	err = l.Store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		if err := l.Trash.Discard(ctx, keys...); err != nil {
			return err
		}
		if err := c.Agent.Update().Where(agent.VoiceIDIn(ids...)).ClearVoiceID().Exec(ctx); err != nil {
			return err
		}
		_, err := c.Voice.Delete().Where(voice.IDIn(ids...)).Exec(ctx)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("voicelib: delete: %w", err)
	}
	return keys, nil
}
