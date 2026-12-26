package voice

import (
	"context"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/audio/opus"
	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/moderation"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/text"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
)

const (
	// maxFrames bounds the audio waiting for the loop, which normally takes it
	// at once.
	maxFrames = 256
	// bargeInVoice is how much uninterrupted voice counts as talking over the
	// toy when the vendor sends no text before the end.
	bargeInVoice = 800 * time.Millisecond
	// bargeInWidth is how much recognised text does (text.Width): two Chinese
	// characters or a short English word. Less may be a cough.
	bargeInWidth = 4
	// wakeQuiet is how long a woken device must be quiet before the wake word
	// is answered. Somebody who goes straight on to the question is not to be
	// talked over: the firmware stops recording when it plays.
	wakeQuiet = time.Second
	// maxFailures is how often in a row recognition may fail before the
	// connection is given up, so that a broken vendor does not make the toy
	// apologise forever.
	maxFailures = 3
)

// conversation is the capability at work for one device. Everything below
// "owned by the loop" is touched by the loop goroutine only. Other goroutines
// pass it functions with post.
//
// The state follows from what exists:
//
//	idle       neither an utterance nor a turn
//	listening  an utterance that has not ended
//	thinking   an utterance that has ended, or a turn without sound yet
//	speaking   a turn that has begun to play
//
// In realtime mode a new utterance runs alongside the turn, to notice when the
// user talks over the toy.
type conversation struct {
	*Capability
	s   capability.Session
	cfg config.Voice
	log *slog.Logger
	ctx context.Context

	loader   *loader
	recorder *recorder
	leftOut  atomic.Bool         // that the model is not offered all tools has been logged
	speakers *speaker.Recognizer // nil if the feature is off
	revision uint64              // of the family that speakers has heard
	// Of the loop: the last identification that compared a voice, and how many
	// have not reported.
	compared  *identification
	comparing int
	wg        sync.WaitGroup

	mu     sync.Mutex
	queue  []func()
	frames int // media frames in queue
	over   bool
	wake   chan struct{}

	// Owned by the loop.
	mode       core.ListenMode
	micOpen    bool // the device sends audio that is meant for us
	media      core.MediaParams
	decoder    *opus.Decoder
	utterance  *utterance
	turn       *turn
	spec       *speculation // the answer made ahead of the end of utterance
	carry      *carried     // a question that goes on
	line       *line
	vendorLive bool // the recogniser sends text before the end
	failures   int  // of recognition, in a row
	activity   time.Time
	greetAt    time.Time // zero when there is nothing to greet
	greeted    bool
	waking     bool        // what greetAt is waiting to do is to answer a wake word
	woken      bool        // a wake word arrived; the device has not listened since
	closed     int         // frames that arrived while the device was not listening
	hangupAt   time.Time   // zero unless the connection is to be ended
	heardAwake wakeRing    // the audio of a wake word, until its detect
	wakes      *wakeWorker // nil if wake words are not taken note of
	pending    *waking     // the wake word whose outcome is open
}

func newConversation(ctx context.Context, cp *Capability, s capability.Session) *conversation {
	c := &conversation{
		Capability: cp, s: s, cfg: cp.d.Config, ctx: ctx, log: s.Log().With("capability", Name),
		recorder: newRecorder(ctx, cp.d.Archive, s.Device().DeviceID, s.Log(), cp.metrics),
		wake:     make(chan struct{}, 1),
	}
	if cp.d.recognizesSpeakers() {
		c.speakers = speaker.NewRecognizer(cp.d.Embedder, cp.d.SpeakerOptions)
	}
	c.loader = &loader{d: &cp.d, s: s, ctx: ctx, run: c.run}
	c.loader.refresh()
	if cp.d.Wake != nil {
		c.wakes = c.newWakeWorker()
	}
	c.run(c.loop)
	return c
}

// run starts a goroutine that Close waits for. A panic in it ends the session,
// not the node.
func (c *conversation) run(f func()) { c.wg.Go(func() { c.guard(f) }) }

func (c *conversation) guard(f func()) {
	defer func() {
		if v := recover(); v != nil {
			c.log.Error("panic in conversation", "panic", v, "stack", string(debug.Stack()))
			c.s.Close(core.ReasonInternal)
		}
	}()
	f()
}

// post hands a function to the loop. It never blocks, so it may be called with
// locks held. The order is kept.
func (c *conversation) post(f func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.over {
		c.queue = append(c.queue, f)
		signal(c.wake)
	}
}

// Handle implements capability.Handler. Only the audio track is of interest.
func (c *conversation) Handle(_ context.Context, m core.Message) {
	switch m := m.(type) {
	case core.MediaFrame:
		if m.Track != core.TrackAudio {
			return
		}
		c.mu.Lock()
		full := c.frames >= maxFrames
		if !full {
			c.frames++
		}
		c.mu.Unlock()
		if full {
			return // the loop hangs; it must not take the memory with it
		}
		c.post(func() {
			c.mu.Lock()
			c.frames--
			c.mu.Unlock()
			c.onFrame(m)
		})
	case core.MediaOpen:
		if m.Direction == core.Up && m.Track == core.TrackAudio {
			c.post(func() { c.onOpen(m.Mode) })
		}
	case core.MediaClose:
		if m.Direction == core.Up && m.Track == core.TrackAudio {
			c.post(c.onClose)
		}
	case core.MediaAbort:
		c.post(c.onAbort)
	case core.WakeWord:
		c.post(func() { c.onWakeWord(m.Text) })
	}
}

// Close implements capability.Handler. The session's context has ended.
func (c *conversation) Close() {
	c.wg.Wait()
	if c.wakes != nil {
		c.wakes.stop()
	}
	c.recorder.close()
}

func (c *conversation) loop() {
	defer c.finish()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		c.mu.Lock()
		queue := c.queue
		c.queue = nil
		c.mu.Unlock()
		for _, f := range queue {
			if c.ctx.Err() != nil {
				return
			}
			f()
		}
		var due <-chan time.Time
		if at := c.tick(time.Now()); !at.IsZero() {
			timer.Reset(time.Until(at))
			due = timer.C
		}
		select {
		case <-c.wake:
		case <-due:
		case <-c.ctx.Done():
			return
		}
	}
}

// finish ends whatever is going on when the session has closed.
func (c *conversation) finish() {
	if u := c.utterance; u != nil && u.text != "" {
		c.settleWake(followedSpeech)
	}
	c.settleWake(followedSilence)
	if c.wakes != nil {
		close(c.wakes.jobs)
	}
	c.mu.Lock()
	c.over = true
	c.queue = nil
	c.mu.Unlock()
	c.dropUtterance()
	if t := c.turn; t != nil {
		c.turn = nil
		t.out.stop()
		t.cancel()
		t.settle(true)
	}
	if c.decoder != nil {
		_ = c.decoder.Close()
	}
}

// tick does what is due and returns when to look again; zero means never.
func (c *conversation) tick(now time.Time) time.Time {
	var next time.Time
	// earliest reports whether t has come and otherwise remembers it.
	earliest := func(t time.Time) bool {
		if !now.Before(t) {
			return true
		}
		if next.IsZero() || t.Before(next) {
			next = t
		}
		return false
	}
	if at := c.tickWake(now); !at.IsZero() {
		earliest(at)
	}
	if !c.hangupAt.IsZero() && earliest(c.hangupAt) {
		c.hangupAt = time.Time{}
		c.s.Close(core.ReasonFinished)
		return time.Time{}
	}
	if u := c.utterance; u != nil {
		switch {
		case !u.ended.IsZero():
			if earliest(u.ended.Add(c.cfg.RecognitionTimeout)) {
				c.log.Warn("no recognition result in time")
				c.metrics.failure("asr", "", errSlow)
				if u.text == "" && u.voice.Voiced() >= realVoice {
					c.trouble(u)
				} else {
					c.accept(u, u.text)
				}
				return now // look again at once
			}
		default:
			reason, at := u.over(now)
			if reason != "" {
				c.endUtterance(u, reason)
				return now
			}
			earliest(at)
			c.speculate(u)
		}
	}
	if !c.greetAt.IsZero() && c.turn == nil {
		if u := c.utterance; u == nil || u.heard() {
			c.greetAt = time.Time{}
		} else if earliest(c.greetAt) {
			// Somebody may just be starting to speak.
			if c.waking && u != nil && u.voice.Voiced() > 0 && u.voice.Silence() < greetPause {
				c.greetAt = now.Add(realVoice)
				return now
			}
			c.greet()
			return now
		}
	}
	if c.cfg.IdleHangup > 0 && c.micOpen && c.turn == nil && earliest(c.activity.Add(c.cfg.IdleHangup)) {
		c.log.Info("nobody is talking")
		c.s.Close(core.ReasonFinished)
		return time.Time{}
	}
	return next
}

// Messages from the device.

func (c *conversation) onOpen(mode core.ListenMode) {
	media, ok := c.s.Media()
	if !ok || media.Down.FrameDuration <= 0 || media.Down.SampleRate <= 0 {
		c.log.Warn("the device listens without audio parameters")
		return
	}
	// A device that starts to listen has stopped playing.
	c.interrupt()
	c.dropUtterance()
	if mode == "" {
		mode = core.ListenAuto
	}
	c.media, c.mode, c.micOpen = media, mode, true
	c.activity = time.Now()
	if c.decoder != nil {
		_ = c.decoder.Reset()
	}
	switch {
	case c.woken && mode != core.ListenManual:
		c.answerWake()
	case !c.greeted && mode != core.ListenManual:
		c.greetAt, c.waking = c.activity.Add(c.cfg.GreetingDelay), false
	}
	c.woken, c.greeted, c.closed = false, true, 0
	c.heardAwake.take(time.Now())
	c.listen(nil)
	c.warm()
}

// onWakeWord: the device has heard its wake word. The firmware then waits for
// nothing: it starts to listen at once, and only after that can it be answered,
// because listening again would cut the answer off.
func (c *conversation) onWakeWord(phrase string) {
	// What came since the device last listened was the wake word itself. It is
	// dropped on purpose: there is nothing to do with the words that woke the
	// toy, and recognised they would be taken for a question.
	c.metrics.wake.Add(float64(c.closed))
	c.closed = 0
	c.watchWake(phrase, c.heardAwake.take(time.Now()))
	if c.micOpen {
		if c.mode != core.ListenManual && c.turn == nil {
			c.answerWake()
		}
		return
	}
	c.woken = true
}

// answerWake has the wake word answered once it has been quiet for a moment.
func (c *conversation) answerWake() {
	c.greetAt, c.waking = time.Now().Add(wakeQuiet), true
}

func (c *conversation) onFrame(f core.MediaFrame) {
	u := c.utterance
	if !c.micOpen || u == nil {
		if !c.micOpen {
			c.closed++
			// Only an idle session hears a wake word.
			if c.wakes != nil && c.utterance == nil && c.turn == nil {
				c.heardAwake.add(f.Payload, time.Now())
			}
		}
		return
	}
	pcm := c.decode(f)
	if len(pcm) == 0 {
		return
	}
	u.hear(pcm, time.Now())
	if s := c.spec; s != nil && s.u == u && u.voice.Voiced()-s.voiced >= resumed {
		c.discard(discardSpeech)
		c.prepare()
	}
	// An answer to a wake word that is not audible yet gives way to the first
	// sound: once the device plays, it no longer hears.
	if t := c.turn; t != nil && t.kind == turnWake && !t.out.playing() && u.voice.Voiced() >= realVoice {
		c.interrupt()
	}
	if c.turn != nil && u.ended.IsZero() && (!c.vendorLive || u.err != nil) && u.voice.Run() >= bargeInVoice {
		c.bargeIn(u)
	}
	// Text may have come before there was enough voice to go by.
	if c.turn != nil && c.mode == core.ListenAuto && c.utterance == u && u.ended.IsZero() && u.text != "" &&
		c.barges(u, u.text) {
		c.bargeIn(u)
	}
}

func (c *conversation) onClose() {
	c.heardAwake = wakeRing{}
	c.micOpen = false
	c.greetAt = time.Time{}
	if u := c.utterance; u != nil && u.ended.IsZero() {
		c.endUtterance(u, "device")
	}
}

func (c *conversation) onAbort() {
	c.heardAwake = wakeRing{}
	c.greetAt = time.Time{}
	c.interrupt()
	c.dropUtterance()
	// A realtime device goes on sending without announcing it again. The others
	// do if they were still listening.
	if c.micOpen {
		c.listen(nil)
	}
}

// Listening.

// listen starts an utterance, which begins with the audio in head.
func (c *conversation) listen(head []int16) {
	c.dropUtterance()
	c.loader.refresh()
	c.utterance = c.newUtterance()
	if len(head) > 0 {
		c.utterance.hear(head, time.Now())
	}
}

// dropUtterance forgets what is being heard, and what was prepared for it.
func (c *conversation) dropUtterance() {
	c.heardAwake = wakeRing{}
	c.discard(discardDropped)
	if u := c.utterance; u != nil {
		c.utterance = nil
		u.cancel()
	}
	c.carry = nil
	c.line.release(c)
	c.line = nil
}

func (c *conversation) onRecognised(u *utterance, ev asr.Event) {
	if c.utterance != u {
		return
	}
	said := strings.TrimSpace(ev.Text)
	now := time.Now()
	if said != "" && said != u.text {
		u.text, u.textAt = said, now
		if u.partialAt.IsZero() {
			u.partialAt = now
		}
		c.activity = now
		if s := c.spec; s != nil && s.u == u && ev.Type != asr.Final && !text.SameMeaning(said, s.said) {
			c.discard(discardTextChanged)
		}
		// The synthesiser is connected while the child is still speaking.
		if c.cfg.SpeculateSilence > 0 && c.turn == nil && u.ended.IsZero() {
			c.prepare()
		}
	}
	switch ev.Type {
	case asr.Partial:
		c.vendorLive = true
		if c.turn != nil && c.barges(u, said) {
			c.bargeIn(u)
		}
	case asr.EndOfUtterance:
		c.vendorLive = true
		// With push-to-talk, only the button ends an utterance.
		if u.mode == core.ListenManual || !u.ended.IsZero() || said == "" || !c.vendorEndCounts(u, said) {
			return
		}
		u.ended = now
		c.metrics.ends.WithLabelValues("vendor").Inc()
		c.accept(u, said)
	case asr.Final:
		if u.ended.IsZero() { // the vendor gave up early
			u.ended = now
			c.metrics.ends.WithLabelValues("vendor").Inc()
		}
		c.accept(u, said)
	}
}

func (c *conversation) onRecognitionFailed(u *utterance, err error) {
	if c.utterance != u {
		return
	}
	u.err = err
	if u.ended.IsZero() {
		return // apologise when the child has finished, not in the middle
	}
	if u.text != "" {
		c.accept(u, u.text)
		return
	}
	c.trouble(u)
}

// endUtterance ends an utterance without the vendor and waits for its text.
func (c *conversation) endUtterance(u *utterance, reason string) {
	u.ended = time.Now()
	c.metrics.ends.WithLabelValues(reason).Inc()
	u.queue.finish()
	switch {
	case u.err != nil && u.text == "":
		c.trouble(u)
	case u.err != nil:
		c.accept(u, u.text)
	case u.heard() && c.turn == nil:
		u.speaker(true)
		c.prepare()
	}
}

// clearly reports whether text heard during a reply means that the user wants
// to be heard, and is not the toy's own voice.
func (c *conversation) clearly(heard string) bool {
	if text.Width(heard) < bargeInWidth {
		return false
	}
	return !strings.Contains(text.Normalize(c.turn.out.showing()), text.Normalize(heard))
}

// accept takes the final text of an utterance and answers it.
func (c *conversation) accept(u *utterance, said string) {
	c.heardAwake = wakeRing{}
	c.utterance = nil
	u.cancel()
	c.failures = 0
	ignored := said == "" || !text.Speakable(said)
	if !ignored && c.turn != nil {
		if ignored = !c.barges(u, said); !ignored {
			c.bargeIn(u)
		}
	}
	if ignored {
		c.carry = nil
		c.discard(discardFinal)
		if c.micOpen && c.mode != core.ListenManual {
			c.listen(u.tail)
		}
		return
	}
	c.greetAt = time.Time{}
	c.settleWake(followedSpeech)
	who := u.speaker(true)
	if who != nil {
		who.end = u.speechEnd()
	}
	var t *turn
	question := c.question(u, said)
	if s := c.spec; s != nil && s.u == u {
		// A guest's answer was made without anything of anybody, so whoever
		// speaks may have it; one made for a member goes to nobody else.
		asked := who.now()
		if s.t.asGuest {
			asked = nobody
		}
		switch {
		// Nothing is let out that the word filter has not seen as it was said.
		case !text.SameMeaning(s.t.heard, question) || !c.passes(s.t, question, s.t.limit(asked)):
			c.discard(discardFinal)
		// Only a soft lock lets a guest in, and a member who is known in time
		// gets an answer of their own.
		case s.t.asGuest && (!c.soft() || c.inTime(u) && who.passesLock()):
			c.discard(discardSpeaker)
		// Nobody is let past a lock by an answer made ahead: what was heard in
		// the end has to pass too.
		case !s.t.asGuest && c.locked() && !who.passesLock():
			c.discard(discardSpeaker)
		case !s.t.asGuest && stale(*s.t.assumed, who.now()):
			c.discard(discardSpeaker)
		default:
			t, c.spec = s.t, nil
			t.heardBy = who
		}
	}
	held := t != nil
	if !held {
		c.prepare()
		t = c.newTurn(turnAnswer, question, time.Time{}, who)
		t.part = partly(u, who)
		t.long = whole(u.audio, u.voice.Silence())
	}
	c.carry = nil
	t.record = said
	if who != nil {
		who.whole = who.speech >= u.voice.Voiced()
		if !who.whole && !held {
			t.whole = u.audio // no more is added after the end
		}
		// A long utterance may be of two people: nothing is learnt from it.
		who.whole = who.whole && t.long == nil
	}
	now := time.Now()
	if !u.partialAt.IsZero() && !u.speech.IsZero() {
		t.measure(stageFirstPartial, u.partialAt.Sub(u.speech))
	}
	_ = c.s.Send(core.Transcript{Role: core.RoleUser, Text: said})
	_ = c.s.Send(core.Emotion{Name: text.Thinking, Text: text.Emoji(text.Thinking)})
	t.unvoiced = u.voiceEnd.IsZero()
	t.begin(u.speechEnd())
	t.stage(stageEndpoint, u.ended)
	t.stage(stageTranscript, now)
	if held {
		c.turn = t
		c.metrics.speculation.WithLabelValues(speculationUsed, "").Inc()
		t.confirm()
	} else {
		c.metrics.speculation.WithLabelValues(speculationNone, "").Inc()
		c.start(t)
	}
	// In auto mode the device records until the answer starts to play, and a
	// child who goes on meanwhile is heard.
	if c.micOpen && (c.mode == core.ListenRealtime ||
		c.mode == core.ListenAuto && c.cfg.ConfirmSilence > 0 && c.vendorLive) {
		c.listen(u.tail)
	}
}

// passes reports whether the word filter lets through what was finally heard,
// for an answer that was made ahead. If it does not, or cannot say at once, the
// answer is made again and filtered there.
func (c *conversation) passes(t *turn, said string, who person) bool {
	p := t.known()
	if p == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(c.ctx, moderationTimeout)
	defer cancel()
	passed := make(chan bool, 1)
	// Not one of c.wg: a filter that ignores its context must not keep the
	// session from closing either.
	go c.guard(func() {
		v, err := c.moderate(ctx, p, moderation.Heard, said, who)
		passed <- err == nil && !v.Blocked
	})
	select {
	case ok := <-passed:
		return ok
	case <-ctx.Done():
		return false
	}
}

// trouble apologises for an utterance that could not be recognised, if there
// was one.
func (c *conversation) trouble(u *utterance) {
	c.heardAwake = wakeRing{}
	c.discard(discardDropped)
	c.utterance, c.carry = nil, nil
	u.cancel()
	if u.voice.Voiced() < realVoice || c.turn != nil {
		if c.micOpen && c.mode != core.ListenManual {
			c.listen(u.tail)
		}
		return
	}
	c.failures++
	c.greetAt = time.Time{}
	c.settleWake(followedUnknown) // somebody spoke, or something sounded
	c.start(c.newTurn(turnTrouble, "", u.speechEnd(), nil))
	if c.micOpen && c.mode == core.ListenRealtime {
		c.listen(u.tail)
	}
}

// Answering.

func (c *conversation) start(t *turn) {
	c.heardAwake = wakeRing{}
	c.turn = t
	c.run(t.run)
}

func (c *conversation) greet() {
	c.greetAt = time.Time{}
	if c.waking {
		c.waking = false
		c.start(c.newTurn(turnWake, "", time.Time{}, nil))
		return
	}
	if p := c.loader.peek(); p != nil && text.Speakable(p.Greeting) {
		c.start(c.newTurn(turnGreeting, "", time.Time{}, nil))
	}
}

// interrupt stops the current turn, if any. When it returns, nothing of it can
// reach the device any more.
func (c *conversation) interrupt() {
	t := c.turn
	if t == nil {
		return
	}
	c.turn = nil
	opened := t.out.stop()
	t.cancel()
	t.settle(true)
	c.observe(t.heardBy)
	if opened {
		_ = c.s.Send(core.MediaClose{Direction: core.Down})
	}
	c.activity = time.Now()
}

// onSpeaking: the device was told to play.
func (c *conversation) onSpeaking(t *turn) {
	if c.turn == t {
		c.closeMic()
	}
}

// closeMic follows the device, which stops recording when it plays, except in
// realtime mode.
func (c *conversation) closeMic() {
	if c.mode != core.ListenRealtime {
		c.micOpen = false
		c.dropUtterance()
	}
}

func (c *conversation) onTurnDone(t *turn) {
	if c.turn != t {
		return // interrupted and settled
	}
	c.turn, c.heardAwake = nil, wakeRing{}
	opened := t.out.close()
	t.settle(false)
	c.observe(t.heardBy)
	c.activity = time.Now()
	// Whoever woke the toy has the whole window after its answer.
	if w := c.pending; w != nil && t.kind == turnWake {
		w.deadline = c.activity.Add(c.cfg.WakeFollowWindow)
		w.limit = w.deadline.Add(c.cfg.MaxUtterance + c.cfg.RecognitionTimeout)
	}
	if opened {
		_ = c.s.Send(core.MediaClose{Direction: core.Down})
		c.closeMic()
	}
	if c.failures >= maxFailures {
		c.log.Error("giving up: speech recognition keeps failing", "times", c.failures)
		c.hangupAt = c.activity.Add(c.cfg.PlayoutLead + 500*time.Millisecond) // let it play
		return
	}
	// After a turn without sound the device is still listening.
	if c.micOpen && c.utterance == nil {
		c.listen(nil)
	}
	if opened && t.kind == turnAnswer {
		c.keepApology()
	}
}

// keepApology synthesises the apology once per voice, in the background, for
// the day when the synthesiser fails.
func (c *conversation) keepApology() {
	p := c.loader.peek()
	if p == nil {
		return
	}
	p = c.speaking(p)
	k := phraseKey{voice: p.VoiceKey, rate: c.media.Down.SampleRate, text: phraseTrouble.say(p.Language)}
	if !c.phrases.claim(k) {
		return
	}
	c.run(func() {
		defer c.phrases.release(k)
		ctx, cancel := context.WithTimeout(c.ctx, c.cfg.ReplyTimeout)
		defer cancel()
		s, err := c.openTTS(ctx, p, k.rate)
		if err != nil {
			return
		}
		defer func() {
			_ = s.Close()
			c.recorder.use(p.Zone, Usage{SynthesizedCharacters: int64(s.Usage().Characters), Platform: p.TTS.Platform})
		}()
		if s.Write(k.text) != nil || s.Finish() != nil {
			return
		}
		c.phrases.put(phraseKey{voice: s.key, rate: k.rate, text: k.text}, readAll(s), c.keptFor(s))
	})
}
