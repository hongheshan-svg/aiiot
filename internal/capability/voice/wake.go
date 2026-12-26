package voice

// What happens beside a conversation when the wake word was heard: counting,
// the second check and, with consent, recording. None of it is waited for, and
// nothing that goes wrong here is noticed by whoever talks to the toy.

import (
	"bytes"
	"context"
	"runtime/debug"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/audio/opus"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/wakecheck"
	"github.com/hongheshan-svg/aiiot/internal/wakeword"
)

const (
	// The firmware keeps the last 2 seconds before the wake word; a little more
	// is held, and bounded in frames and bytes against a device that sends on.
	wakeAudioKept    = 2500 * time.Millisecond
	maxWakeFrames    = 128
	maxWakeBytes     = 64 << 10
	wakeJobTimeout   = 5 * time.Second
	wakeCheckTimeout = 8 * time.Second
	// wakeWorkTimeout bounds reading, recording and checking one wake word, and
	// wakeCloseWait what a closing session waits for it.
	wakeWorkTimeout = 20 * time.Second
	wakeCloseWait   = 2 * time.Second
	// wakeAudioFresh is how long before its detect the audio of a wake word may
	// have arrived: the firmware sends the two in one go.
	wakeAudioFresh = 3 * time.Second
	// maxWakeChecks bounds the second checks of one node, which take places of the
	// recogniser's quota that conversations need too.
	maxWakeChecks = 4
)

// Wakes is where what is known about wake words is read and kept; see package
// wakeword.
type Wakes interface {
	Profile(ctx context.Context, deviceID uuid.UUID) (wakeword.Profile, error)
	Count(ctx context.Context, p wakeword.Profile, n wakeword.Counts) error
	Record(ctx context.Context, p wakeword.Profile, pcm []int16, rate int) (bool, error)
	// MayCheck reports whether the audio may be sent to a speech provider now;
	// every Checker is asked only if so.
	MayCheck(ctx context.Context, deviceID uuid.UUID, provider string) (bool, error)
}

// wakeWorker does the work of one session's wake words, one at a time.
type wakeWorker struct {
	jobs   chan func(context.Context) // capacity 1: the one that is next
	done   chan struct{}
	cancel context.CancelFunc
}

func (c *conversation) newWakeWorker() *wakeWorker {
	// The work outlives the session, briefly, so that a toy that hangs up is
	// counted too.
	ctx, cancel := context.WithCancel(context.WithoutCancel(c.ctx))
	w := &wakeWorker{jobs: make(chan func(context.Context), 1), done: make(chan struct{}), cancel: cancel}
	go func() {
		defer close(w.done)
		for job := range w.jobs {
			job(ctx)
		}
	}()
	return w
}

// stop waits a moment for what is left, then gives it up. Nothing may be added
// any more: the loop has closed jobs.
func (w *wakeWorker) stop() {
	select {
	case <-w.done:
	case <-time.After(wakeCloseWait):
	}
	w.cancel()
}

// wakeRing holds the latest audio that arrived while the session was idle,
// which is that of a wake word if one follows at once.
type wakeRing struct {
	frames [][]byte
	at     []time.Time
	bytes  int
}

func (r *wakeRing) add(payload []byte, now time.Time) {
	if len(payload) == 0 || len(payload) > maxWakeBytes {
		return
	}
	r.frames = append(r.frames, bytes.Clone(payload))
	r.at = append(r.at, now)
	r.bytes += len(payload)
	for len(r.frames) > maxWakeFrames || r.bytes > maxWakeBytes {
		r.bytes -= len(r.frames[0])
		r.frames, r.at = r.frames[1:], r.at[1:]
	}
}

// take empties the ring and returns what is recent enough.
func (r *wakeRing) take(now time.Time) [][]byte {
	i := 0
	for i < len(r.at) && now.Sub(r.at[i]) > wakeAudioFresh {
		i++
	}
	out := r.frames[i:]
	*r = wakeRing{}
	return out
}

// followed is what came after a wake word.
type followed int

const (
	followedUnknown followed = iota // nothing can be said, as when recognition failed
	followedSpeech
	followedSilence
)

// waking is a wake word whose outcome is still open.
type waking struct {
	outcome chan followed // capacity 1, sent once
	// deadline is when nothing has followed; limit is the latest it may move to.
	deadline, limit time.Time
}

// watchWake takes note of a wake word that was heard with the audio in frames,
// and starts to wait for what follows. A session that is still busy with others
// drops it.
func (c *conversation) watchWake(phrase string, frames [][]byte) {
	if c.wakes == nil {
		return
	}
	c.settleWake(followedSilence) // of the one before, which got nothing
	now := time.Now()
	w := &waking{outcome: make(chan followed, 1), deadline: now.Add(c.cfg.WakeFollowWindow)}
	w.limit = w.deadline.Add(c.cfg.MaxUtterance + c.cfg.RecognitionTimeout)
	select {
	case c.wakes.jobs <- func(ctx context.Context) { c.wakeUp(ctx, phrase, frames, w) }:
		c.pending = w
	default:
		c.metrics.wakeDropped.Inc()
	}
}

// settleWake says what followed the wake word that waits, if one does.
func (c *conversation) settleWake(f followed) {
	if w := c.pending; w != nil {
		c.pending = nil
		w.outcome <- f
	}
}

// tickWake looks at the deadline and returns it, zero if there is none.
func (c *conversation) tickWake(now time.Time) time.Time {
	w := c.pending
	if w == nil {
		return time.Time{}
	}
	if now.Before(w.deadline) {
		return w.deadline
	}
	// Somebody may be speaking, and the recogniser not have said so yet.
	if u := c.utterance; u != nil && u.heard() && now.Before(w.limit) {
		w.deadline = now.Add(time.Second)
		return w.deadline
	}
	c.settleWake(followedSilence)
	return time.Time{}
}

// wakeUp runs beside the loop. What it counts is written once, when it is known
// what followed.
func (c *conversation) wakeUp(ctx context.Context, phrase string, frames [][]byte, w *waking) {
	defer c.shrug("a wake word")
	work, cancel := context.WithTimeout(ctx, wakeWorkTimeout)
	defer cancel()
	p, err := c.d.Wake.Profile(work, c.s.Device().DeviceID)
	if err != nil {
		c.log.Warn("could not take note of a wake word", "error", err)
		return
	}
	n := wakeword.Counts{Wakes: 1}
	if len(frames) > 0 && (p.SecondCheck || p.ConsentID != uuid.Nil) {
		if pcm := c.decodeWake(frames); len(pcm) > 0 {
			if p.ConsentID != uuid.Nil {
				if _, err := c.d.Wake.Record(work, p, pcm, asr.SampleRate); err != nil {
					c.log.Warn("could not record a wake word", "error", err)
				}
			}
			if p.SecondCheck {
				n.Add(c.checkWake(p, phrase, pcm))
			}
		}
	}
	cancel()
	switch <-w.outcome {
	case followedSpeech:
		n.FollowedSpeech = 1
	case followedSilence:
		n.FollowedSilence = 1
	}
	write, done := context.WithTimeout(ctx, wakeJobTimeout)
	defer done()
	if err := c.d.Wake.Count(write, p, n); err != nil {
		c.log.Warn("could not count a wake word", "error", err)
	}
}

// shrug keeps a panic here from ending the session.
func (c *conversation) shrug(what string) {
	if v := recover(); v != nil {
		c.log.Error("panic while handling "+what, "panic", v, "stack", string(debug.Stack()))
	}
}

// checkWake runs the second check and says what to count: nothing if the owner
// has not agreed to it. It ends with the session.
func (c *conversation) checkWake(p wakeword.Profile, phrase string, pcm []int16) (n wakeword.Counts) {
	failed := wakeword.Counts{CheckFailed: 1}
	defer func() {
		if v := recover(); v != nil {
			c.log.Error("panic in the second check of a wake word", "panic", v, "stack", string(debug.Stack()))
			n = failed
		}
	}()
	ctx, cancel := context.WithTimeout(c.ctx, wakeCheckTimeout)
	defer cancel()
	// Read now, not from the loader: the recogniser that the consent has to
	// name and the one the audio goes to are those of the set-up in force at
	// this moment, the tenant's own or else the platform's.
	settings, err := c.d.Settings.Load(ctx, c.s.Device(), c.s.Language())
	if err != nil {
		c.log.Debug("no second check of a wake word", "error", err)
		return failed
	}
	// Right before the audio is sent, and not from any cache.
	ok, err := c.d.Wake.MayCheck(ctx, c.s.Device().DeviceID, settings.ASR.Name)
	if err != nil {
		c.log.Warn("could not tell whether a wake word may be checked", "error", err)
		return n
	}
	if !ok {
		return n
	}
	select {
	case c.wakeChecks <- struct{}{}:
		defer func() { <-c.wakeChecks }()
	default:
		return failed // too many at once
	}
	r := wakecheck.Request{PCM: pcm, Phrase: p.Phrase, Language: p.Language}
	if r.Phrase == "" { // the product uses no model of ours
		r.Phrase, r.Language = phrase, settings.Language
	}
	if settings.ASR.Err == nil {
		r.ASR = settings.ASR.Provider
	}
	res, err := c.d.WakeChecker.Check(ctx, r)
	c.recorder.use(settings.Zone, Usage{RecognizedSeconds: res.Recognition.Audio.Seconds(), Platform: settings.ASR.Platform})
	switch {
	case err != nil:
		c.log.Debug("the second check of a wake word failed", "error", err)
		return failed
	case res.Accepted:
		return wakeword.Counts{CheckAccepted: 1}
	}
	return wakeword.Counts{CheckRejected: 1}
}

// decodeWake turns the frames into PCM at the rate of the recogniser, keeping
// the end.
func (c *conversation) decodeWake(frames [][]byte) []int16 {
	d, err := opus.NewDecoder(asr.SampleRate, 1)
	if err != nil {
		c.log.Error("no decoder", "error", err)
		return nil
	}
	defer d.Close()
	buf := make([]int16, asr.SampleRate*3/25) // 120 ms, the longest packet
	var pcm []int16
	for _, f := range frames {
		if n, err := d.Decode(f, buf); err == nil {
			pcm = append(pcm, buf[:n]...)
		}
	}
	if extra := len(pcm) - int(wakeAudioKept.Seconds()*asr.SampleRate); extra > 0 {
		pcm = pcm[extra:]
	}
	return pcm
}
