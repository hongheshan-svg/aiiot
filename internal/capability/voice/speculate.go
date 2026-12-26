package voice

// Answering within a second. The end of speech is only certain after about half
// a second of silence, and a model and a synthesiser need about as long again,
// so both are started after a short pause already, with the text so far. Such a
// turn is held: nothing of it reaches the device, no tool runs and nothing is
// recorded until the end is confirmed and the text still means the same.
// Otherwise it is thrown away. See docs/latency.md.

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/text"
	"github.com/hongheshan-svg/aiiot/internal/core"
)

const (
	// maxSpeculations bounds what an utterance with many pauses may cost.
	maxSpeculations = 2
	// textStable is how long a text must not have changed to be taken as the
	// whole of it.
	textStable = 100 * time.Millisecond
	// resumed is how much new voice after a pause means that speech goes on.
	resumed = 60 * time.Millisecond
	// noisy: we still hear voice, so a vendor that reports the end hears better.
	noisy = 100 * time.Millisecond
	// continuation: speech that starts again so soon after the end of a
	// question belongs to it.
	continuation = 1500 * time.Millisecond
	// moderationTimeout bounds the check of the final text, which the loop waits
	// for.
	moderationTimeout = 200 * time.Millisecond
	// memberLatest is how long after the end of speech the answer to a member
	// may still be started in place of a guest's and be heard within the second.
	memberLatest = 250 * time.Millisecond
)

// The results of speculation, and why one was discarded, as metric labels.
const (
	speculationUsed      = "used"
	speculationDiscarded = "discarded"
	speculationNone      = "none" // an answer that was not made ahead

	discardSpeech      = "speech"
	discardTextChanged = "text_changed"
	discardFinal       = "final_differs"
	discardSpeaker     = "speaker"
	discardDropped     = "dropped"
)

// speculation is the turn that is being made ahead of the end of an utterance.
type speculation struct {
	t      *turn
	u      *utterance
	said   string        // the text it answers
	voiced time.Duration // of u when it was started
}

// carried is a question whose speaker went on before it was answered. It belongs
// to the utterance that went on, and ends with it.
type carried struct {
	u    *utterance
	said string
	who  *identification
}

// ahead is the confirmation silence of a text, or zero where the end is left to
// the vendor and the other rules.
func (u *utterance) ahead() time.Duration {
	cfg := u.c.cfg
	if cfg.ConfirmSilence == 0 || u.mode == core.ListenManual || u.err != nil || u.text == "" {
		return 0
	}
	switch text.Completeness(u.text, u.c.language()) {
	case text.Unfinished:
		return cfg.ConfirmSilenceUnfinished
	case text.Ended:
		return cfg.ConfirmSilenceComplete
	}
	return cfg.ConfirmSilence
}

// vendorEndCounts decides whether the vendor's end of an utterance is taken at
// its word. A child who pauses in the middle of a sentence is waited for.
func (c *conversation) vendorEndCounts(u *utterance, said string) bool {
	if c.cfg.ConfirmSilence == 0 {
		return true
	}
	switch text.Completeness(said, c.language()) {
	case text.Unfinished:
		return false
	case text.Ended:
		return true
	}
	s := u.voice.Silence()
	return s < noisy || s >= c.cfg.ConfirmSilence
}

func (c *conversation) language() string {
	if p := c.loader.peek(); p != nil {
		return p.Language
	}
	return c.s.Language()
}

// speculate starts an answer ahead if it is time.
func (c *conversation) speculate(u *utterance) {
	after := c.cfg.SpeculateSilence
	// A guest's answer gives way to a member's while there is time for that.
	if s := c.spec; s != nil && s.u == u && s.t.asGuest && u.tries < maxSpeculations && c.inTime(u) && u.who.passesLock() {
		c.discard(discardSpeaker)
	}
	if after == 0 || c.spec != nil || c.turn != nil || u.mode == core.ListenManual || u.err != nil ||
		u.text == "" || u.tries >= maxSpeculations {
		return
	}
	// A recogniser is behind: its text is missing the last words until it
	// changes after the voice has stopped. If it does not, wait a little longer
	// before taking it to be all.
	if !u.textAt.After(u.voiceEnd) {
		after += textStable
	}
	if u.voice.Silence() < after {
		return
	}
	p := c.loader.peek()
	if p == nil || p.NoInstantReply || !text.Speakable(u.text) ||
		text.Completeness(u.text, p.Language) == text.Unfinished {
		return
	}
	who := u.speaker(false)
	// With a lock the answer depends on who speaks. A soft one answers anybody,
	// so while the voice is not known to pass, the answer made ahead is a
	// guest's. A strict one makes nothing ahead until it passes, which a later
	// frame tries again.
	guest := p.lock == speaker.LockSoft && !who.passesLock()
	if p.lock == speaker.LockStrict && !who.passesLock() {
		return
	}
	u.tries++
	assumed := who.now()
	// Waiting for the voice to be compared would cost the second that answering
	// ahead is for: until then assumed is nobody, and nothing personal is used.
	c.prepare()
	t := c.newTurn(turnAnswer, c.question(u, u.text), time.Time{}, who)
	t.part = partly(u, who)
	t.long = whole(u.audio, u.voice.Silence())
	if guest {
		assumed = nobody
		t.asGuest = true
	}
	assumed.part = t.part
	t.hold(assumed)
	c.spec = &speculation{t: t, u: u, said: u.text, voiced: u.voice.Voiced()}
	c.run(t.run)
}

// inTime reports whether an answer started now may still replace a guest's.
func (c *conversation) inTime(u *utterance) bool {
	return u.voice.Silence() <= memberLatest
}

// discard throws away the answer made ahead, if there is one.
func (c *conversation) discard(reason string) {
	s := c.spec
	if s == nil {
		return
	}
	c.spec = nil
	s.t.throwAway()
	c.metrics.speculation.WithLabelValues(speculationDiscarded, reason).Inc()
}

// locked reports whether the device answers by who speaks.
func (c *conversation) locked() bool {
	p := c.loader.peek()
	return p != nil && p.lock != speaker.LockOff
}

// passesLock reports whether the voice is known to pass a lock, as the gate of
// an answer decides it: one of the family, and a word too short to compare only
// within a running conversation.
func (id *identification) passesLock() bool {
	if !id.ready() {
		return false
	}
	r := id.result
	if r.Reused && !id.running {
		return false
	}
	return id.current(r).Family
}

// strict reports whether the device answers only the family.
func (c *conversation) strict() bool {
	p := c.loader.peek()
	return p != nil && p.lock == speaker.LockStrict
}

// soft reports whether the device answers strangers as guests.
func (c *conversation) soft() bool {
	p := c.loader.peek()
	return p != nil && p.lock == speaker.LockSoft
}

// question is what the model is asked: what u said, after what was cut off when
// it began.
func (c *conversation) question(u *utterance, said string) string {
	k := c.carry
	// What a strict lock would not answer is not taken along.
	if k == nil || k.u != u || c.strict() && !k.who.passesLock() {
		return said
	}
	if was, is := k.who.now(), u.who.now(); was.Status == speaker.Identified &&
		(is.Status == speaker.Unknown || is.Status == speaker.Identified && is.Member.ID != was.Member.ID) {
		return said // somebody else has the toy
	}
	return text.Join(k.said, said)
}

// barges reports whether what u said during a turn stops it. In auto mode that
// is only asked before the answer plays, and then only the same speaker going on
// counts: a voice has to be there, since recognisers make words of noise, soon
// after the question, so that a television later does not take the answer away,
// and not recognised as somebody else.
func (c *conversation) barges(u *utterance, said string) bool {
	if !c.clearly(said) {
		return false
	}
	if c.mode != core.ListenAuto {
		return true
	}
	t := c.turn
	if u.voice.Voiced() < realVoice ||
		!t.since.IsZero() && !u.speech.IsZero() && u.speech.Sub(t.since) >= continuation {
		return false
	}
	asked := t.who.now()
	if asked.Status != speaker.Identified {
		return true
	}
	if !u.who.ready() {
		// Not compared yet: go on listening. Only of what has ended and is too
		// short to compare nothing more will be known.
		return !u.ended.IsZero() && u.voice.Voiced() < earlyVoice
	}
	is := u.who.now()
	return is.Status == speaker.Identified && is.Member.ID == asked.Member.ID
}

// bargeIn ends the turn because u talks over it. If u follows so closely that
// it is the same question going on, the next answer is to both.
func (c *conversation) bargeIn(u *utterance) {
	t := c.turn
	if t == nil {
		return
	}
	if c.cfg.ConfirmSilence > 0 && u != nil && t.kind == turnAnswer && !t.since.IsZero() && !u.speech.IsZero() &&
		u.speech.Sub(t.since) < continuation {
		c.carry = &carried{u: u, said: t.heard, who: t.who}
		t.end(outcomeInterrupted, true) // the model sees it as part of the next
	}
	c.interrupt()
}

// partly reports whether id heard only the start of u.
func partly(u *utterance, id *identification) bool {
	return id != nil && id.speech+resendAfter < u.voice.Voiced()
}

// limit takes from who what a partly compared utterance does not allow.
func (t *turn) limit(who person) person {
	who.part = t.part
	return who
}

// stale reports whether an answer made for assumed must not be given to now.
// One made for a member of the family holds their name and what is remembered
// about them, and goes to nobody who is not confirmed to be them.
func stale(assumed, now person) bool {
	if assumed.Status != speaker.Identified {
		return false // nothing personal was used
	}
	if own := assumed.recalls(); own != uuid.Nil && now.recalls() != own {
		return true // their memory was used
	}
	return now.Status != speaker.Identified || now.Member.ID != assumed.Member.ID ||
		assumed.Adult() && !now.Adult()
}

// warm opens the connection to the model before it is needed.
func (c *conversation) warm() {
	if c.cfg.SpeculateSilence == 0 {
		return
	}
	c.run(func() {
		p, err := c.loader.get(c.ctx)
		if err != nil {
			return
		}
		if w, ok := p.LLM.Provider.(llm.Warmer); ok {
			ctx, cancel := context.WithTimeout(c.ctx, c.cfg.ReplyTimeout)
			defer cancel()
			w.Warm(ctx)
		}
	})
}
