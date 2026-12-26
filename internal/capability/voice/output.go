package voice

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/text"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	"github.com/hongheshan-svg/aiiot/internal/core"
)

const (
	// enoughAudio stops handing text to the synthesiser while this much audio
	// waits to be played: more would be paid for and thrown away when the child
	// interrupts. It also bounds the buffer, together with the length of a
	// piece.
	enoughAudio = 10 * time.Second
	// tooMuchAudio is far beyond what one piece can last.
	tooMuchAudio = 3 * time.Minute
	// startupFrames is how many frames the xiaozhi firmware can hold while it
	// prepares to play (kTtsStartupFrames); it drops the others.
	startupFrames = 8
)

var (
	errDiscarded = errors.New("voice: reply discarded")
	errSlow      = errors.New("voice: provider does not answer")
)

// segment is one piece of the reply on its way through the output.
type segment struct {
	text   string
	phrase bool // the platform's words, not the model's
	filler bool // said while the answer is awaited; no part of the reply

	frames   int  // encoded
	sent     int  // handed to the gateway
	complete bool // all of its audio is encoded
	cut      bool // the rest was discarded
}

type packet struct {
	seg  *segment
	data []byte
}

// output speaks one reply. Text goes in with say; synthesise turns it into
// packets and play sends them when they are due. stop, from any goroutine,
// guarantees that nothing more reaches the device.
type output struct {
	s     capability.Session
	media core.AudioParams
	lead  int // frames sent ahead of time

	// opening is called once, right before the first frame.
	opening func()

	mu       sync.Mutex
	pending  []*segment // not yet given to the synthesiser
	owed     []*segment // given to the synthesiser, without audio yet
	packets  []packet   // not yet due
	said     []*segment // reached the device, in order
	texts    int        // pieces since the last discard
	finished bool       // no more text will come
	encoded  bool       // no more packets will come
	stopped  bool
	opened   bool
	// While held nothing reaches the device; deferred is what would have.
	held     bool
	deferred []func()
	epoch    context.Context // ends when the text so far is discarded
	discards context.CancelCauseFunc
	base     context.Context

	anchor time.Time     // when the device began to play the current run
	run    int           // frames sent in it
	clock  time.Duration // media time of the next frame

	feed, wake chan struct{} // for the synthesiser and the player
}

func newOutput(ctx context.Context, s capability.Session, media core.AudioParams, lead time.Duration, opening func()) *output {
	o := &output{
		s: s, media: media, opening: opening, base: ctx,
		lead: min(max(int(lead/media.FrameDuration), 1), startupFrames),
		feed: make(chan struct{}, 1), wake: make(chan struct{}, 1),
	}
	o.epoch, o.discards = context.WithCancelCause(ctx)
	return o
}

// hold keeps everything back until release. It is called before use.
func (o *output) hold() { o.held = true }

// release lets out what was held.
func (o *output) release() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.held = false
	if !o.stopped {
		for _, f := range o.deferred {
			f()
		}
	}
	o.deferred = nil
	signal(o.wake)
}

// thrownAway reports whether the reply was stopped without ever being let out.
func (o *output) thrownAway() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.held && o.stopped
}

// say adds a piece of text.
func (o *output) say(s string, isPhrase bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.stopped || o.finished || !text.Speakable(s) {
		return
	}
	o.pending = append(o.pending, &segment{text: s, phrase: isPhrase})
	o.texts++
	signal(o.feed)
}

// finish says that no more text will come.
func (o *output) finish() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.finished = true
	signal(o.feed)
}

// send passes a control message on unless the reply was stopped.
func (o *output) send(m core.Message) {
	o.mu.Lock()
	defer o.mu.Unlock()
	switch {
	case o.stopped:
	case o.held:
		o.deferred = append(o.deferred, func() { _ = o.s.Send(m) })
	default:
		_ = o.s.Send(m) // a closed session ends the context
	}
}

// discard drops everything that is not playing yet. New text may follow.
func (o *output) discard() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.stopped {
		return
	}
	o.drop()
	o.epoch, o.discards = context.WithCancelCause(o.base)
	o.texts = 0
	signal(o.feed)
	signal(o.wake)
}

// drop is what discard and stop have in common. o.mu is held.
func (o *output) drop() {
	o.discards(errDiscarded)
	o.pending, o.owed, o.packets = nil, nil, nil
	if o.held {
		return // nothing has gone out, and what waits in the gateway is not ours
	}
	// Frames that the gateway had not passed on do not count as sent.
	n := min(o.s.DiscardMedia(), o.run)
	o.run -= n
	for _, seg := range slices.Backward(o.said) {
		back := min(n, seg.sent)
		seg.sent -= back
		n -= back
	}
	for _, seg := range o.said {
		seg.cut = seg.cut || !seg.complete || seg.sent < seg.frames
	}
}

// stop ends the reply at once and reports whether the device had been told to
// play.
func (o *output) stop() (opened bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.stopped {
		o.drop()
		// What is still ahead of time has not been heard yet, and an
		// interrupted device throws it away.
		ahead := 0
		if o.run > 0 {
			ahead = o.run - int(time.Since(o.anchor)/o.media.FrameDuration)
		}
		for _, seg := range slices.Backward(o.said) {
			back := min(max(ahead, 0), seg.sent)
			seg.sent -= back
			ahead -= back
			seg.cut = seg.cut || back > 0
		}
		o.stopped = true
		signal(o.wake)
	}
	return o.opened
}

// playing reports whether the device has been told to play.
func (o *output) playing() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.opened
}

// close ends the output after the last frame.
func (o *output) close() (opened bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.stopped = true
	o.discards(errDiscarded)
	return o.opened
}

// spoken returns what was said aloud: everything, and the model's part of it.
func (o *output) spoken() (all, model string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, seg := range o.said {
		if seg.filler {
			continue
		}
		s := seg.text
		if seg.cut {
			// The full length of a piece is not known before it is synthesised.
			frames := seg.frames
			if !seg.complete {
				frames = max(frames, int(duration(s)/o.media.FrameDuration))
			}
			s = text.Prefix(s, float64(seg.sent)/float64(max(frames, 1)))
		}
		all = text.Join(all, s)
		if !seg.phrase {
			model = text.Join(model, s)
		}
	}
	return all, model
}

// silent reports whether there was nothing to say so far.
func (o *output) silent() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.texts == 0
}

// showing returns the text of the reply so far, for recognising its echo.
func (o *output) showing() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	var all string
	for _, seg := range o.said {
		all = text.Join(all, seg.text)
	}
	return all
}

// play sends the packets in real time, a little ahead. It returns when all are
// sent or the output is stopped.
func (o *output) play(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		wait, done := o.step(time.Now())
		if done {
			return
		}
		var due <-chan time.Time
		if wait > 0 {
			timer.Reset(wait)
			due = timer.C
		}
		select {
		case <-due:
		case <-o.wake:
		case <-ctx.Done():
			return
		}
	}
}

// step sends what is due and returns the time until more is. Zero means that
// nothing is known to come.
func (o *output) step(now time.Time) (wait time.Duration, done bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for {
		if o.stopped {
			return 0, true
		}
		if o.held {
			return 0, false
		}
		if len(o.packets) == 0 {
			return 0, o.encoded
		}
		// After a gap the device has nothing left to play, and a new run starts.
		if o.run == 0 || now.After(o.anchor.Add(time.Duration(o.run)*o.media.FrameDuration)) {
			o.anchor, o.run = now, 0
		}
		if at := o.anchor.Add(time.Duration(o.run-o.lead+1) * o.media.FrameDuration); at.After(now) {
			return at.Sub(now), false
		}
		p := o.packets[0]
		o.packets = o.packets[1:]
		if !o.opened {
			o.opened = true
			if o.opening != nil {
				o.opening()
			}
			_ = o.s.Send(core.MediaOpen{Direction: core.Down})
		}
		if len(o.said) == 0 || o.said[len(o.said)-1] != p.seg {
			o.said = append(o.said, p.seg)
			if !p.seg.filler {
				_ = o.s.Send(core.Transcript{Role: core.RoleAssistant, Text: p.seg.text})
			}
		}
		_ = o.s.Send(core.MediaFrame{Payload: p.data, Timestamp: o.clock})
		p.seg.sent++
		o.run++
		o.clock += o.media.FrameDuration
		signal(o.feed)
	}
}

// show displays a sentence that cannot be spoken.
func (o *output) show(s string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	switch {
	case o.stopped:
	case o.held:
		o.deferred = append(o.deferred, func() { o.showLocked(s) })
	default:
		o.showLocked(s)
	}
}

// showLocked is show with o.mu held.
func (o *output) showLocked(s string) {
	if !o.opened {
		o.opened = true
		if o.opening != nil {
			o.opening()
		}
		_ = o.s.Send(core.MediaOpen{Direction: core.Down})
	}
	_ = o.s.Send(core.Transcript{Role: core.RoleAssistant, Text: s})
}

// push adds encoded audio of a segment, unless it was discarded meanwhile.
func (o *output) push(epoch context.Context, seg *segment, data [][]byte, complete bool) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if epoch.Err() != nil {
		return errDiscarded
	}
	for _, d := range data {
		o.packets = append(o.packets, packet{seg, d})
	}
	seg.frames += len(data)
	seg.complete = seg.complete || complete
	if time.Duration(len(o.packets))*o.media.FrameDuration > tooMuchAudio {
		return &provider.Error{Kind: provider.KindBadResponse, Provider: "tts", Message: "endless audio"}
	}
	signal(o.wake)
	return nil
}

// synthesiser feeds an output.
type synthesiser struct {
	o       *output
	timeout time.Duration
	// open returns a new session of the vendor, bound to ctx.
	open func(ctx context.Context) (*spoken, error)
	// cached returns the kept audio of a phrase in the voice that speaks now,
	// or nil; keep keeps what a session made, under its voice.
	cached func(text string) []int16
	keep   func(s *spoken, text string, pcm []int16)
	// kept, if set, is told that kept audio is about to be played. cached is
	// called with the output locked, this is not.
	kept  func()
	used  func(characters int)
	first func() // the first audio has arrived
	// voice, if set, follows the cloned voice of the reply.
	voice *replyVoice
	// fallback, if set, is asked when the vendor has failed: it reports whether
	// there is another voice to go on with, which open then opens.
	fallback func(err error) bool
	// sorry is what to say when the vendor has failed for good. Its kept audio
	// is played, or else the text is shown.
	sorry func() string
}

// next waits for text. The head of the queue stays there. It returns false when
// there is none and none will come.
func (o *output) next(ctx context.Context) (*segment, context.Context, bool) {
	for {
		o.mu.Lock()
		epoch := o.epoch
		if len(o.pending) > 0 && !o.stopped {
			seg := o.pending[0]
			o.mu.Unlock()
			return seg, epoch, true
		}
		over := o.finished || o.stopped
		o.mu.Unlock()
		if over {
			return nil, nil, false
		}
		select {
		case <-o.feed:
		case <-ctx.Done():
			return nil, nil, false
		}
	}
}

// take removes the head of the queue for the session of the given epoch, once
// there is room for its audio. It returns nil when the session gets no more:
// the text is finished, was discarded, or continues with kept audio.
func (o *output) take(epoch context.Context, cached func(string) []int16) *segment {
	for {
		o.mu.Lock()
		if epoch.Err() != nil {
			o.mu.Unlock()
			return nil
		}
		if len(o.pending) > 0 {
			seg := o.pending[0]
			if cached != nil && seg.phrase && cached(seg.text) != nil {
				o.mu.Unlock()
				return nil
			}
			if o.backlog() < enoughAudio {
				o.pending = o.pending[1:]
				o.owed = append(o.owed, seg)
				o.mu.Unlock()
				return seg
			}
		} else if o.finished {
			o.mu.Unlock()
			return nil
		}
		o.mu.Unlock()
		select {
		case <-o.feed:
		case <-epoch.Done():
			return nil
		}
	}
}

// backlog is how long the text and audio on their way will last. o.mu is held.
func (o *output) backlog() time.Duration {
	d := time.Duration(len(o.packets)) * o.media.FrameDuration
	for _, seg := range o.owed {
		d += duration(seg.text)
	}
	return d
}

// duration estimates how long it takes to say a text.
func duration(s string) time.Duration { return time.Duration(text.Width(s)) * 100 * time.Millisecond }

// received notes that the vendor has got to seg: nothing is owed for it or
// what was before it.
func (o *output) received(seg *segment) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if i := slices.Index(o.owed, seg); i >= 0 {
		o.owed = o.owed[i+1:]
		signal(o.feed)
	}
}

// putBack returns segments without audio to the head of the queue.
func (o *output) putBack(epoch context.Context, segs []*segment) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if epoch.Err() == nil {
		o.pending = append(slices.Clone(segs), o.pending...)
		o.owed = nil
	}
}

// synthesise runs until all text is spoken, the reply is stopped, or the vendor
// has failed for good. Then the text that is left is dropped.
func (y *synthesiser) synthesise(ctx context.Context) error {
	defer func() {
		y.o.mu.Lock()
		y.o.encoded = true
		y.o.mu.Unlock()
		signal(y.o.wake)
	}()
	retried := false
	for {
		seg, epoch, ok := y.o.next(ctx)
		if !ok {
			return ctx.Err()
		}
		if pcm := y.cachedFor(seg); pcm != nil {
			if got := y.o.take(epoch, nil); got != seg {
				continue
			}
			y.o.received(seg)
			if y.kept != nil {
				y.kept()
			}
			if err := y.playKept(epoch, seg, pcm); err != nil && !errors.Is(err, errDiscarded) {
				y.giveUp(epoch)
				return err
			}
			continue
		}
		progress, err := y.speak(epoch)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err == nil || epoch.Err() != nil:
			continue
		case progress:
			retried = false
		}
		// A connection that breaks between two sentences, for example because
		// it was idle, is worth a second try.
		again := !retried && (provider.Retryable(err) || errors.Is(err, errSlow))
		// A voice that does not answer is not waited for twice.
		if errors.Is(err, errLate) || (!again || errors.Is(err, errSlow)) && y.fallback != nil && y.fallback(err) {
			retried = false
			continue
		}
		if !again {
			y.giveUp(epoch)
			return err
		}
		retried = true
	}
}

// giveUp drops the text that is left and apologises without the vendor.
func (y *synthesiser) giveUp(epoch context.Context) {
	y.o.mu.Lock()
	y.o.pending, y.o.finished = nil, true
	y.o.mu.Unlock()
	sorry := y.sorry()
	if y.cached != nil {
		if pcm := y.cached(sorry); pcm != nil && y.playKept(epoch, &segment{text: sorry, phrase: true}, pcm) == nil {
			return
		}
	}
	y.o.show(sorry)
}

func (y *synthesiser) cachedFor(seg *segment) []int16 {
	if !seg.phrase || y.cached == nil {
		return nil
	}
	return y.cached(seg.text)
}

func (y *synthesiser) encoder() (*audio.FrameEncoder, error) {
	return audio.NewFrameEncoder(audio.FrameEncoderConfig{SampleRate: y.o.media.SampleRate, FrameDuration: y.o.media.FrameDuration})
}

func (y *synthesiser) playKept(epoch context.Context, seg *segment, pcm []int16) error {
	enc, err := y.encoder()
	if err != nil {
		return err
	}
	defer enc.Close()
	data, err := enc.Write(pcm)
	if err != nil {
		return err
	}
	tail, err := enc.Flush()
	if err != nil {
		return err
	}
	if y.first != nil {
		y.first()
	}
	return y.o.push(epoch, seg, append(data, tail...), true)
}

// speak runs one session of the vendor, for as much text as it can take. It
// reports whether any audio came. Text that got none is put back on failure.
func (y *synthesiser) speak(epoch context.Context) (progress bool, err error) {
	ctx, cancel := context.WithCancelCause(epoch)
	defer cancel(nil)
	if y.voice != nil {
		y.voice.listen(cancel)
		defer y.voice.listen(nil)
	}
	timeout := y.timeout
	watch := time.AfterFunc(timeout, func() { cancel(errSlow) })
	defer watch.Stop()
	explain := func(err error) error {
		if err != nil && ctx.Err() != nil {
			return context.Cause(ctx)
		}
		return err
	}
	s, err := y.open(ctx)
	if err != nil {
		return false, explain(err)
	}
	if s.cloned && y.voice != nil && y.voice.speaking() {
		timeout = clonedPatience
		watch.Reset(timeout)
	}
	enc, err := y.encoder()
	if err != nil {
		_ = s.Close()
		return false, err
	}
	defer enc.Close()

	// The feeder writes the text. The watch runs while an answer is owed.
	var mu sync.Mutex
	var given []*segment
	heard, closing := 0, false // segments with audio or an end; Finish was called
	armed := true
	expect := func() { // mu is held
		switch {
		case !closing && heard >= len(given):
			watch.Stop()
			armed = false
		case !armed || !s.cloned:
			watch.Reset(timeout)
			armed = true
		}
		// The wait for a cloned voice is not extended by further text.
	}
	mu.Lock()
	expect()
	mu.Unlock()
	var feeder sync.WaitGroup
	feeder.Go(func() {
		for {
			seg := y.o.take(ctx, y.cached)
			if seg == nil {
				break
			}
			mu.Lock()
			given = append(given, seg)
			if s.cloned && y.voice != nil {
				y.voice.gaveText()
			}
			expect()
			mu.Unlock()
			if err := s.Write(seg.text); err != nil {
				return // Recv reports the reason
			}
		}
		mu.Lock()
		closing = true
		expect()
		mu.Unlock()
		_ = s.Finish()
	})
	defer func() {
		cancel(nil)
		_ = s.Close()
		feeder.Wait()
		y.used(s.Usage().Characters)
		if err != nil {
			mu.Lock()
			y.o.putBack(epoch, given[min(heard, len(given)):])
			mu.Unlock()
		}
	}()

	var current *segment
	var pcm []int16 // of a phrase, to keep
	end := func() error {
		if current == nil {
			return nil
		}
		tail, err := enc.Flush()
		if err != nil {
			return err
		}
		if err := y.o.push(epoch, current, tail, true); err != nil {
			return err
		}
		if current.phrase && y.keep != nil {
			y.keep(s, current.text, pcm)
		}
		current, pcm = nil, nil
		return nil
	}
	for {
		ev, err := s.Recv()
		if errors.Is(err, io.EOF) {
			if !progress && errors.Is(context.Cause(ctx), errLate) {
				return false, errLate
			}
			return progress, end()
		}
		if err != nil {
			// What came of the current piece is played as far as it goes.
			mu.Lock()
			audible := current != nil && heard > 0 && given[heard-1] == current
			mu.Unlock()
			if audible {
				tail, _ := enc.Flush()
				_ = y.o.push(epoch, current, tail, true)
			}
			return progress, explain(err)
		}
		switch ev.Type {
		case tts.Segment:
			if err := end(); err != nil {
				return progress, err
			}
			mu.Lock()
			if ev.Index < 0 || ev.Index >= len(given) {
				mu.Unlock()
				return progress, &provider.Error{Kind: provider.KindBadResponse, Provider: "tts", Message: "unknown segment"}
			}
			current = given[ev.Index]
			heard = ev.Index // those before had nothing to say, if no audio came
			armed = false
			expect()
			mu.Unlock()
		case tts.Audio:
			if current == nil || len(ev.PCM) == 0 {
				continue
			}
			if !progress {
				if s.cloned && y.voice != nil {
					if !y.voice.claim() {
						continue // too late: the default voice says it
					}
					mu.Lock()
					timeout = clonedPatience
					mu.Unlock()
				}
				if y.first != nil {
					y.first()
				}
			}
			progress = true
			mu.Lock()
			armed = false
			heard = max(heard, slices.Index(given, current)+1)
			expect()
			mu.Unlock()
			y.o.received(current)
			data, err := enc.Write(ev.PCM)
			if err != nil {
				return progress, err
			}
			if current.phrase && y.keep != nil {
				pcm = append(pcm, ev.PCM...)
			}
			if err := y.o.push(epoch, current, data, false); err != nil {
				return progress, err
			}
		}
	}
}

// readAll returns the audio of a session, or nil if it fails.
func readAll(s tts.Session) []int16 {
	var pcm []int16
	for {
		ev, err := s.Recv()
		if errors.Is(err, io.EOF) {
			return pcm
		}
		if err != nil {
			return nil
		}
		pcm = append(pcm, ev.PCM...)
	}
}
