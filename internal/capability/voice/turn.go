package voice

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/text"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
)

// turnKind says what a turn is for.
type turnKind int

const (
	turnAnswer   turnKind = iota // to an utterance
	turnGreeting                 // the agent speaks first
	turnTrouble                  // the utterance could not be recognised
	turnWake                     // to a wake word; not a turn of the conversation
)

// The outcomes of turns, as metric labels.
const (
	outcomeCompleted   = "completed"
	outcomeInterrupted = "interrupted"
	outcomeDeclined    = "declined"
	outcomeBlocked     = "blocked"
	outcomeIgnored     = "ignored" // the device does not answer this speaker
	outcomeFailed      = "failed"
)

// turn is one answer. The loop creates it, may stop it, and settles it in the
// end; everything in between happens in run.
type turn struct {
	c      *conversation
	kind   turnKind
	ctx    context.Context
	cancel context.CancelFunc
	out    *output
	line   *line // a session of the synthesiser opened in advance, or nil
	voice  replyVoice

	id    uuid.UUID // of the user's message, which orders it before the answer
	at    time.Time
	heard string
	who   *identification
	since time.Time // the end of speech; written under mu by the loop

	record string  // of the user's words; differs from heard when a question went on
	whole  []int16 // the utterance, if who was found in a part of it
	// admitted: the lock let the turn through. guest: a soft one did, as
	// somebody unknown.
	admitted, guest bool
	// long is all of an utterance that is longer than one comparison hears;
	// fits is the member whose voice all of it was found to be.
	long    []int16
	checked sync.Once
	fits    uuid.UUID
	// asGuest: made ahead for somebody unknown, whoever turns out to speak.
	asGuest bool
	part    bool            // see person; set before the turn starts
	heardBy *identification // who spoke, for the records

	// A turn made ahead of the end of speech is held until it is confirmed.
	gate    chan struct{} // closed on confirmation; nil for other turns
	assumed *person       // who it took the speaker to be

	mu       sync.Mutex
	held     bool
	marks    map[string]time.Time // of stages reached while held
	waited   string               // what the first sound had to wait for
	used     *profile             // see profile
	latency  map[string]int64
	sounded  bool // a first frame has left
	unvoiced bool // no voice was detected, so the end of speech is not known
	unheard  int  // characters synthesised while held
	wasted   bool // and thrown away
	emotion  string
	tools    []Entry
	outcome  string
	forget   bool // the model must not see this turn again
}

func (c *conversation) newTurn(kind turnKind, heard string, since time.Time, who *identification) *turn {
	t := &turn{
		c: c, kind: kind, heard: heard, record: heard, since: since, who: who, heardBy: who, line: c.line,
		id: store.NewID(), at: time.Now().UTC().Truncate(time.Microsecond),
		latency: map[string]int64{}, outcome: outcomeCompleted,
		voice: replyVoice{due: make(chan struct{}), gave: make(chan struct{})},
	}
	c.line = nil
	t.ctx, t.cancel = context.WithCancel(c.ctx)
	t.out = newOutput(t.ctx, c.s, c.media.Down, c.cfg.PlayoutLead, func() {
		t.firstSound(time.Now())
		c.post(func() { c.onSpeaking(t) })
	})
	return t
}

// stage records the time of a stage, once.
func (t *turn) stage(name string, at time.Time) {
	t.mu.Lock()
	since, held := t.since, t.held
	if held {
		if _, ok := t.marks[name]; !ok {
			t.marks[name] = at
		}
	}
	t.mu.Unlock()
	if !held && !since.IsZero() {
		t.measure(name, at.Sub(since))
	}
}

// hold keeps everything of the turn back until confirm, and has it take the
// speaker to be who is assumed.
func (t *turn) hold(assumed person) {
	t.held, t.marks, t.assumed = true, map[string]time.Time{}, &assumed
	t.gate = make(chan struct{})
	t.out.hold()
}

// begin sets the moment from which the child waits.
func (t *turn) begin(since time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.since = since
}

// confirm lets a held turn out.
func (t *turn) confirm() {
	t.mu.Lock()
	t.held = false
	marks := t.marks
	t.mu.Unlock()
	for name, at := range marks {
		t.stage(name, at)
	}
	close(t.gate)
	t.out.release()
}

// confirmed waits until the turn may have effects. It reports false if the turn
// ended first.
func (t *turn) confirmed(ctx context.Context) bool {
	if t.gate == nil {
		return true
	}
	select {
	case <-t.gate:
		return true
	case <-ctx.Done():
		return false
	}
}

// waitedFor notes that the first sound had to wait, so that such turns are
// counted apart.
func (t *turn) waitedFor(what string) {
	if t.out.playing() {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.waited = what
}

// firstSound is called, with the output locked, right before the first frame.
func (t *turn) firstSound(now time.Time) {
	t.stage(stageFirstFrame, now)
	p := t.known()
	t.mu.Lock()
	defer t.mu.Unlock()
	t.sounded = true
	if t.kind != turnAnswer || t.since.IsZero() || p == nil {
		return
	}
	if t.unvoiced {
		// The end of speech was not seen: the time would be too short.
		t.c.metrics.missing.WithLabelValues("no_voice", "").Inc()
		return
	}
	waited := t.waited
	if waited == "" {
		waited = "none"
	}
	t.c.metrics.firstSound.WithLabelValues(p.ASR.Name, p.LLM.Name, p.TTS.Name, waited).Observe(max(now.Sub(t.since), 0).Seconds())
}

func (t *turn) measure(name string, d time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, ok := t.latency[name]; !ok {
		t.latency[name] = max(d.Milliseconds(), 0)
		t.c.metrics.stage(name, d)
	}
}

func (t *turn) end(outcome string, forget bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.outcome, t.forget = outcome, t.forget || forget
}

// profile returns the settings, which stay the same for the whole turn even if
// newer ones are loaded meanwhile.
func (t *turn) profile(ctx context.Context) (*profile, error) {
	if p := t.known(); p != nil {
		return p, nil
	}
	p, err := t.c.loader.get(ctx)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.used == nil {
		t.used = p
	}
	return t.used, nil
}

// known returns the profile if it is there already.
func (t *turn) known() *profile {
	p := t.c.loader.peek()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.used == nil {
		t.used = p
	}
	return t.used
}

// language of what the platform says, also when there are no settings.
func (t *turn) language() string {
	if p := t.known(); p != nil {
		return p.Language
	}
	return t.c.s.Language()
}

// run produces the answer and returns when the last frame is sent.
func (t *turn) run() {
	c := t.c
	defer c.post(func() { c.onTurnDone(t) })
	defer t.cancel()
	defer t.line.release(c)

	var workers sync.WaitGroup
	start := func(f func()) { workers.Go(func() { c.guard(f) }) }
	start(func() { t.out.play(t.ctx) })
	hurried, done := context.WithCancel(t.ctx)
	start(func() { t.hurry(hurried) })
	start(func() {
		defer done()
		if err := t.synthesiser().synthesise(t.ctx); err != nil && t.ctx.Err() == nil {
			t.end(outcomeFailed, false)
			name := ""
			if p := t.known(); p != nil {
				name = p.TTS.Name
			}
			c.metrics.failure("tts", name, err)
			c.log.Warn("speech synthesis failed", "provider", name, "error", err)
		}
	})

	var err error
	c.guard(func() {
		err = errors.New("voice: the turn panicked")
		err = t.speak()
	})
	if err != nil && t.ctx.Err() == nil {
		t.end(outcomeFailed, false)
		c.log.Warn("the turn failed", "error", err)
		t.say(phraseTrouble)
	}
	t.out.finish()
	workers.Wait()
}

func (t *turn) speak() error {
	switch t.kind {
	case turnGreeting:
		p, err := t.profile(t.ctx)
		if err != nil {
			return err
		}
		var sp text.Splitter
		var cl text.Cleaner
		t.voice.speaks()
		for _, s := range append(sp.Write(p.Greeting), sp.Flush()...) {
			t.out.say(cl.Clean(s), false)
		}
		t.feel(p.Greeting)
		return nil
	case turnTrouble:
		t.end(outcomeFailed, true)
		t.say(phraseTrouble)
		return nil
	case turnWake:
		return t.acknowledge()
	}
	return t.answer()
}

// acknowledge answers a wake word with the character's greeting, or a short
// phrase in the language of the conversation. It asks no model.
func (t *turn) acknowledge() error {
	p, err := t.profile(t.ctx)
	if err != nil {
		return err
	}
	if p.QuietOnWake {
		return nil
	}
	greeting := p.Greeting
	if !text.Speakable(greeting) {
		greeting = phraseAwake.say(p.Language)
	}
	var sp text.Splitter
	var cl text.Cleaner
	t.voice.speaks()
	t.feel(greeting)
	for _, s := range append(sp.Write(greeting), sp.Flush()...) {
		t.out.say(cl.Clean(s), true)
	}
	return nil
}

// say speaks one of the platform's own sentences.
func (t *turn) say(p phrase) {
	if p != phraseTrouble {
		t.express(text.Neutral)
	} else {
		t.express("confused")
	}
	t.voice.noAnswer()
	t.out.say(p.say(t.language()), true)
}

// feel shows the mood of a text, or a neutral face. Only the first call counts.
func (t *turn) feel(s string) {
	name, ok := text.Emotion(s)
	if !ok {
		name = text.Neutral
	}
	t.mu.Lock()
	set := t.emotion != ""
	t.mu.Unlock()
	if !set {
		t.express(name)
	}
}

func (t *turn) express(name string) {
	t.mu.Lock()
	t.emotion = name
	t.mu.Unlock()
	t.out.send(core.Emotion{Name: name, Text: text.Emoji(name)})
}

func (t *turn) synthesiser() *synthesiser {
	c := t.c
	return &synthesiser{
		o: t.out, timeout: c.cfg.ReplyTimeout, voice: &t.voice,
		open: func(ctx context.Context) (*spoken, error) {
			p, err := t.profile(ctx)
			if err != nil {
				return nil, err
			}
			p = t.speaking(p)
			l := t.line
			t.line = nil
			if s := l.take(ctx, p.VoiceKey); s != nil {
				return s, nil
			}
			l.release(c)
			return c.openTTS(ctx, p, t.out.media.SampleRate)
		},
		cached: func(s string) []int16 {
			p := t.known()
			if p == nil {
				return nil
			}
			return c.phrases.get(phraseKey{voice: t.speaking(p).VoiceKey, rate: t.out.media.SampleRate, text: s})
		},
		kept: func() {
			if p := t.known(); p != nil && t.speaking(p).Cloned {
				t.voice.claim()
			}
		},
		keep: func(by *spoken, s string, pcm []int16) {
			c.phrases.put(phraseKey{voice: by.key, rate: t.out.media.SampleRate, text: s}, pcm, c.keptFor(by))
		},
		used: func(n int) {
			t.synthesised(n)
			if p := t.known(); p != nil {
				c.recorder.use(p.Zone, Usage{SynthesizedCharacters: int64(n), Platform: p.TTS.Platform})
			}
		},
		first: func() {
			t.stage(stageFirstAudio, time.Now())
			if p := t.known(); p != nil && t.speaking(p).Cloned {
				c.broken.worked(p.VoiceKey)
			}
		},
		sorry:    func() string { return phraseTrouble.say(t.language()) },
		fallback: t.fallBack,
	}
}

// synthesised counts what was made while the answer was held: it is wasted if
// the answer is thrown away, before or after this.
func (t *turn) synthesised(n int) {
	thrown := t.out.thrownAway()
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case t.wasted || thrown:
		t.c.metrics.wasted.Add(float64(n))
	case t.held:
		t.unheard += n
	}
}

// throwAway ends a held turn that will not be let out.
func (t *turn) throwAway() {
	t.out.stop()
	t.cancel()
	t.mu.Lock()
	defer t.mu.Unlock()
	t.wasted = true
	t.c.metrics.wasted.Add(float64(t.unheard))
	t.unheard = 0
}

// settle records what became of the turn. The loop calls it once, after the
// output has ended.
func (t *turn) settle(interrupted bool) {
	c := t.c
	all, model := t.out.spoken()
	p := t.known()
	t.mu.Lock()
	defer t.mu.Unlock()
	if interrupted {
		t.outcome = outcomeInterrupted
	}
	c.metrics.turns.WithLabelValues(t.outcome).Inc()
	if t.kind == turnAnswer && !t.sounded {
		c.metrics.missing.WithLabelValues("no_sound", t.outcome).Inc()
	}
	c.log.Debug("turn ended", "outcome", t.outcome, "latency_ms", t.latency)
	if p == nil || t.kind == turnWake {
		return // there is no agent to remember it, or nothing to remember
	}
	// What a strict lock ignored is not kept: neither what was said nor what
	// the toy said to it. A turn that ended before the lock was asked is kept
	// only if the voice is known to pass.
	if p.lock == speaker.LockStrict && t.kind == turnAnswer && !t.admitted &&
		(t.outcome == outcomeIgnored || !t.heardBy.passesLock()) {
		return
	}
	who := t.heardBy.now()
	if t.guest {
		who = person{Result: speaker.Result{Status: speaker.Unknown}}
	}
	// Whose memory it is: only of somebody surely heard, in all they said.
	owner := t.limit(who).recalls()
	if t.long != nil && t.fits != owner {
		owner = uuid.Nil
	}
	said := who
	// Somebody deleted since they were heard: their words go to the store as
	// theirs, which keeps them under nobody and out of every memory, and are
	// not remembered here.
	if !t.guest && who.Status != speaker.Identified && t.heardBy.ready() &&
		t.heardBy.result.Status == speaker.Identified {
		said = person{Result: t.heardBy.result}
		said.Reused, owner, t.forget = false, uuid.Nil, true
	}
	member, revision := uuid.Nil, 0
	var name string
	if said.Status == speaker.Identified && !said.Reused {
		member, revision, name = said.Member.ID, said.Member.Revision, said.Member.Name
	}
	var entries []Entry
	if t.record != "" {
		entries = append(entries, Entry{ID: t.id, At: t.at, Role: chatmessage.RoleUser, Text: t.record,
			Member: member, MemberName: name, Revision: revision, Sure: owner != uuid.Nil})
	}
	if all != "" || t.heard != "" {
		entries = append(entries, t.tools...)
	}
	if all != "" && t.kind != turnTrouble {
		entries = append(entries, Entry{
			ID: store.NewID(), At: time.Now().UTC().Truncate(time.Microsecond),
			Role: chatmessage.RoleAssistant, Text: all, Emotion: t.emotion,
		})
	}
	if len(entries) > 0 {
		entries[len(entries)-1].Latency = maps.Clone(t.latency)
	}
	c.recorder.turn(p.history.chat, entries)
	if !t.forget {
		p.history.add(Exchange{User: t.heard, Assistant: model, Member: member, Owner: owner, Revision: revision})
		c.summarise(p)
	}
}

// identification is the search for who said an utterance. A nil one means that
// nobody looks.
type identification struct {
	done   chan struct{}
	result speaker.Result // valid when done is closed
	speech time.Duration
	// Owned by the loop: when the utterance ended, as far as known.
	end time.Time
	// running: a member was speaking a moment before, see reuseWindow.
	running bool
	// whole: all of the utterance was compared.
	whole bool
	// revision is that of the family that was compared with.
	revision uint64
	loader   *loader
	// down: the service is failing, so nothing waits for this result.
	down bool
}

// current checks what was found against the family as it is now: a comparison
// may have run while a member or a voiceprint was deleted.
func (id *identification) current(r speaker.Result) speaker.Result {
	p := id.loader.peek()
	if p == nil {
		return r
	}
	if r.Status == speaker.Identified {
		i := slices.IndexFunc(p.family, func(m speaker.Member) bool { return m.ID == r.Member.ID })
		if i < 0 || p.family[i].Revision != r.Member.Revision {
			return speaker.Result{Status: speaker.Unavailable}
		}
		r.Member = p.family[i]
		return r
	}
	if r.Family && p.revision != id.revision {
		return speaker.Result{Status: speaker.Unavailable}
	}
	return r
}

// reuseWindow is how long after a member has spoken a word too short to compare
// still passes a strict lock.
const reuseWindow = 15 * time.Second

const (
	// compareWindow is the most audio that one comparison sends, the end of
	// what was said: about five seconds of speech. Whoever finished is compared.
	compareWindow = 6 * time.Second
	// compareTail is the silence kept after the last voice.
	compareTail = 200 * time.Millisecond
	// resendAfter is how much more speech is worth comparing again.
	resendAfter = 150 * time.Millisecond
)

// compared is the part of an utterance that is sent to be compared, of audio
// that ends in silence of the given length.
func compared(pcm []int16, silence time.Duration) []int16 {
	samples := func(d time.Duration) int { return int(d.Milliseconds()) * asr.SampleRate / 1000 }
	if cut := samples(silence - compareTail); cut > 0 && cut < len(pcm) {
		pcm = pcm[:len(pcm)-cut]
	}
	if extra := len(pcm) - samples(compareWindow); extra > 0 {
		pcm = pcm[extra:]
	}
	return pcm
}

// maxWindows bounds the comparisons that check all of a long utterance.
const maxWindows = 5

// whole is what was said in an utterance, if that is more than one comparison
// hears, and nil otherwise.
func whole(pcm []int16, silence time.Duration) []int16 {
	samples := func(d time.Duration) int { return int(d.Milliseconds()) * asr.SampleRate / 1000 }
	if cut := samples(silence - compareTail); cut > 0 && cut < len(pcm) {
		pcm = pcm[:len(pcm)-cut]
	}
	if len(pcm) <= samples(compareWindow) {
		return nil
	}
	return pcm
}

// windows cuts audio into consecutive pieces of at most compareWindow each, or
// longer ones if there would be more than maxWindows of those.
func windows(pcm []int16) [][]int16 {
	window := int(compareWindow.Seconds()) * asr.SampleRate
	n := min((len(pcm)+window-1)/window, maxWindows)
	return slices.Collect(slices.Chunk(pcm, (len(pcm)+n-1)/n))
}

// wholly takes the certainty from who unless every part of a long utterance
// is their voice: whoever finished it, somebody else may have said the rest.
// Then they count as a child, and nothing of a member's memory is used.
func (t *turn) wholly(ctx context.Context, who person) person {
	if t.long == nil || who.Status != speaker.Identified || !who.Sure {
		return who
	}
	t.checked.Do(func() {
		if t.c.allOf(ctx, t.long, who.Member.ID, t.known()) {
			t.mu.Lock()
			defer t.mu.Unlock()
			t.fits = who.Member.ID
		}
	})
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.fits != who.Member.ID {
		who.Sure = false
	}
	return who
}

// allOf reports whether every window of pcm is the member's voice.
func (c *conversation) allOf(ctx context.Context, pcm []int16, member uuid.UUID, p *profile) bool {
	if p == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, c.cfg.SpeakerTimeout)
	defer cancel()
	// Not the conversation's recognizer: these are not who spoke last.
	r := speaker.NewRecognizer(c.d.Embedder, c.d.SpeakerOptions)
	parts := windows(pcm)
	fit := make([]bool, len(parts))
	var wg sync.WaitGroup
	for i, part := range parts {
		wg.Go(func() {
			c.guard(func() {
				length := time.Duration(len(part)) * time.Second / asr.SampleRate
				res, err := r.Identify(ctx, speaker.Audio{PCM: part, SampleRate: asr.SampleRate}, length, p.family)
				if err != nil && c.ctx.Err() == nil {
					c.metrics.failure("speaker", "", err)
				}
				fit[i] = err == nil && res.Status == speaker.Identified && res.Member.ID == member
			})
		})
	}
	wg.Wait()
	return !slices.Contains(fit, false)
}

// identify starts the search.
func (c *conversation) identify(u *utterance) *identification {
	p := c.loader.peek()
	if p == nil || c.speakers == nil {
		return nil
	}
	// What was heard of a family that has changed since counts for nothing.
	if p.revision != c.revision {
		c.speakers.Forget()
		c.compared, c.revision = nil, p.revision
	}
	if len(p.family) == 0 {
		return nil
	}
	id := &identification{done: make(chan struct{}), speech: u.voice.Voiced(), end: u.voiceEnd,
		revision: p.revision, loader: c.loader}
	// Asked now, by the loop: was the last voice that could be compared that of
	// a member, a moment before this utterance?
	last := c.compared
	// Speech that the detector did not see has no time of its own: it cannot be
	// told to have followed anybody.
	id.running = !u.speech.IsZero() && c.comparing == 0 && last != nil && last.result.Status == speaker.Identified &&
		u.speech.Sub(last.end) <= reuseWindow
	pcm := compared(u.audio, u.voice.Silence())
	members := p.family
	compare := func() {
		defer close(id.done)
		id.result = speaker.Result{Status: speaker.Unavailable}
		ctx, cancel := context.WithTimeout(c.ctx, c.cfg.ReplyTimeout)
		defer cancel()
		res, err := c.speakers.Identify(ctx, speaker.Audio{PCM: pcm, SampleRate: asr.SampleRate}, id.speech, members)
		if err != nil && c.ctx.Err() == nil {
			c.metrics.failure("speaker", "", err)
			c.log.Warn("speaker recognition failed", "error", err)
		}
		id.result = res
	}
	// Too little to compare: the answer is there at once, and every time.
	if id.speech < cmp.Or(c.d.SpeakerOptions.MinSpeech, time.Second) {
		compare()
		return id
	}
	// Under a lock turns wait for the result, so a failing service is
	// remembered.
	if p.lock != speaker.LockOff {
		tenant := c.s.Device().TenantID
		send, probe := c.failing.ask(tenant)
		id.down = probe || !send
		if !send {
			id.result = speaker.Result{Status: speaker.Unavailable}
			close(id.done)
			return id
		}
		compare = c.watched(tenant, probe, id, compare)
	}
	c.comparing++
	c.run(func() {
		compare()
		c.post(func() {
			c.comparing--
			// An earlier utterance may finish comparing after a later one.
			if r := id.result; !r.Reused && r.Status != speaker.Unavailable &&
				(c.compared == nil || !id.end.Before(c.compared.end)) {
				c.compared = id
			}
		})
	})
	return id
}

// watched tells the breaker how a comparison went. One that takes longer than a
// locked device waits has failed as soon as that time is over.
func (c *conversation) watched(tenant uuid.UUID, probe bool, id *identification, compare func()) func() {
	return func() {
		slow := time.AfterFunc(lockDecision, func() { c.failing.report(tenant, false) })
		compare()
		if probe {
			c.failing.probedBy(tenant)
		}
		if slow.Stop() && c.ctx.Err() == nil {
			c.failing.report(tenant, id.result.Status != speaker.Unavailable)
		}
	}
}

// person is who is speaking, as far as it is known.
type person struct {
	speaker.Result
	// part: only the start of the utterance was compared, so somebody else may
	// have finished it.
	part bool
}

// Adult hides the method of the Result, which knows nothing of parts.
func (p person) Adult() bool { return !p.part && p.Result.Adult() }

// recalls returns whose memory may be used and added to: of a member whose
// voice was surely recognised, and not of an adult who may not have finished
// speaking.
func (p person) recalls() uuid.UUID {
	if p.Status != speaker.Identified || p.Reused || !p.Sure || p.part && p.Result.Adult() {
		return uuid.Nil
	}
	return p.Member.ID
}

var nobody = person{Result: speaker.Result{Status: speaker.Unavailable}}

// ready reports whether the voice has been compared.
func (id *identification) ready() bool {
	if id == nil {
		return false
	}
	select {
	case <-id.done:
		return true
	default:
		return false
	}
}

// now returns what is known without waiting. While the voice is being compared
// that is nobody: who spoke before may not be who speaks now.
func (id *identification) now() person {
	if !id.ready() {
		return nobody
	}
	return person{Result: id.current(id.result)}
}

// lockDecision is how long after the end of speech a locked device waits to
// find out who spoke: what it then says still starts within the second.
// lockGrace is what a comparison gets that could not start earlier.
const (
	lockDecision = 600 * time.Millisecond
	lockGrace    = 100 * time.Millisecond
)

// identified waits for the result until the deadline of the turn. Afterwards
// the speaker counts as unavailable, whoever spoke before.
func (t *turn) identified(ctx context.Context) person {
	return t.identifiedBy(ctx, t.at.Add(t.c.cfg.SpeakerTimeout))
}

// admitting is identified for the lock, which waits less.
func (t *turn) admitting(ctx context.Context) person {
	t.mu.Lock()
	from := t.since // the end of speech
	t.mu.Unlock()
	if from.IsZero() {
		from = t.at
	}
	by := from.Add(min(lockDecision, t.c.cfg.SpeakerTimeout))
	if soonest := time.Now().Add(lockGrace); by.Before(soonest) {
		by = soonest
	}
	return t.identifiedBy(ctx, by)
}

func (t *turn) identifiedBy(ctx context.Context, by time.Time) person {
	if t.who == nil {
		return nobody
	}
	select {
	case <-t.who.done:
	default:
		if t.who.down {
			return nobody
		}
		t.waitedFor("speaker")
	}
	late := time.NewTimer(time.Until(by))
	defer late.Stop()
	select {
	case <-t.who.done:
	case <-late.C:
	case <-ctx.Done():
	}
	// A result that is there counts, also when the time is up as well.
	if !t.who.ready() {
		return nobody
	}
	t.stage(stageSpeaker, time.Now())
	return t.who.now()
}

// observe hands the result to the observer, outside of the turn.
func (c *conversation) observe(id *identification) {
	if id == nil || c.d.Observer == nil {
		return
	}
	whole := id.whole
	c.run(func() {
		<-id.done
		r := id.result
		if r.Status != speaker.Identified || r.Reused {
			return
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.ctx), writeTimeout)
		defer cancel()
		c.d.Observer.Observe(ctx, speaker.Observation{
			Device: c.s.Device(), MemberID: r.Member.ID, Model: r.Member.Model,
			Vector: r.Vector, Score: r.Score, Speech: id.speech, Whole: whole,
		})
	})
}

// line is a session of the synthesiser that is opened while the model is still
// thinking, or even before it starts.
type line struct {
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	s      *spoken
	voice  string // the VoiceKey it was opened for
	err    error
	taken  bool // by the turn that owns it
}

func (c *conversation) openTTS(ctx context.Context, p *profile, rate int) (*spoken, error) {
	if p.TTS.Err != nil {
		return nil, p.TTS.Err
	}
	if p.Voice == "" {
		return nil, errNotConfigured
	}
	session, err := p.TTS.Provider.Open(ctx, tts.Options{
		Voice: p.Voice, Cloned: p.Cloned, Language: p.Language, SampleRate: rate, UserID: c.s.Device().DeviceID.String(),
	})
	if err != nil {
		return nil, err
	}
	return &spoken{Session: session, key: p.VoiceKey, cloned: p.Cloned}, nil
}

// prepare opens a line. It is used by the next turn or released by listen, so
// it does not grow old.
func (c *conversation) prepare() {
	if c.line != nil {
		return
	}
	l := &line{done: make(chan struct{})}
	l.ctx, l.cancel = context.WithCancel(c.ctx)
	rate := c.media.Down.SampleRate
	c.run(func() {
		defer close(l.done)
		p, err := c.loader.get(l.ctx)
		if err != nil {
			l.err = err
			return
		}
		p = c.speaking(p)
		l.voice = p.VoiceKey
		l.s, l.err = c.openTTS(l.ctx, p, rate)
	})
	c.line = l
}

// take returns the session, bound to ctx, or nil if there is none for voice.
func (l *line) take(ctx context.Context, voice string) *spoken {
	if l == nil {
		return nil
	}
	context.AfterFunc(ctx, l.cancel)
	<-l.done // ends with ctx
	if l.err != nil || l.voice != voice {
		return nil // opening again gives the error, or works
	}
	l.taken = true
	return l.s
}

// release closes a line that is not used.
func (l *line) release(c *conversation) {
	if l == nil || l.taken {
		return // whoever took it closes it
	}
	l.cancel()
	c.run(func() {
		<-l.done
		if l.s != nil {
			_ = l.s.Close()
		}
	})
}
