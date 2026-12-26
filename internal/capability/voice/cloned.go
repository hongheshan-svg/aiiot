package voice

// A cloned voice depends on more than a preset one: a slot at the vendor that
// may have been lost, a model that may be slow. The toy never falls silent for
// it, and the child is not kept waiting: a short filler is said in the parent's
// voice while the answer is on its way, and if it does not come, the default
// voice says the answer.

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
)

const (
	// The waits for a cloned voice count from the end of speech and are not
	// moved by anything. Without audio of it at fillerAt a stored filler is
	// played, or the default voice takes over if there is none; without audio
	// at standInAt the default voice takes over.
	fillerAt  = 800 * time.Millisecond
	standInAt = 2500 * time.Millisecond
	// clonedPatience is how long a cloned voice that has been speaking may
	// leave the rest of a reply unanswered.
	clonedPatience = 3 * time.Second
	// A slow model or tool is not the voice's fault: the default voice takes
	// over from an answer only once the cloned voice has had its text for
	// ownTime, or for slowAfter where there is no filler. A voice given up
	// that had it that long counts as slow.
	ownTime   = time.Second
	slowAfter = 500 * time.Millisecond

	// A voice that is slow or unreachable strikes times within strikeWindow,
	// or that the vendor refuses, is rested: for restFirst, and twice as long
	// each further time, up to restMax.
	strikes      = 3
	strikeWindow = 5 * time.Minute
	restFirst    = time.Minute
	restMax      = 10 * time.Minute
)

// errLate: the default voice has taken over from a cloned voice that was not in
// time.
var errLate = errors.New("voice: the cloned voice is late")

// brokenVoices remembers, on this node, how cloned voices have failed.
type brokenVoices struct {
	mu     sync.Mutex
	voices map[string]*voiceFaults // by VoiceKey
}

type voiceFaults struct {
	strikes []time.Time
	rests   int // in a row, without a success in between
	until   time.Time
}

// failed counts a failure. A definite one rests the voice at once.
func (b *brokenVoices) failed(key string, definite bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	old := func(t time.Time) bool { return now.Sub(t) >= strikeWindow }
	for k, f := range b.voices {
		f.strikes = slices.DeleteFunc(f.strikes, old)
		if len(f.strikes) == 0 && now.Sub(f.until) >= restMax {
			delete(b.voices, k)
		}
	}
	if b.voices == nil {
		b.voices = map[string]*voiceFaults{}
	}
	f := b.voices[key]
	if f == nil {
		f = &voiceFaults{}
		b.voices[key] = f
	}
	if now.Before(f.until) {
		return // rested already
	}
	f.strikes = append(f.strikes, now)
	if definite || len(f.strikes) >= strikes {
		f.until = now.Add(min(restFirst<<min(f.rests, 8), restMax))
		f.rests++
		f.strikes = nil
	}
}

// worked notes that the voice has spoken: the next rest is a short one again.
func (b *brokenVoices) worked(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if f := b.voices[key]; f != nil && !time.Now().Before(f.until) {
		f.rests = 0
	}
}

func (b *brokenVoices) has(key string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	f := b.voices[key]
	return f != nil && time.Now().Before(f.until)
}

// keptFor is how long audio made by a session is kept: zero for no limit.
func (c *conversation) keptFor(s *spoken) time.Duration {
	if !s.cloned {
		return 0
	}
	return c.cfg.SettingsMaxAge
}

// speaking returns p with the voice that speaks now: the default one in place
// of a cloned voice that is rested, or whose settings are so old that the voice
// may have been deleted and its slot given to somebody else.
func (c *conversation) speaking(p *profile) *profile {
	if !p.Cloned || p.Fallback == nil {
		return p
	}
	stale := c.cfg.SettingsMaxAge > 0 && time.Since(p.loaded) > 2*c.cfg.SettingsMaxAge
	if !stale && !c.broken.has(p.VoiceKey) {
		return p
	}
	return standIn(p)
}

// standIn returns p with the default voice.
func standIn(p *profile) *profile {
	v := *p.SettingsValue
	v.TTS, v.Voice, v.VoiceKey = p.Fallback.TTS, p.Fallback.Voice, p.Fallback.VoiceKey
	v.Cloned, v.Fallback, v.Fillers = false, nil, nil
	q := *p
	q.SettingsValue = &v
	return &q
}

// spoken is a session of the synthesiser that knows whose voice it speaks
// with: what it produces is kept under that voice and no other.
type spoken struct {
	tts.Session
	key    string // the VoiceKey
	cloned bool
}

// replyVoice is what a reply knows about the cloned voice it is meant to have.
type replyVoice struct {
	// order is held while audio of the answer or a filler is let in, so that a
	// filler cannot follow the start of the answer. It is never taken with the
	// output locked; mu may be.
	order   sync.Mutex
	mu      sync.Mutex
	standIn bool // the default voice says the rest
	heard   bool // audio of the cloned voice is there
	// given is when the voice was first given text to say.
	given  time.Time
	cancel context.CancelCauseFunc // of the session being listened to
	due    chan struct{}           // closed when the reply has something to say
	isDue  bool
	gave   chan struct{} // closed when there is text to say
	// answer: what is coming is the model's answer to what was said, and not
	// one of the platform's own words. Only that is preceded by a filler.
	answer, ours bool
}

// answers marks that the model is asked: a filler may precede what it says.
func (r *replyVoice) answers() {
	r.mu.Lock()
	r.answer = true
	r.mu.Unlock()
	r.speaks()
}

// noAnswer marks that the platform says something of its own instead.
func (r *replyVoice) noAnswer() {
	r.mu.Lock()
	r.ours = true
	r.mu.Unlock()
	r.speaks()
}

func (r *replyVoice) fillable() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.answer && !r.ours
}

// speaks marks that there will be something to say.
func (r *replyVoice) speaks() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.isDue {
		r.isDue = true
		close(r.due)
	}
}

// listen notes the session about to be opened, so that it can be given up. It
// reports whether the default voice has taken over already.
func (r *replyVoice) listen(cancel context.CancelCauseFunc) (standIn bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cancel = cancel
	return r.standIn
}

func (r *replyVoice) gaveText() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.given.IsZero() {
		r.given = time.Now()
		close(r.gave)
	}
}

// speaking reports whether audio of the cloned voice has come.
func (r *replyVoice) speaking() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.heard
}

// claim is called before audio of the cloned voice is used, and reports whether
// it still may be.
func (r *replyVoice) claim() bool {
	r.order.Lock()
	defer r.order.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.standIn && !r.heard {
		return false
	}
	r.heard = true
	return true
}

// speaking is the conversation's, for this reply: once the default voice has
// taken over it says the whole rest.
func (t *turn) speaking(p *profile) *profile {
	if !p.Cloned || p.Fallback == nil {
		return p
	}
	q := t.c.speaking(p)
	t.voice.mu.Lock()
	defer t.voice.mu.Unlock()
	if !q.Cloned {
		t.voice.standIn = true
	}
	if t.voice.standIn {
		return standIn(p)
	}
	return q
}

// fallBack gives up on the cloned voice after err and reports whether the
// default voice takes over.
func (t *turn) fallBack(err error) bool {
	p := t.known()
	if p == nil {
		return false
	}
	q := t.speaking(p)
	if !q.Cloned {
		return false
	}
	c := t.c
	t.voice.mu.Lock()
	t.voice.standIn = true
	t.voice.mu.Unlock()
	c.broken.failed(q.VoiceKey, !provider.Retryable(err) && !errors.Is(err, errSlow))
	c.metrics.fallbacks.WithLabelValues(errorLabel(err)).Inc()
	c.metrics.failure("tts", q.TTS.Name, err)
	c.log.Warn("a cloned voice failed; the default voice takes over", "provider", q.TTS.Name, "error", err)
	return true
}

// giveUpCloned has the default voice take over, unless audio of the cloned
// voice has come.
func (t *turn) giveUpCloned(p *profile) {
	c := t.c
	t.voice.mu.Lock()
	defer t.voice.mu.Unlock()
	if t.voice.heard || t.voice.standIn {
		return
	}
	t.voice.standIn = true
	if t.voice.cancel != nil {
		t.voice.cancel(errLate)
	}
	// A voice that was given nothing to say in time is not to blame.
	if !t.voice.given.IsZero() && time.Since(t.voice.given) >= slowAfter {
		c.broken.failed(p.VoiceKey, false)
		c.metrics.fallbacks.WithLabelValues("slow").Inc()
		c.log.Info("a cloned voice was too slow; the default voice takes over", "provider", p.TTS.Name)
	}
}

// hurry keeps the child from waiting for a cloned voice. It ends with ctx,
// which lasts as long as the synthesis of the reply.
func (t *turn) hurry(ctx context.Context) {
	if !t.confirmed(ctx) {
		return
	}
	p, err := t.profile(ctx)
	if err != nil || !t.speaking(p).Cloned {
		return
	}
	select {
	case <-t.voice.due:
	case <-ctx.Done():
		return
	}
	t.mu.Lock()
	since := t.since
	t.mu.Unlock()
	if since.IsZero() { // the toy speaks first
		since = time.Now()
	}
	until := func(after time.Duration) bool {
		timer := time.NewTimer(time.Until(since.Add(after)))
		defer timer.Stop()
		select {
		case <-timer.C:
			return true
		case <-ctx.Done():
			return false
		}
	}
	if !until(fillerAt) {
		return
	}
	// Without a filler the default voice takes over now, from an answer once
	// there is one.
	deadline, grace := since.Add(fillerAt), time.Duration(0)
	if t.voice.fillable() {
		grace = slowAfter
		if len(p.Fillers) > 0 && t.playFiller(ctx, p.Fillers[rand.IntN(len(p.Fillers))]) {
			deadline, grace = since.Add(standInAt), ownTime
		}
	}
	select {
	case <-t.voice.gave:
	case <-ctx.Done():
		return
	}
	t.voice.mu.Lock()
	if own := t.voice.given.Add(grace); own.After(deadline) {
		deadline = own
	}
	t.voice.mu.Unlock()
	if until(deadline.Sub(since)) {
		t.giveUpCloned(p)
	}
}

// playFiller plays a filler, unless the answer has begun or is not in the
// cloned voice any more. It is no part of what was said. It reports false if
// the filler cannot be played.
func (t *turn) playFiller(ctx context.Context, f Filler) bool {
	if f.load != nil {
		var err error
		if f, err = f.load(ctx); err != nil {
			return false
		}
	}
	rate := t.out.media.SampleRate
	pcm, err := audio.Resample(f.PCM, f.Rate, rate)
	if err != nil {
		return false
	}
	y := &synthesiser{o: t.out}
	// Held while it is queued, so that the answer cannot get before it.
	t.voice.order.Lock()
	defer t.voice.order.Unlock()
	t.voice.mu.Lock()
	over := t.voice.heard || t.voice.standIn
	t.voice.mu.Unlock()
	if over {
		return true
	}
	t.out.mu.Lock()
	epoch := t.out.epoch
	t.out.mu.Unlock()
	t.waitedFor("filler")
	err = y.playKept(epoch, &segment{text: f.Text, phrase: true, filler: true}, pcm)
	return err == nil || errors.Is(err, errDiscarded)
}
