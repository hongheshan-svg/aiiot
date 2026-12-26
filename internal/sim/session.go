package sim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/audio/opus"
)

const (
	uplinkRate      = 16000
	uplinkFrame     = 60 * time.Millisecond // OPUS_FRAME_DURATION_MS
	maxPlaybackWait = 30 * time.Second
)

// ErrRebootRequested is returned after a system/reboot command.
var ErrRebootRequested = errors.New("sim: server asked the device to reboot")

// ErrConnectionClosed is wrapped when the server ends the audio channel.
var ErrConnectionClosed = errors.New("sim: connection closed")

// TurnResult records one turn of a conversation.
type TurnResult struct {
	Turn       int      `json:"turn"`
	STT        []string `json:"stt,omitempty"`
	Emotions   []string `json:"emotions,omitempty"`
	Sentences  []string `json:"sentences,omitempty"`
	TTSStarted bool     `json:"tts_started"`
	TTSStopped bool     `json:"tts_stopped"`
	Aborted    bool     `json:"aborted"`

	SentFrames int `json:"sent_frames"` // including trailing silence
	SentBytes  int `json:"sent_bytes"`
	RecvFrames int `json:"recv_frames"` // accepted and decoded
	RecvBytes  int `json:"recv_bytes"`
	// DroppedFrames arrived outside tts start..stop, after abort, or with a
	// broken header: a real device never plays them.
	DroppedFrames int `json:"dropped_frames"`
	DecodeErrors  int `json:"decode_errors"`
	// OddDurationFrames do not last the frame_duration of the server hello.
	OddDurationFrames int `json:"odd_duration_frames"`
	FramesAfterAbort  int `json:"frames_after_abort"`
	LateFrames        int `json:"late_frames"` // after abort plus the grace period

	// Latencies from the end of speech, in milliseconds.
	STTMS        *float64 `json:"stt_ms,omitempty"`
	TTSStartMS   *float64 `json:"tts_start_ms,omitempty"`
	FirstAudioMS *float64 `json:"first_audio_ms,omitempty"`

	Audio []int16 `json:"-"` // decoded reply at the server sample rate
}

type turnState struct {
	TurnResult
	speechEnd  time.Time // zero until the last speech frame is sent
	ttsStartAt time.Time
	abortAt    time.Time
}

func (t *turnState) latency(now time.Time) *float64 {
	if t.speechEnd.IsZero() {
		return nil
	}
	v := millis(now.Sub(t.speechEnd))
	return &v
}

type received struct {
	in  Inbound
	at  time.Time
	err error
}

// Session is one open audio channel. It is not safe for concurrent use; all
// server messages are processed inside Turn and Wait.
type Session struct {
	d     *Device
	ch    Channel
	hello ServerHello

	cancel context.CancelFunc
	inbox  chan received
	enc    *audio.FrameEncoder
	dec    *opus.Decoder
	pcm    []int16

	listening   bool
	mode        ListenMode
	speaking    bool // between tts start and tts stop or abort
	turn        *turnState
	turns       int
	playbackEnd time.Time
	failure     error
	closed      bool

	// HelloMS is the time from dialling to the server hello.
	HelloMS float64
}

// Connect opens the audio channel using the settings of the last Boot.
func (d *Device) Connect(ctx context.Context) (*Session, error) {
	p := DialParams{
		URL:      d.websocket.String("url"),
		Token:    d.websocket.String("token"),
		Version:  d.websocket.Int("version"),
		Identity: d.cfg.Identity,
		Features: d.features(),
		Audio: AudioParams{Format: "opus", SampleRate: uplinkRate, Channels: 1,
			FrameDuration: int(uplinkFrame / time.Millisecond)},
		HelloTimeout: d.cfg.Timeouts.Hello,
	}
	if d.cfg.WebSocketURL != "" {
		p.URL = d.cfg.WebSocketURL
	}
	if d.cfg.Token != "" {
		p.Token = d.cfg.Token
	}
	if d.cfg.ProtocolVersion != 0 {
		p.Version = d.cfg.ProtocolVersion
	}
	if p.Version == 0 {
		p.Version = 1
	}
	d.logf("connecting to %s (framing version %d)", p.URL, p.Version)
	start := time.Now()
	ch, err := d.transport.Dial(ctx, p)
	if err != nil {
		return nil, err
	}
	s := &Session{d: d, ch: ch, hello: ch.ServerHello(), inbox: make(chan received, 1024),
		HelloMS: millis(time.Since(start))}
	d.emit(Event{Dir: DirSend, Type: "hello", Size: len(ch.ClientHello()), Message: ch.ClientHello()})
	latency := s.HelloMS
	d.emit(Event{Dir: DirRecv, Type: "hello", Size: len(s.hello.Raw), Message: s.hello.Raw, LatencyMS: &latency})
	d.logf("server hello: session %q, downlink %d Hz, %d ms frames", s.hello.SessionID, s.hello.SampleRate, s.hello.FrameDuration)

	s.enc, err = audio.NewFrameEncoder(audio.FrameEncoderConfig{SampleRate: uplinkRate, FrameDuration: uplinkFrame})
	if err == nil {
		s.dec, err = opus.NewDecoder(s.hello.SampleRate, 1)
	}
	if err != nil {
		if s.enc != nil {
			_ = s.enc.Close()
		}
		_ = ch.Close()
		return nil, fmt.Errorf("sim: audio setup: %w", err)
	}
	s.pcm = make([]int16, s.hello.SampleRate*3/25) // 120 ms

	// The reader outlives ctx so that Close can finish the close handshake.
	readCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.cancel = cancel
	go func() {
		for {
			in, err := ch.Recv(readCtx)
			select {
			case s.inbox <- received{in, time.Now(), err}:
			case <-readCtx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
	return s, nil
}

// ServerHello returns the negotiated parameters.
func (s *Session) ServerHello() ServerHello { return s.hello }

// Close closes the audio channel.
func (s *Session) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	err := s.ch.Close()
	s.cancel()
	_ = s.enc.Close()
	_ = s.dec.Close()
	s.d.emit(Event{Dir: DirSend, Type: "close"})
	return err
}

// waitUntil processes server messages until cond holds (true) or the deadline
// passes (false). A nil cond waits for the deadline.
func (s *Session) waitUntil(ctx context.Context, deadline time.Time, cond func() bool) (bool, error) {
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	for {
		if cond != nil && cond() {
			return true, nil
		}
		if s.failure != nil {
			return false, s.failure
		}
		// Messages already queued are processed before an expired deadline.
		select {
		case r := <-s.inbox:
			s.handle(ctx, r)
			continue
		default:
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case r := <-s.inbox:
			s.handle(ctx, r)
		case <-timer.C:
			return cond != nil && cond(), nil
		}
		if !time.Now().Before(deadline) {
			return cond != nil && cond(), s.failure
		}
	}
}

// Wait serves server messages (including MCP calls) for d.
func (s *Session) Wait(ctx context.Context, d time.Duration) error {
	_, err := s.waitUntil(ctx, time.Now().Add(d), nil)
	return err
}

func (s *Session) fail(err error) {
	if s.failure == nil {
		s.failure = err
	}
}

func (s *Session) handle(ctx context.Context, r received) {
	if r.err != nil {
		s.d.emit(Event{Dir: DirRecv, Type: "close", Error: r.err.Error()})
		s.fail(fmt.Errorf("%w: %w", ErrConnectionClosed, r.err))
		return
	}
	if r.in.Text == nil {
		s.handleAudio(r)
		return
	}
	s.handleText(ctx, r)
}

func (s *Session) handleAudio(r received) {
	t := s.turn
	if t == nil {
		t = &turnState{} // audio outside any turn is only reported
	}
	ev := Event{Dir: DirRecv, Type: "audio", Size: r.in.Size}
	if r.in.Odd != "" {
		s.d.warnf("unexpected audio header: "+r.in.Odd, nil)
	}
	if !t.abortAt.IsZero() {
		t.FramesAfterAbort++
		if r.at.Sub(t.abortAt) > s.d.cfg.Timeouts.AbortGrace {
			t.LateFrames++
		}
	}
	drop := func(reason string) {
		t.DroppedFrames++
		ev.State, ev.Error = "dropped", reason
		s.d.emit(ev)
	}
	switch {
	case r.in.Invalid != "":
		drop(r.in.Invalid)
		return
	case !s.speaking:
		drop("outside tts start..stop")
		return
	}
	n, err := 0, error(nil)
	if len(r.in.Audio) == 0 {
		err = errors.New("empty packet")
	} else {
		n, err = s.dec.Decode(r.in.Audio, s.pcm)
	}
	if err != nil {
		t.DecodeErrors++
		drop(err.Error())
		return
	}
	if t.RecvFrames == 0 {
		t.FirstAudioMS = t.latency(r.at)
		ev.LatencyMS = t.FirstAudioMS
		ev.State = "first"
	}
	t.RecvFrames++
	t.RecvBytes += len(r.in.Audio)
	t.Audio = append(t.Audio, s.pcm[:n]...)
	duration := time.Duration(n) * time.Second / time.Duration(s.hello.SampleRate)
	if duration != time.Duration(s.hello.FrameDuration)*time.Millisecond {
		t.OddDurationFrames++
	}
	if s.playbackEnd.Before(r.at) {
		s.playbackEnd = r.at
	}
	s.playbackEnd = s.playbackEnd.Add(duration)
	ev.Detail = map[string]any{"payload": len(r.in.Audio), "duration_ms": millis(duration)}
	s.d.emit(ev)
}

func (s *Session) handleText(ctx context.Context, r received) {
	o, ok := asObject(r.in.Text)
	typ, hasType := asString(member(o, "type"))
	if !ok || !hasType {
		s.d.warnf("message without a type", map[string]any{"size": r.in.Size})
		return
	}
	t := s.turn
	if t == nil {
		t = &turnState{}
	}
	str := func(key string) string { v, _ := asString(member(o, key)); return v }
	ev := Event{Dir: DirRecv, Type: typ, State: str("state"), Size: r.in.Size, Message: json.RawMessage(r.in.Text)}
	switch typ {
	case "tts":
		switch ev.State {
		case "start":
			s.speaking = true
			t.TTSStarted = true
			t.ttsStartAt = r.at
			t.TTSStartMS = t.latency(r.at)
			ev.LatencyMS = t.TTSStartMS
		case "stop":
			s.speaking = false
			// A late stop of an earlier reply does not end this turn's.
			if t.TTSStarted {
				t.TTSStopped = true
			}
			ev.LatencyMS = t.latency(r.at)
		case "sentence_start":
			t.Sentences = append(t.Sentences, str("text"))
			s.d.logf("<< %s", str("text"))
		}
	case "stt":
		t.STT = append(t.STT, str("text"))
		if t.STTMS == nil {
			t.STTMS = t.latency(r.at)
		}
		ev.LatencyMS = t.latency(r.at)
		s.d.logf(">> %s", str("text"))
	case "llm":
		if e := str("emotion"); e != "" {
			t.Emotions = append(t.Emotions, e)
		}
	}
	s.d.emit(ev)

	switch typ {
	case "goodbye":
		if id := str("session_id"); id == "" || id == s.hello.SessionID {
			s.fail(fmt.Errorf("%w: goodbye", ErrConnectionClosed))
		}
	case "tts", "stt", "llm", "hello", "notify", "custom":
	case "mcp":
		payload := member(o, "payload")
		if _, ok := asObject(payload); !ok {
			s.d.warnf("mcp message without an object payload", nil)
			return
		}
		if reply := s.d.mcp.handle(payload); reply != nil {
			if err := s.send(ctx, deviceMessage{Type: "mcp", Payload: reply}); err != nil {
				s.fail(err)
			}
		}
	case "system":
		if str("command") == "reboot" {
			s.fail(ErrRebootRequested)
		} else {
			s.d.warnf("unknown system command "+str("command"), nil)
		}
	case "alert":
		s.d.logf("alert: %s %s", str("status"), str("message"))
	default:
		s.d.warnf("unknown message type "+typ, nil)
	}
}

func (s *Session) send(ctx context.Context, m deviceMessage) error {
	m.SessionID = s.hello.SessionID
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := s.ch.SendControl(ctx, b); err != nil {
		return fmt.Errorf("sim: send %s: %w", m.Type, err)
	}
	s.d.emit(Event{Dir: DirSend, Type: m.Type, State: m.State, Size: len(b), Message: b})
	return nil
}

func (s *Session) startListening(ctx context.Context, mode ListenMode) error {
	if err := s.send(ctx, deviceMessage{Type: "listen", State: "start", Mode: mode}); err != nil {
		return err
	}
	s.listening, s.mode = true, mode
	return nil
}

// Detect announces a wake word (listen/detect).
func (s *Session) Detect(ctx context.Context, wakeWord string) error {
	return s.send(ctx, deviceMessage{Type: "listen", State: "detect", Text: wakeWord})
}

// Wake does what the firmware does when it hears its wake word while idle
// (ContinueWakeWordInvoke): it sends the audio of the wake word, then
// listen/detect, and starts to listen at once, without waiting for the server.
// A push-to-talk scenario has no wake word in the firmware; it sends no
// listen/start here.
//
// With AwaitAck or SpeakOverAck it then streams silence until the server's
// answer to the wake word starts, and with AwaitAck until it has been played.
// The result is that reply; it is nil if none was awaited.
func (s *Session) Wake(ctx context.Context) (*TurnResult, error) {
	sc, to := s.d.cfg.Scenario, s.d.cfg.Timeouts
	var frames [][]byte
	var silence []byte
	var err error
	if frames, silence, err = s.encodeSpeech(sc.WakeAudio); err != nil {
		return nil, fmt.Errorf("sim: encode the wake word: %w", err)
	}
	t := &turnState{}
	s.turn = t
	if len(sc.WakeAudio) > 0 {
		for _, frame := range frames { // buffered on the device, so sent at once
			if err := s.sendFrame(ctx, t, frame, false); err != nil {
				return nil, err
			}
		}
	}
	if err := s.Detect(ctx, sc.WakeWord); err != nil {
		return nil, err
	}
	if sc.Mode == ModeManual {
		return nil, nil
	}
	if err := s.startListening(ctx, sc.Mode); err != nil {
		return nil, err
	}
	if !sc.AwaitAck && !sc.SpeakOverAck {
		return nil, nil
	}
	p := &pacer{next: time.Now().Add(uplinkFrame)}
	started := func() bool { return t.TTSStarted }
	met, err := s.await(ctx, t, p, silence, true, time.Now().Add(to.Reply), started)
	if err == nil && !met {
		err = fmt.Errorf("sim: the wake word was not answered within %s", to.Reply)
	}
	if err != nil {
		return &t.TurnResult, err
	}
	if sc.Mode == ModeAuto {
		s.listening = false // the firmware stops recording while it plays
	}
	if sc.SpeakOverAck {
		return &t.TurnResult, nil
	}
	stopped := func() bool { return t.TTSStopped }
	met, err = s.await(ctx, t, p, silence, sc.Mode == ModeRealtime, t.ttsStartAt.Add(to.ReplyTotal), stopped)
	if err == nil && !met {
		err = fmt.Errorf("sim: no tts stop within %s after tts start", to.ReplyTotal)
	}
	if err != nil || sc.Mode != ModeAuto {
		return &t.TurnResult, err
	}
	return &t.TurnResult, s.resume(ctx, sc.Mode)
}

// resume listens again once the reply has been played, as the firmware does in
// the mode auto.
func (s *Session) resume(ctx context.Context, mode ListenMode) error {
	until := s.playbackEnd
	if limit := time.Now().Add(maxPlaybackWait); until.After(limit) {
		until = limit
	}
	if _, err := s.waitUntil(ctx, until, nil); err != nil {
		return err
	}
	return s.startListening(ctx, mode)
}

func (s *Session) sendFrame(ctx context.Context, t *turnState, packet []byte, silence bool) error {
	// The timestamp only matters for server-side AEC and stays zero.
	n, err := s.ch.SendAudio(ctx, packet, 0)
	if err != nil {
		return fmt.Errorf("sim: send audio: %w", err)
	}
	t.SentFrames++
	t.SentBytes += n
	ev := Event{Dir: DirSend, Type: "audio", Size: n, Detail: map[string]any{"payload": len(packet)}}
	if silence {
		ev.State = "silence"
	}
	s.d.emit(ev)
	return nil
}

// pacer keeps the real-time schedule of the microphone: frame i is complete,
// and sent, i+1 frame durations after the start.
type pacer struct{ next time.Time }

// await serves messages until cond or deadline. With stream it sends silent
// microphone frames meanwhile.
func (s *Session) await(ctx context.Context, t *turnState, p *pacer, silence []byte, stream bool,
	deadline time.Time, cond func() bool,
) (bool, error) {
	if !stream {
		return s.waitUntil(ctx, deadline, cond)
	}
	for {
		slot := p.next
		if slot.After(deadline) {
			return s.waitUntil(ctx, deadline, cond)
		}
		met, err := s.waitUntil(ctx, slot, cond)
		if met || err != nil {
			return met, err
		}
		if err := s.sendFrame(ctx, t, silence, true); err != nil {
			return false, err
		}
		p.next = slot.Add(uplinkFrame)
	}
}

func (s *Session) encodeSpeech(pcm []int16) (frames [][]byte, silence []byte, err error) {
	if err := s.enc.Reset(); err != nil {
		return nil, nil, err
	}
	if frames, err = s.enc.Write(pcm); err != nil {
		return nil, nil, err
	}
	tail, err := s.enc.Flush()
	if err != nil {
		return nil, nil, err
	}
	frames = append(frames, tail...)
	quiet, err := s.enc.Write(make([]int16, s.enc.FrameSize()))
	if err != nil {
		return nil, nil, err
	}
	return frames, quiet[0], nil
}

// Turn runs one exchange as configured in the scenario: it sends speech (16 kHz
// mono) and receives the reply. The result is valid also on error.
func (s *Session) Turn(ctx context.Context, speech []int16) (*TurnResult, error) {
	sc, to := s.d.cfg.Scenario, s.d.cfg.Timeouts
	mode := sc.Mode
	if err := s.Wait(ctx, 0); err != nil {
		return &TurnResult{}, err
	}
	frames, silence, err := s.encodeSpeech(speech)
	if err != nil {
		return &TurnResult{}, fmt.Errorf("sim: encode speech: %w", err)
	}
	s.turns++
	t := &turnState{TurnResult: TurnResult{Turn: s.turns}}
	s.turn = t
	err = s.runTurn(ctx, t, mode, frames, silence, sc, to)
	if err == nil {
		err = expect(t, sc.Expect)
	}
	result := t.TurnResult
	ev := Event{Dir: DirLocal, Type: "result", State: "turn", LatencyMS: t.FirstAudioMS,
		Detail: map[string]any{"turn": result}}
	if err != nil {
		err = fmt.Errorf("turn %d: %w", t.Turn, err)
		ev.Error = err.Error()
	}
	s.d.emit(ev)
	s.d.logf("turn %d: sent %d frames, received %d (dropped %d), aborted=%t", t.Turn,
		t.SentFrames, t.RecvFrames, t.DroppedFrames, t.Aborted)
	return &result, err
}

func (s *Session) runTurn(ctx context.Context, t *turnState, mode ListenMode, frames [][]byte, silence []byte,
	sc Scenario, to Timeouts,
) error {
	overAck := sc.SpeakOverAck && s.turns == 1 && mode == ModeRealtime
	if s.speaking && !overAck { // pressing the button during a reply
		if err := s.send(ctx, deviceMessage{Type: "abort"}); err != nil {
			return err
		}
		s.speaking = false
	}
	if !s.listening || s.mode != mode {
		if err := s.startListening(ctx, mode); err != nil {
			return err
		}
	}
	started := func() bool { return t.TTSStarted }
	stopped := func() bool { return t.TTSStopped }

	p := &pacer{next: time.Now().Add(uplinkFrame)}
	var cut func() bool
	if mode == ModeAuto {
		cut = started // the firmware stops recording when the reply begins
	}
	lastSent := time.Now()
	for _, frame := range frames {
		met, err := s.waitUntil(ctx, p.next, cut)
		if err != nil {
			return err
		}
		if met {
			break
		}
		if err := s.sendFrame(ctx, t, frame, false); err != nil {
			return err
		}
		lastSent = time.Now()
		p.next = p.next.Add(uplinkFrame)
	}
	t.speechEnd = lastSent
	if mode == ModeManual {
		if err := s.send(ctx, deviceMessage{Type: "listen", State: "stop"}); err != nil {
			return err
		}
		s.listening = false
	}

	// Without listen/stop the server finds the end of speech in the silence.
	met, err := s.await(ctx, t, p, silence, mode != ModeManual, t.speechEnd.Add(to.Reply), started)
	if err != nil {
		return err
	}
	if !met {
		if slices.Contains(sc.Expect, ExpectTTS) {
			return fmt.Errorf("sim: no tts start within %s after the end of speech", to.Reply)
		}
		return nil
	}
	if mode == ModeAuto {
		s.listening = false
	}
	stream := mode == ModeRealtime

	if sc.AbortAfter > 0 {
		met, err := s.await(ctx, t, p, silence, stream, t.ttsStartAt.Add(sc.AbortAfter), stopped)
		if err != nil {
			return err
		}
		if met {
			return fmt.Errorf("sim: the reply ended before the abort time %s", sc.AbortAfter)
		}
		return s.abort(ctx, t, p, silence, sc, to)
	}

	met, err = s.await(ctx, t, p, silence, stream, t.ttsStartAt.Add(to.ReplyTotal), stopped)
	if err != nil {
		return err
	}
	if !met {
		return fmt.Errorf("sim: no tts stop within %s after tts start", to.ReplyTotal)
	}
	if mode == ModeAuto {
		return s.resume(ctx, mode)
	}
	return nil
}

// abort interrupts the reply and verifies that audio stops arriving.
func (s *Session) abort(ctx context.Context, t *turnState, p *pacer, silence []byte, sc Scenario, to Timeouts) error {
	m := deviceMessage{Type: "abort", Reason: AbortWakeWord}
	if sc.NoAbortReason {
		m.Reason = ""
	}
	if err := s.send(ctx, m); err != nil {
		return err
	}
	t.Aborted, t.abortAt = true, time.Now()
	s.speaking, s.listening = false, false
	if !sc.NoAbortReason {
		mode := ModeAuto
		if s.d.cfg.ServerAEC || sc.Mode == ModeRealtime {
			mode = ModeRealtime
		}
		if err := s.startListening(ctx, mode); err != nil {
			return err
		}
	}
	if now := time.Now(); p.next.Before(now) {
		p.next = now.Add(uplinkFrame)
	}
	_, err := s.await(ctx, t, p, silence, s.listening, t.abortAt.Add(to.AbortGrace+to.AbortQuiet), nil)
	if err != nil {
		return err
	}
	if t.LateFrames > 0 {
		return fmt.Errorf("sim: %d audio frames arrived more than %s after abort", t.LateFrames, to.AbortGrace)
	}
	return nil
}

func expect(t *turnState, wanted []string) error {
	for _, e := range wanted {
		ok := true
		switch e {
		case ExpectSTT:
			ok = len(t.STT) > 0
		case ExpectLLM:
			ok = len(t.Emotions) > 0
		case ExpectTTS:
			ok = t.TTSStarted && (t.TTSStopped || t.Aborted)
		case ExpectAudio:
			ok = t.RecvFrames > 0
		}
		if !ok {
			return fmt.Errorf("sim: expected %s was not received", e)
		}
	}
	return nil
}
