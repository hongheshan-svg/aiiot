package voiceclone

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voice"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// Request is a recording a user wants a voice of. It has been checked with
// Check.
type Request struct {
	Name, Language string
	WAV            []byte
	// Key identifies the request among those of the user; a repetition within
	// a day returns the voice of the first. Empty: none.
	Key string
	// Limit is how many voices the account may have in training or ready.
	Limit int
	// Audit, if set, runs in the transaction that makes the voice.
	Audit func(ctx context.Context, voiceID uuid.UUID) error
}

// Create takes a recording: it is stored, a speaker slot is claimed, and the
// voice is returned in training. ctx is bound to the tenant.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, r Request) (*ent.Voice, error) {
	tenant, ok := tenancy.Tenant(ctx)
	if !ok {
		return nil, errors.New("voiceclone: the context is not bound to a tenant")
	}
	// Voices whose set-up is gone do not count.
	if err := s.orphans(ctx, voice.OwnerUserID(userID)); err != nil {
		return nil, err
	}
	all, err := s.vendors(ctx)
	if err != nil {
		return nil, err
	}
	chosen, err := choose(all, r.Language)
	if err != nil {
		return nil, err
	}

	id := store.NewID()
	key := fmt.Sprintf("voice-recordings/%s/%s.wav", tenant, id)
	// The reservation removes the recording after Retention at the latest,
	// whatever happens to this node or to the voice.
	if err := s.trash.Reserve(ctx, key, s.now().Add(s.o.Retention)); err != nil {
		return nil, err
	}
	var out *ent.Voice
	var replayed bool
	defer func() {
		if out == nil || replayed {
			s.trash.Empty(ctx, key)
		}
	}()
	if _, err := s.trash.Blob.Put(ctx, key, bytes.NewReader(r.WAV), int64(len(r.WAV)),
		blob.PutOptions{ContentType: "audio/wav"}); err != nil {
		return nil, fmt.Errorf("voiceclone: store the recording: %w", err)
	}

	var made *ent.Voice
	err = s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		// The write makes the requests of one user take turns, so that they
		// cannot pass the limit together.
		if err := iam.LockUser(ctx, c, userID); err != nil {
			return err
		}
		if r.Key != "" {
			v, err := c.Voice.Query().Where(voice.OwnerUserID(userID), voice.RequestKey(r.Key),
				voice.CreatedAtGT(s.now().Add(-24*time.Hour))).First(ctx)
			if err == nil {
				made, replayed = v, true
				return nil
			}
			if !ent.IsNotFound(err) {
				return err
			}
		}
		n, err := c.Voice.Query().Where(voice.OwnerUserID(userID), voice.KindEQ(voice.KindCloned),
			voice.StatusIn(voice.StatusTraining, voice.StatusReady)).Count(ctx)
		if err != nil {
			return err
		}
		if n >= r.Limit {
			return ErrLimit
		}
		speaker, err := s.claim(ctx, c, chosen, id)
		if err != nil {
			return err
		}
		now := s.now()
		made, err = c.Voice.Create().SetID(id).SetProvider(chosen.row.Provider).SetProviderVoiceID(speaker).
			SetCredentialID(chosen.row.ID).SetName(r.Name).SetLanguage(r.Language).SetKind(voice.KindCloned).
			SetOwnerUserID(userID).SetStatus(voice.StatusTraining).SetConsentedAt(now).SetRecordingKey(key).
			SetRequestKey(r.Key).Save(ctx)
		if err != nil {
			return err
		}
		if r.Audit != nil {
			return r.Audit(ctx, id)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("voiceclone: create: %w", err)
	}
	out = made
	return out, nil
}
