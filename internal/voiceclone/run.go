package voiceclone

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voice"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voiceslot"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

const (
	batch = 50
	// atOnce is how many vendor calls of one node run at the same time, so that
	// a slow vendor does not hold up the others.
	atOnce = 4
	// maxBackoff is the longest wait between two attempts to delete a voice.
	maxBackoff = time.Hour
)

// samples are what a new voice says to be listened to: neutral sentences, by
// language. Other languages get the English one.
var samples = map[string]string{
	"zh": "你好，这是一个合成的声音。今天天气不错，我们一起听个故事吧。",
	"en": "Hello, this is a synthetic voice. It is a nice day, so let us listen to a story together.",
	"ja": "こんにちは、これは合成された声です。今日はいい天気ですね。いっしょにお話を聞きましょう。",
	"es": "Hola, esta es una voz sintética. Hace un buen día, así que escuchemos juntos un cuento.",
	"fr": "Bonjour, ceci est une voix de synthèse. Il fait beau, écoutons une histoire ensemble.",
	"de": "Hallo, das ist eine künstliche Stimme. Es ist ein schöner Tag, hören wir zusammen eine Geschichte.",
	"ko": "안녕하세요, 이것은 합성한 목소리예요. 날씨가 좋으니 함께 이야기를 들어요.",
}

// SampleText is the sentence of the sample of a voice in a language.
func SampleText(tag string) string {
	if s, ok := samples[base(tag)]; ok {
		return s
	}
	return samples["en"]
}

// Run does what is due: it goes on with the voices in training and releases
// the slots whose voices are gone. Every worker node calls it in a loop.
func (s *Service) Run(ctx context.Context) error {
	return errors.Join(s.train(ctx), s.release(ctx))
}

func (s *Service) due(now time.Time) predicate.Voice {
	return voice.And(voice.KindEQ(voice.KindCloned), voice.StatusEQ(voice.StatusTraining),
		voice.Or(voice.LeaseUntilIsNil(), voice.LeaseUntilLTE(now)))
}

func (s *Service) train(ctx context.Context) error {
	all := tenancy.Bypass(ctx, tenancy.Background)
	rows, err := s.store.Client(all).Voice.Query().Where(s.due(s.now())).
		Order(voice.ByLeaseUntil(), voice.ByID()).Limit(batch).All(all)
	if err != nil {
		return fmt.Errorf("voiceclone: voices in training: %w", err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failed []error
	turn := make(chan struct{}, atOnce)
	for _, row := range rows {
		turn <- struct{}{}
		wg.Go(func() {
			defer func() { <-turn }()
			ctx := tenancy.WithTenant(ctx, row.TenantID)
			// The lease: whoever moves it has the voice.
			now := s.now()
			until := now.Add(s.o.Lease)
			n, err := s.store.Client(ctx).Voice.Update().Where(voice.ID(row.ID), s.due(now)).SetLeaseUntil(until).Save(ctx)
			if err == nil && n == 1 {
				call, cancel := context.WithTimeout(ctx, s.o.Lease*3/4)
				defer cancel()
				err = s.step(ctx, call, row.ID)
			}
			if err != nil {
				mu.Lock()
				failed = append(failed, fmt.Errorf("voiceclone: voice %s: %w", row.ID, err))
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return errors.Join(failed...)
}

// later ends the lease of a voice after d.
func (s *Service) later(ctx context.Context, id uuid.UUID, d time.Duration) error {
	err := s.store.Client(ctx).Voice.UpdateOneID(id).Where(voice.StatusEQ(voice.StatusTraining)).
		SetLeaseUntil(s.now().Add(d)).Exec(ctx)
	if ent.IsNotFound(err) {
		return nil
	}
	return err
}

// step takes one voice one step on. call bounds what goes to the vendor.
func (s *Service) step(ctx, call context.Context, id uuid.UUID) error {
	v, err := s.store.Client(ctx).Voice.Query().Where(voice.ID(id), voice.StatusEQ(voice.StatusTraining)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if s.now().Sub(v.CreatedAt) >= s.o.GiveUp {
		return s.fail(ctx, v, "timeout")
	}
	var row *ent.ProviderCredential
	if v.CredentialID != nil {
		if row, err = s.credentialFor(ctx, *v.CredentialID, v.TenantID); err != nil {
			return err
		}
	}
	if row == nil {
		return s.fail(ctx, v, core.CloneProviderError)
	}
	if !row.Enabled {
		return s.later(ctx, id, s.o.Retry)
	}
	p, err := s.open(ctx, row)
	if err != nil {
		return errors.Join(err, s.later(ctx, id, s.o.Retry))
	}
	if p == nil {
		return s.fail(ctx, v, core.CloneProviderError)
	}

	var status core.CloneStatus
	if v.SubmittedAt == nil {
		status, err = s.submit(ctx, call, vendor{row, p}, v)
	} else {
		status, err = p.CloneStatus(call, v.ProviderVoiceID)
	}
	switch {
	case errors.Is(err, errSettled):
		return nil
	case err != nil:
		s.o.Log.Warn("the vendor did not answer about a voice, it will be asked again",
			"voice_id", id, "provider", v.Provider, "error", err)
		return s.later(ctx, id, s.o.Retry)
	case status.State == core.CloneFailed:
		return s.fail(ctx, v, status.Failure)
	case status.State != core.CloneReady || v.SubmittedAt == nil:
		return s.later(ctx, id, s.o.Poll)
	}
	pcm, err := p.Sample(call, v.ProviderVoiceID, v.Language, SampleText(v.Language))
	if err != nil {
		s.o.Log.Warn("cannot make the sample of a voice, it will be tried again",
			"voice_id", id, "provider", v.Provider, "error", err)
		return s.later(ctx, id, s.o.Retry)
	}
	return s.ready(ctx, v, pcm)
}

// errSettled: the voice needs nothing more now.
var errSettled = errors.New("voiceclone: settled")

// submit hands the recording to the vendor, moving to another slot if this one
// takes no voice. It records that the vendor has it.
func (s *Service) submit(ctx, call context.Context, on vendor, v *ent.Voice) (core.CloneStatus, error) {
	var none core.CloneStatus
	wav, err := s.recording(call, v)
	if errors.Is(err, blob.ErrNotFound) {
		// Past its retention.
		return none, errors.Join(s.fail(ctx, v, "timeout"), errSettled)
	}
	if err != nil {
		return none, err
	}
	for {
		status, err := on.cloner.CreateClone(call, core.CloneRequest{Speaker: v.ProviderVoiceID, WAV: wav, Language: v.Language})
		if errors.Is(err, core.ErrSlotUnusable) {
			s.o.Log.Warn("a speaker slot takes no voice", "credential_id", on.row.ID, "speaker_id", v.ProviderVoiceID)
			speaker, err := s.move(ctx, on, v)
			if errors.Is(err, ErrUnavailable) {
				return none, errors.Join(s.fail(ctx, v, core.CloneProviderError), errSettled)
			}
			if err != nil {
				return none, err
			}
			v.ProviderVoiceID = speaker
			continue
		}
		if err != nil || status.State == core.CloneFailed {
			return status, err
		}
		err = s.store.Client(ctx).Voice.UpdateOneID(v.ID).Where(voice.StatusEQ(voice.StatusTraining)).
			SetSubmittedAt(s.now()).Exec(ctx)
		if ent.IsNotFound(err) {
			return none, errSettled // deleted meanwhile; its slot is being released
		}
		if err != nil {
			return none, err
		}
		if status.TrainingsLeft >= 0 {
			all := slotsCtx(ctx)
			if err := s.store.Client(all).VoiceSlot.Update().Where(voiceslot.VoiceID(v.ID)).
				SetTrainingsLeft(status.TrainingsLeft).Exec(all); err != nil {
				return none, err
			}
		}
		return status, nil
	}
}

// move gives up the slot of a voice, which takes none, for another one.
func (s *Service) move(ctx context.Context, on vendor, v *ent.Voice) (speaker string, err error) {
	err = s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		n, err := c.Voice.Update().Where(voice.ID(v.ID), voice.StatusEQ(voice.StatusTraining)).
			SetUpdatedAt(s.now()).Save(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return errSettled
		}
		all := slotsCtx(ctx)
		if err := c.VoiceSlot.Update().Where(voiceslot.VoiceID(v.ID)).SetTrainingsLeft(0).
			SetState(voiceslot.StateFree).ClearVoiceID().Exec(all); err != nil {
			return err
		}
		if speaker, err = s.claim(ctx, c, on, v.ID); err != nil {
			return err
		}
		return c.Voice.UpdateOneID(v.ID).SetProviderVoiceID(speaker).Exec(ctx)
	})
	return speaker, err
}

func (s *Service) recording(ctx context.Context, v *ent.Voice) ([]byte, error) {
	r, _, err := s.trash.Blob.Get(ctx, v.RecordingKey)
	if errors.Is(err, blob.ErrInvalidKey) {
		return nil, blob.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, MaxRecording+1))
}

// ready stores the sample, makes the voice usable and discards the recording.
func (s *Service) ready(ctx context.Context, v *ent.Voice, sample []byte) error {
	key := fmt.Sprintf("voice-samples/%s/%s-%s.wav", v.TenantID, v.ID, compact(uuid.NewString()))
	if err := s.trash.Reserve(ctx, key, s.now().Add(time.Hour)); err != nil {
		return err
	}
	if _, err := s.trash.Blob.Put(ctx, key, bytes.NewReader(sample), int64(len(sample)),
		blob.PutOptions{ContentType: "audio/wav"}); err != nil {
		s.trash.Empty(ctx, key)
		return errors.Join(err, s.later(ctx, v.ID, s.o.Retry))
	}
	err := s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		if err := c.Voice.UpdateOneID(v.ID).Where(voice.StatusEQ(voice.StatusTraining)).
			SetStatus(voice.StatusReady).SetSampleKey(key).SetRecordingKey("").ClearLeaseUntil().Exec(ctx); err != nil {
			return err
		}
		if err := s.trash.Keep(ctx, key); err != nil {
			return err
		}
		return s.trash.Discard(ctx, v.RecordingKey)
	})
	if err != nil {
		s.trash.Empty(ctx, key)
		if ent.IsNotFound(err) {
			return nil // deleted meanwhile
		}
		return err
	}
	s.trash.Empty(ctx, v.RecordingKey)
	s.made.WithLabelValues(v.Provider, "ready").Inc()
	return nil
}

// fail ends a voice that cannot be made: the recording goes, and the slot is
// released.
func (s *Service) fail(ctx context.Context, v *ent.Voice, code string) error {
	if code == "" {
		code = core.CloneProviderError
	}
	err := s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		if err := c.Voice.UpdateOneID(v.ID).Where(voice.StatusEQ(voice.StatusTraining)).
			SetStatus(voice.StatusFailed).SetFailureCode(code).SetProviderVoiceID(v.ID.String()).
			SetRecordingKey("").ClearLeaseUntil().Exec(ctx); err != nil {
			return err
		}
		if err := s.trash.Discard(ctx, v.RecordingKey); err != nil {
			return err
		}
		all := slotsCtx(ctx)
		return c.VoiceSlot.Update().Where(voiceslot.VoiceID(v.ID)).
			SetState(voiceslot.StateReleasing).SetReleaseAt(s.now()).Exec(all)
	})
	if ent.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	s.trash.Empty(ctx, v.RecordingKey)
	s.made.WithLabelValues(v.Provider, code).Inc()
	return nil
}
