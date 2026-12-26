package voiceclone

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/catalog"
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
	return errors.Join(s.orphans(tenancy.Bypass(ctx, tenancy.Background)), s.train(ctx), s.fill(ctx), s.release(ctx))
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
	said, err := fillers(call, p, v, nil)
	if err != nil {
		s.o.Log.Warn("cannot make the fillers of a voice, they will be tried again",
			"voice_id", id, "provider", v.Provider, "error", err)
	}
	return s.ready(ctx, v, pcm, said, err != nil)
}

// errSettled: the voice needs nothing more now.
var errSettled = errors.New("voiceclone: settled")

// submit hands the recording to the vendor, moving to another slot if this one
// takes no voice, and records that the vendor has it. What is about to be done
// is noted before, so that a node that dies in between does not train the slot
// twice: the next one asks the vendor first.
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
		status, err := on.cloner.CloneStatus(call, v.ProviderVoiceID)
		unknown := errors.Is(err, core.ErrSlotUnusable)
		if err != nil && !unknown {
			return none, err
		}
		if !unknown && v.TrainingsBefore != nil && taken(on.cloner, *v.TrainingsBefore, status) {
			return status, s.submitted(ctx, v, status.TrainingsLeft)
		}
		before := status.TrainingsLeft
		if !unknown {
			if err := s.note(ctx, v, before); err != nil {
				return none, err
			}
		}
		if unknown || before == 0 && on.cloner.NeedsSlots() {
			err = core.ErrSlotUnusable
		} else {
			status, err = on.cloner.CreateClone(call, core.CloneRequest{Speaker: v.ProviderVoiceID, WAV: wav, Language: v.Language})
		}
		if errors.Is(err, core.ErrSlotUnusable) {
			s.o.Log.Warn("a speaker slot takes no voice", "credential_id", on.row.ID, "speaker_id", v.ProviderVoiceID)
			speaker, err := s.move(ctx, on, v)
			if errors.Is(err, ErrUnavailable) {
				return none, errors.Join(s.fail(ctx, v, core.CloneProviderError), errSettled)
			}
			if err != nil {
				return none, err
			}
			v.ProviderVoiceID, v.TrainingsBefore = speaker, nil
			continue
		}
		if err != nil || status.State == core.CloneFailed {
			return status, err
		}
		return status, s.submitted(ctx, v, status.TrainingsLeft)
	}
}

// taken reports whether the vendor got what an earlier attempt handed over,
// when the slot could be trained before times.
func taken(c core.CloneVendor, before int, now core.CloneStatus) bool {
	switch {
	case now.Absent:
		return false
	case !c.NeedsSlots(): // the id was made up for this voice
		return true
	case before >= 0 && now.TrainingsLeft >= 0:
		return now.TrainingsLeft < before
	}
	// A slot that had a voice before shows that one as ready: only a training
	// under way is certainly ours.
	return now.State == core.CloneTraining
}

// note records that the recording is about to be handed over, and counts the
// training.
func (s *Service) note(ctx context.Context, v *ent.Voice, before int) error {
	return s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		err := c.Voice.UpdateOneID(v.ID).Where(voice.StatusEQ(voice.StatusTraining)).SetTrainingsBefore(before).Exec(ctx)
		if ent.IsNotFound(err) {
			return errSettled // deleted meanwhile; its slot is being released
		}
		if err != nil {
			return err
		}
		all := slotsCtx(ctx)
		up := c.VoiceSlot.Update().Where(voiceslot.VoiceID(v.ID)).SetTrained(true)
		if before >= 0 {
			up.SetTrainingsLeft(max(before-1, 0))
		}
		return up.Exec(all)
	})
}

// submitted records that the vendor has the recording.
func (s *Service) submitted(ctx context.Context, v *ent.Voice, trainingsLeft int) error {
	err := s.store.Client(ctx).Voice.UpdateOneID(v.ID).Where(voice.StatusEQ(voice.StatusTraining)).
		SetSubmittedAt(s.now()).Exec(ctx)
	if ent.IsNotFound(err) {
		return errSettled
	}
	if err != nil || trainingsLeft < 0 {
		return err
	}
	all := slotsCtx(ctx)
	return s.store.Client(all).VoiceSlot.Update().Where(voiceslot.VoiceID(v.ID)).
		SetTrainingsLeft(trainingsLeft).Exec(all)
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
		if err := c.VoiceSlot.Update().Where(voiceslot.VoiceID(v.ID)).SetTrainingsLeft(0).SetTrained(false).
			SetState(voiceslot.StateFree).ClearVoiceID().Exec(all); err != nil {
			return err
		}
		if speaker, err = s.claim(ctx, c, on, v.ID); err != nil {
			return err
		}
		return c.Voice.UpdateOneID(v.ID).SetProviderVoiceID(speaker).ClearTrainingsBefore().Exec(ctx)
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

// ready stores the sample and the fillers that could be said, makes the voice
// usable and discards the recording. Missing fillers are tried again later.
func (s *Service) ready(ctx context.Context, v *ent.Voice, sample []byte, fillers map[string][][]byte, missing bool) error {
	key := objectKey("samples", v)
	files := map[string][]byte{key: sample}
	fillerKeys := fillerFiles(v, fillers, files)
	err := s.keep(ctx, files, func(ctx context.Context, c *ent.Client) error {
		up := c.Voice.UpdateOneID(v.ID).Where(voice.StatusEQ(voice.StatusTraining)).
			SetStatus(voice.StatusReady).SetSampleKey(key).SetFillerKeys(fillerKeys).
			SetRecordingKey("").ClearLeaseUntil()
		if missing {
			up.SetFillerDue(s.now().Add(s.o.Retry))
		}
		if err := up.Exec(ctx); err != nil {
			return err
		}
		return s.trash.Discard(ctx, v.RecordingKey)
	})
	switch {
	case errors.Is(err, errNotStored):
		return errors.Join(err, s.later(ctx, v.ID, s.o.Retry))
	case ent.IsNotFound(err):
		return nil // deleted meanwhile
	case err != nil:
		return err
	}
	s.trash.Empty(ctx, v.RecordingKey)
	s.made.WithLabelValues(v.Provider, "ready").Inc()
	return nil
}

var errNotStored = errors.New("voiceclone: cannot store the audio of a voice")

func objectKey(kind string, v *ent.Voice) string {
	return fmt.Sprintf("voice-%s/%s/%s-%s.wav", kind, v.TenantID, v.ID, compact(uuid.NewString()))
}

// fillerFiles names the objects of fillers, adds them to files and returns
// their keys by language.
func fillerFiles(v *ent.Voice, fillers map[string][][]byte, files map[string][]byte) map[string][]string {
	keys := map[string][]string{}
	for lang, clips := range fillers {
		for _, clip := range clips {
			k := objectKey("fillers", v)
			files[k], keys[lang] = clip, append(keys[lang], k)
		}
	}
	return keys
}

// keep stores objects and has them stay if record, which names them in the
// database, succeeds.
func (s *Service) keep(ctx context.Context, files map[string][]byte, record func(context.Context, *ent.Client) error) error {
	keys := slices.Collect(maps.Keys(files))
	for k, data := range files {
		if err := s.trash.Reserve(ctx, k, s.now().Add(time.Hour)); err != nil {
			return err
		}
		if _, err := s.trash.Blob.Put(ctx, k, bytes.NewReader(data), int64(len(data)),
			blob.PutOptions{ContentType: "audio/wav"}); err != nil {
			s.trash.Empty(ctx, keys...)
			return errors.Join(errNotStored, err)
		}
	}
	err := s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		if err := record(ctx, c); err != nil {
			return err
		}
		for _, k := range keys {
			if err := s.trash.Keep(ctx, k); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		s.trash.Empty(ctx, keys...)
	}
	return err
}

// fillers says the short fillers, of the languages of the catalogue that are
// not in have, in a voice. It returns those it could say, and the first
// failure.
func fillers(ctx context.Context, p core.CloneVendor, v *ent.Voice, have map[string][]string) (map[string][][]byte, error) {
	out := map[string][][]byte{}
	for _, lang := range catalog.Languages() {
		if !p.CloneLanguage(lang) || len(have[lang]) > 0 {
			continue
		}
		for _, key := range catalog.Fillers {
			wav, err := p.Sample(ctx, v.ProviderVoiceID, lang, catalog.Text(lang, key))
			if err != nil {
				return out, err
			}
			out[lang] = append(out[lang], wav)
		}
	}
	return out, nil
}

// fillerRetries is how often missing fillers are tried again, each time twice
// as long after the last.
const fillerRetries = 3

// fill says the fillers that the making of a voice did not get.
func (s *Service) fill(ctx context.Context) error {
	all := tenancy.Bypass(ctx, tenancy.Background)
	rows, err := s.store.Client(all).Voice.Query().
		Where(voice.StatusEQ(voice.StatusReady), voice.FillerDueLTE(s.now())).Limit(batch).All(all)
	if err != nil {
		return fmt.Errorf("voiceclone: voices without fillers: %w", err)
	}
	var failed []error
	for _, v := range rows {
		ctx := tenancy.WithTenant(ctx, v.TenantID)
		now := s.now()
		n, err := s.store.Client(ctx).Voice.Update().Where(voice.ID(v.ID), voice.FillerDueLTE(now)).
			SetFillerDue(now.Add(s.o.Lease)).Save(ctx)
		if err == nil && n == 1 {
			err = s.fillOne(ctx, v)
		}
		if err != nil {
			failed = append(failed, fmt.Errorf("voiceclone: fillers of voice %s: %w", v.ID, err))
		}
	}
	return errors.Join(failed...)
}

func (s *Service) fillOne(ctx context.Context, v *ent.Voice) error {
	var said map[string][][]byte
	row, p, err := s.vendorOf(ctx, v)
	if err == nil && row != nil && p != nil {
		call, cancel := context.WithTimeout(ctx, s.o.Lease*3/4)
		defer cancel()
		said, err = fillers(call, p, v, v.FillerKeys)
	}
	if err != nil {
		s.o.Log.Warn("cannot make the fillers of a voice", "voice_id", v.ID, "provider", v.Provider, "error", err)
	}
	files := map[string][]byte{}
	keys := fillerFiles(v, said, files)
	for lang, k := range v.FillerKeys {
		keys[lang] = k
	}
	failed := err != nil
	err = s.keep(ctx, files, func(ctx context.Context, c *ent.Client) error {
		up := c.Voice.UpdateOneID(v.ID).Where(voice.StatusEQ(voice.StatusReady)).SetFillerKeys(keys)
		if tries := v.FillerTries + 1; failed && tries < fillerRetries {
			up.SetFillerTries(tries).SetFillerDue(s.now().Add(s.o.Retry << tries))
		} else {
			up.ClearFillerDue()
		}
		return up.Exec(ctx)
	})
	if ent.IsNotFound(err) {
		return nil // deleted meanwhile
	}
	return err
}

// vendorOf opens the set-up that made a voice; nil if it is gone or disabled.
func (s *Service) vendorOf(ctx context.Context, v *ent.Voice) (*ent.ProviderCredential, core.CloneVendor, error) {
	if v.CredentialID == nil {
		return nil, nil, nil
	}
	row, err := s.credentialFor(ctx, *v.CredentialID, v.TenantID)
	if err != nil || row == nil || !row.Enabled {
		return nil, nil, err
	}
	p, err := s.open(ctx, row)
	return row, p, err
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
		up := c.VoiceSlot.Update().Where(voiceslot.VoiceID(v.ID)).
			SetState(voiceslot.StateReleasing).SetReleaseAt(s.now())
		if code == core.CloneAudioUnusable || code == core.CloneRejected {
			up.SetTrained(false) // the vendor made no voice of it
		}
		return up.Exec(all)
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
