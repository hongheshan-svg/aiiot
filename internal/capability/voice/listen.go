package voice

import (
	"cmp"
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/audio/opus"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/vad"
	"github.com/hongheshan-svg/aiiot/internal/core"
)

const (
	// realVoice is how much voice makes an utterance; less is a click.
	realVoice = 200 * time.Millisecond
	// maxConceal is how many lost frames are filled in. A longer gap is a pause.
	maxConceal = 5
	// maxTail bounds the audio kept while the text of an utterance is awaited.
	maxTail = 5 * time.Second
	// The voice is compared from earlyVoice of speech, and again with all of it
	// as soon as a pause of comparePause begins: what follows is most likely
	// the end, and whether an adult said all of the utterance is then known
	// without anybody waiting.
	comparePause = 100 * time.Millisecond
	// greetPause: a voice this recent may be about to say more.
	greetPause = 300 * time.Millisecond
	earlyVoice = time.Second
)

// pcmQueue passes audio from the loop to the recogniser. Its length is bounded
// by the length of an utterance.
type pcmQueue struct {
	mu       sync.Mutex
	pcm      []int16
	limit    int
	finished bool
	wake     chan struct{}
}

func (q *pcmQueue) push(pcm []int16) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.finished {
		return
	}
	q.pcm = append(q.pcm, pcm...)
	if extra := len(q.pcm) - q.limit; extra > 0 {
		q.pcm = q.pcm[extra:] // the recogniser hangs; the start is lost anyway
	}
	signal(q.wake)
}

func (q *pcmQueue) finish() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.finished = true
	signal(q.wake)
}

// next waits for audio. last means that nothing follows.
func (q *pcmQueue) next(ctx context.Context) (pcm []int16, last bool, err error) {
	for {
		q.mu.Lock()
		pcm, q.pcm = q.pcm, nil
		last = q.finished
		q.mu.Unlock()
		if len(pcm) > 0 || last {
			return pcm, last, ctx.Err()
		}
		select {
		case <-q.wake:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
	}
}

// utterance is one attempt to hear something. The loop owns it; only the
// recognise method and what it starts run elsewhere.
type utterance struct {
	c      *conversation
	mode   core.ListenMode
	ctx    context.Context
	cancel context.CancelFunc
	queue  pcmQueue

	voice     *vad.Detector
	started   time.Time
	speech    time.Time // when voice was first heard
	voiceEnd  time.Time // when voice was last heard
	lastFrame time.Time
	audio     []int16 // everything, if speakers are recognised

	text      string // recognised so far
	textAt    time.Time
	partialAt time.Time // the first text
	err       error     // the recogniser failed; only the voice is tracked

	tries int // answers started ahead of the end

	ended    time.Time // zero while listening
	tail     []int16   // audio that came after the end
	who      *identification
	compares int // how often who was looked for
}

func (c *conversation) newUtterance() *utterance {
	u := &utterance{
		c: c, mode: c.mode, voice: vad.New(asr.SampleRate), started: time.Now(),
		queue: pcmQueue{limit: int(c.cfg.MaxUtterance/time.Second+1) * asr.SampleRate, wake: make(chan struct{}, 1)},
	}
	u.lastFrame = u.started
	u.ctx, u.cancel = context.WithCancel(c.ctx)
	c.run(u.recognise)
	return u
}

// recognise runs the vendor's session and reports to the loop.
func (u *utterance) recognise() {
	defer u.cancel()
	c := u.c
	fail := func(vendor string, err error) {
		if u.ctx.Err() == nil || errors.Is(err, errSlow) {
			c.metrics.failure("asr", vendor, err)
			c.log.Warn("speech recognition failed", "provider", vendor, "error", err)
			c.post(func() { c.onRecognitionFailed(u, err) })
		}
	}
	p, err := c.loader.get(u.ctx)
	if err != nil {
		fail("", err)
		return
	}
	if p.ASR.Err != nil {
		fail(p.ASR.Name, p.ASR.Err)
		return
	}
	ctx, cancel := context.WithCancelCause(u.ctx)
	defer cancel(nil)
	opts := asr.Options{Language: p.Language, UserID: c.s.Device().DeviceID.String()}
	var s asr.Session
	for range 2 { // no audio is lost: it waits in the queue
		late := time.AfterFunc(c.cfg.ReplyTimeout, func() { cancel(errSlow) })
		s, err = p.ASR.Provider.Open(ctx, opts)
		late.Stop()
		if err == nil || !provider.Retryable(err) || ctx.Err() != nil {
			break
		}
	}
	if err != nil {
		if errors.Is(context.Cause(ctx), errSlow) {
			err = errSlow
		}
		fail(p.ASR.Name, err)
		return
	}

	var reader sync.WaitGroup
	reader.Go(func() {
		defer cancel(nil) // stops the writer
		for {
			ev, err := s.Recv()
			if errors.Is(err, io.EOF) {
				return
			}
			if err != nil {
				fail(p.ASR.Name, err)
				return
			}
			c.post(func() { c.onRecognised(u, ev) })
		}
	})
	for {
		pcm, last, err := u.queue.next(ctx)
		if err != nil {
			break
		}
		if len(pcm) > 0 && s.Write(pcm) != nil {
			break // Recv reports the reason
		}
		if last {
			_ = s.Finish()
			break
		}
	}
	reader.Wait()
	_ = s.Close()
	c.recorder.use(p.Zone, Usage{RecognizedSeconds: s.Usage().Audio.Seconds(), Platform: p.ASR.Platform})
}

// hear takes the next audio.
func (u *utterance) hear(pcm []int16, now time.Time) {
	u.lastFrame = now
	if !u.ended.IsZero() {
		u.tail = append(u.tail, pcm...)
		if extra := len(u.tail) - int(maxTail.Seconds())*asr.SampleRate; extra > 0 {
			u.tail = u.tail[extra:]
		}
		return
	}
	if u.voice.Write(pcm) {
		if u.speech.IsZero() {
			u.speech = now
		}
		u.voiceEnd = now
	}
	if u.err == nil {
		u.queue.push(pcm)
	}
	if u.c.d.recognizesSpeakers() {
		u.audio = append(u.audio, pcm...)
		v := u.voice.Voiced()
		if u.who == nil && v >= earlyVoice ||
			u.who != nil && u.compares < maxOnTheWay && u.worthComparing() && u.voice.Silence() >= comparePause {
			u.compare()
		}
	}
}

// maxOnTheWay is how many comparisons an utterance gets before it has ended: it
// always gets one of its end.
const maxOnTheWay = 3

// speaker returns the search for who spoke, starting it unless the one there
// is has heard all of the utterance. final: the utterance has ended.
func (u *utterance) speaker(final bool) *identification {
	if u.who == nil || (final || u.compares < maxOnTheWay) && u.worthComparing() {
		u.compare()
	}
	return u.who
}

func (u *utterance) compare() {
	u.compares++
	u.who = u.c.identify(u)
}

// worthComparing reports whether so much was said since the last comparison
// that another one is due: more than hardly anything, or enough to compare at
// all for the first time.
func (u *utterance) worthComparing() bool {
	v, enough := u.voice.Voiced(), cmp.Or(u.c.d.SpeakerOptions.MinSpeech, time.Second)
	return v > u.who.speech+resendAfter || u.who.speech < enough && v >= enough
}

// heard reports whether somebody seems to have spoken.
func (u *utterance) heard() bool { return u.text != "" || u.voice.Voiced() >= realVoice }

// over decides without the vendor whether the utterance has ended, and if not,
// when to look again.
func (u *utterance) over(now time.Time) (reason string, next time.Time) {
	cfg := u.c.cfg
	next = u.started.Add(cfg.MaxUtterance)
	if !now.Before(next) {
		return "max_length", next
	}
	if u.mode == core.ListenManual || !u.heard() {
		return "", next
	}
	// A vendor that has sent text for this utterance or an earlier one finds
	// its end better, and gets more time for it.
	limit := cfg.EndSilence
	if u.err == nil && (u.text != "" || u.c.vendorLive) {
		limit = cfg.FallbackSilence
	}
	if u.voice.Silence() >= limit {
		return "silence", next
	}
	earliest := func(t time.Time) bool {
		if t.Before(next) {
			next = t
		}
		return !now.Before(t)
	}
	if need := u.ahead(); need > 0 && u.voice.Silence() >= need && earliest(u.textAt.Add(textStable)) {
		return "silence", next
	}
	if earliest(u.lastFrame.Add(cfg.FallbackSilence)) {
		return "no_audio", next // the device stopped sending without a word
	}
	if u.text != "" && earliest(u.textAt.Add(2*cfg.FallbackSilence)) {
		return "no_progress", next // noise hides the silence
	}
	return "", next
}

// speechEnd is the moment from which the child waits.
func (u *utterance) speechEnd() time.Time {
	if u.voiceEnd.IsZero() || u.voiceEnd.After(u.ended) {
		return u.ended
	}
	return u.voiceEnd
}

// decode turns a frame into PCM at the rate of the recogniser, filling in lost
// frames.
func (c *conversation) decode(f core.MediaFrame) []int16 {
	if c.decoder == nil {
		d, err := opus.NewDecoder(asr.SampleRate, 1)
		if err != nil {
			c.log.Error("no decoder", "error", err)
			return nil
		}
		c.decoder = d
	}
	buf := make([]int16, asr.SampleRate*3/25) // 120 ms, the longest packet
	var out []int16
	lost := int(c.media.Up.FrameDuration * asr.SampleRate / time.Second)
	if lost > 0 && lost <= len(buf) {
		for range min(f.Lost, maxConceal) {
			if n, err := c.decoder.Decode(nil, buf[:lost]); err == nil {
				out = append(out, buf[:n]...)
			}
		}
	}
	if len(f.Payload) == 0 {
		return out
	}
	n, err := c.decoder.Decode(f.Payload, buf)
	if err != nil {
		c.log.Debug("bad audio frame", "error", err)
		return out
	}
	return append(out, buf[:n]...)
}
