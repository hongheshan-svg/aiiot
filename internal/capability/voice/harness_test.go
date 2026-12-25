package voice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	asrfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	llmfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/moderation"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	ttsfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/tts/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
)

const (
	ms    = time.Millisecond
	frame = 60 * ms
)

func testConfig() config.Voice {
	return config.Voice{
		EndSilence: 900 * ms, FallbackSilence: 2 * time.Second, MaxUtterance: 30 * time.Second,
		RecognitionTimeout: 3 * time.Second, ReplyTimeout: 10 * time.Second, ToolTimeout: 10 * time.Second,
		SpeakerTimeout: 1500 * ms, PlayoutLead: 240 * ms, GreetingDelay: 2 * time.Second,
		IdleHangup: time.Minute, SettingsMaxAge: 30 * time.Second, MemoryTurns: 20,
	}
}

// sent is a message that reached the device.
type sent struct {
	at time.Duration
	core.Message
}

type fakeSession struct {
	start time.Time
	ref   core.DeviceRef
	lang  string
	media core.MediaParams
	end   context.CancelFunc

	services []core.ServiceSpec
	call     func(context.Context, core.ServiceCall) (core.ServiceReply, error)

	mu     sync.Mutex
	log    []sent
	closed core.CloseReason
	// gateway is the number of latest frames that wait in the gateway.
	gateway  int
	discards int
}

func (s *fakeSession) ID() string                      { return "test" }
func (s *fakeSession) Device() core.DeviceRef          { return s.ref }
func (s *fakeSession) Product() *core.Product          { return nil }
func (s *fakeSession) Language() string                { return s.lang }
func (s *fakeSession) Media() (core.MediaParams, bool) { return s.media, true }
func (s *fakeSession) Log() *slog.Logger               { return slog.New(slog.DiscardHandler) }

func (s *fakeSession) Send(m core.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.log = append(s.log, sent{time.Since(s.start), m})
	return nil
}

func (s *fakeSession) DiscardMedia() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.discards++
	return s.gateway
}

func (s *fakeSession) Call(ctx context.Context, c core.ServiceCall) (core.ServiceReply, error) {
	if s.call != nil {
		return s.call(ctx, c)
	}
	return core.ServiceReply{}, errors.New("no services")
}

func (s *fakeSession) SetProperties(context.Context, core.PropertySet) (core.ServiceReply, error) {
	return core.ServiceReply{}, core.ErrUnsupported
}

func (s *fakeSession) Services() []core.ServiceSpec { return s.services }

func (s *fakeSession) Sub(string) (core.DeviceRef, bool) { return core.DeviceRef{}, false }
func (s *fakeSession) SubDevice(string) (core.DeviceRef, *core.Product, bool) {
	return core.DeviceRef{}, nil, false
}
func (s *fakeSession) Report(core.Message) error { return core.ErrUnsupported }

func (s *fakeSession) Close(r core.CloseReason) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed == "" {
		s.closed = r
	}
	s.end()
}

func (s *fakeSession) reason() core.CloseReason {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *fakeSession) messages() []sent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]sent(nil), s.log...)
}

type fakeSettings struct {
	mu    sync.Mutex
	value SettingsValue
	err   error
	delay time.Duration
	loads int
}

func (f *fakeSettings) Load(ctx context.Context, _ core.DeviceRef, _ string) (*SettingsValue, error) {
	f.mu.Lock()
	f.loads++
	v, err, delay := f.value, f.err, f.delay
	f.mu.Unlock()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (f *fakeSettings) set(change func(v *SettingsValue)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(&f.value)
}

type fakeArchive struct {
	mu       sync.Mutex
	delay    time.Duration
	failures int // of SaveTurn, before it works
	memory   Memory
	entries  []Entry
	chats    map[uuid.UUID]Chat
	ended    int
	usage    Usage
	summary  string
}

func (f *fakeArchive) Recall(_ context.Context, k MemoryKey, _ int) (Memory, error) {
	if k.MemberID != uuid.Nil {
		return Memory{Summary: "Likes " + k.MemberID.String()[:4]}, nil
	}
	return f.memory, nil
}

func (f *fakeArchive) SaveTurn(ctx context.Context, c Chat, e []Entry) error {
	select {
	case <-time.After(f.delay):
	case <-ctx.Done():
		return ctx.Err()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failures > 0 {
		f.failures--
		return errors.New("database is down")
	}
	if f.chats == nil {
		f.chats = map[uuid.UUID]Chat{}
	}
	f.chats[c.ID] = c
	f.entries = append(f.entries, e...)
	return nil
}

func (f *fakeArchive) SaveSummary(_ context.Context, _ Chat, _ MemoryKey, s string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.summary = s
	return nil
}

func (f *fakeArchive) EndChat(context.Context, Chat, time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ended++
	return nil
}

func (f *fakeArchive) AddUsage(_ context.Context, _ uuid.UUID, _ string, u Usage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.usage.RecognizedSeconds += u.RecognizedSeconds
	f.usage.SynthesizedCharacters += u.SynthesizedCharacters
	f.usage.InputTokens += u.InputTokens
	f.usage.OutputTokens += u.OutputTokens
	return nil
}

func (f *fakeArchive) texts(role chatmessage.Role) (out []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, e := range f.entries {
		if e.Role == role {
			out = append(out, e.Text)
		}
	}
	return out
}

// bench is a conversation with everything around it faked.
type bench struct {
	t        testing.TB
	d        Deps
	settings *fakeSettings
	archive  *fakeArchive
	s        *fakeSession
	asr      *asrfake.Provider
	llm      *llmfake.Provider
	tts      *ttsfake.Provider
	c        *conversation
	cancel   context.CancelFunc
}

// newBench prepares a conversation in English. Change what is needed, then call
// connect.
func newBench(t testing.TB, a *asrfake.Provider, l *llmfake.Provider, s *ttsfake.Provider) *bench {
	if s == nil {
		s = ttsfake.New(ttsfake.Script{PerChar: 50 * ms, Delay: 100 * ms})
	}
	words, err := moderation.NewKeywords(nil)
	require.NoError(t, err)
	b := &bench{t: t, asr: a, llm: l, tts: s, archive: &fakeArchive{}}
	b.settings = &fakeSettings{value: SettingsValue{
		AgentID: uuid.New(), UserID: uuid.New(), AgentName: "Momo", Persona: "You are a rabbit.", Remember: true,
		Language: "en-US", Zone: time.UTC, Voice: "v1", VoiceKey: "v1",
		ASR: Vendor[asr.Provider]{Name: "fake", Provider: a},
		LLM: Vendor[llm.Provider]{Name: "fake", Provider: l},
		TTS: Vendor[tts.Provider]{Name: "fake", Provider: s},
	}}
	b.d = Deps{Config: testConfig(), Metrics: prometheus.NewRegistry(), Settings: b.settings, Archive: b.archive, Moderator: words}
	b.s = &fakeSession{
		lang: "en-US", ref: core.DeviceRef{TenantID: uuid.New(), DeviceID: uuid.New()},
		media: core.MediaParams{
			Up:   core.AudioParams{Codec: core.CodecOpus, SampleRate: 16000, Channels: 1, FrameDuration: frame},
			Down: core.AudioParams{Codec: core.CodecOpus, SampleRate: 24000, Channels: 1, FrameDuration: frame},
		},
	}
	return b
}

func (b *bench) connect() {
	cp, err := New(b.d)
	require.NoError(b.t, err)
	ctx, cancel := context.WithCancel(context.Background())
	b.cancel, b.s.end, b.s.start = cancel, cancel, time.Now()
	h, err := cp.Attach(ctx, b.s)
	require.NoError(b.t, err)
	b.c = h.(*conversation)
	b.t.Cleanup(func() { cancel(); b.c.Close() }) // for tests that fail early
	synctest.Wait()
}

// close ends the session as the gateway does.
func (b *bench) close() {
	b.cancel()
	b.c.Close()
	n := len(b.s.messages())
	time.Sleep(time.Minute)
	require.Len(b.t, b.s.messages(), n, "nothing is sent after Close")
}

func (b *bench) handle(m core.Message) { b.c.Handle(context.Background(), m) }

func (b *bench) open(mode core.ListenMode) {
	b.handle(core.MediaOpen{Direction: core.Up, Mode: mode})
	synctest.Wait()
}

// voiced and silent are Opus frames of a tone and of nothing.
var voiced, silent = func() (v, s []byte) {
	encode := func(level float64) []byte {
		enc, err := audio.NewFrameEncoder(audio.FrameEncoderConfig{SampleRate: 16000, FrameDuration: frame})
		if err != nil {
			panic(err)
		}
		defer enc.Close()
		pcm := make([]int16, 16000*60/1000*5)
		for i := range pcm {
			pcm[i] = int16(level * math.Sin(2*math.Pi*300*float64(i)/16000))
		}
		out, err := enc.Write(pcm)
		if err != nil {
			panic(err)
		}
		return out[3]
	}
	return encode(9000), encode(0)
}()

func (b *bench) stream(payload []byte, d time.Duration) {
	for range d / frame {
		b.handle(core.MediaFrame{Payload: payload})
		time.Sleep(frame)
	}
}

func (b *bench) speak(d time.Duration) { b.stream(voiced, d) }
func (b *bench) quiet(d time.Duration) { b.stream(silent, d) }

// say sends a second of voice and then silence, which ends the utterance.
func (b *bench) say() {
	b.speak(960 * ms)
	b.quiet(1080 * ms)
}

// until waits for a condition.
func (b *bench) until(what string, ok func() bool) {
	b.t.Helper()
	for range 6000 {
		synctest.Wait()
		if ok() {
			return
		}
		time.Sleep(10 * ms)
	}
	b.t.Fatalf("timed out waiting for %s; the device got:\n%s", what, b.script())
}

func (b *bench) count(ok func(core.Message) bool) (n int) {
	for _, m := range b.s.messages() {
		if ok(m.Message) {
			n++
		}
	}
	return n
}

func isStart(m core.Message) bool { return m == core.MediaOpen{Direction: core.Down} }
func isStop(m core.Message) bool  { return m == core.MediaClose{Direction: core.Down} }
func isFrame(m core.Message) bool { _, ok := m.(core.MediaFrame); return ok }

func (b *bench) started(n int) {
	b.t.Helper()
	b.until("start of reply", func() bool { return b.count(isStart) >= n })
}
func (b *bench) stopped(n int) {
	b.t.Helper()
	b.until("end of reply", func() bool { return b.count(isStop) >= n })
}

// script is what the device got, a line each, without the frames.
func (b *bench) script() string {
	var out strings.Builder
	for _, m := range b.s.messages() {
		switch m := m.Message.(type) {
		case core.MediaFrame:
		case core.Transcript:
			fmt.Fprintf(&out, "%s: %s\n", m.Role, m.Text)
		case core.Emotion:
			fmt.Fprintf(&out, "face: %s\n", m.Name)
		case core.MediaOpen:
			out.WriteString("start\n")
		case core.MediaClose:
			out.WriteString("stop\n")
		default:
			fmt.Fprintf(&out, "%T\n", m)
		}
	}
	return out.String()
}

// wellFormed checks the order that the firmware relies on.
func (b *bench) wellFormed() {
	b.t.Helper()
	playing := false
	for _, m := range b.s.messages() {
		switch {
		case isStart(m.Message):
			require.False(b.t, playing, "start while playing")
			playing = true
		case isStop(m.Message):
			require.True(b.t, playing, "stop without start")
			playing = false
		case isFrame(m.Message):
			require.True(b.t, playing, "frame outside of a reply")
		}
	}
	require.False(b.t, playing, "the reply was not stopped")
}

// stallingTTS accepts text and never answers.
type stallingTTS struct{}

func (stallingTTS) Open(ctx context.Context, _ tts.Options) (tts.Session, error) {
	return stalled{ctx}, nil
}

type stalled struct{ ctx context.Context }

func (stalled) Write(string) error         { return nil }
func (stalled) Finish() error              { return nil }
func (s stalled) Recv() (tts.Event, error) { <-s.ctx.Done(); return tts.Event{}, s.ctx.Err() }
func (stalled) Usage() tts.Usage           { return tts.Usage{} }
func (stalled) Close() error               { return nil }

// hangingLLM never says anything.
type hangingLLM struct{}

func (hangingLLM) Stream(ctx context.Context, _ llm.Request, _ func(string) error) (*llm.Response, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

var _ capability.Session = (*fakeSession)(nil)
