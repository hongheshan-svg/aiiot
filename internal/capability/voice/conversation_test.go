package voice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	asrfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	llmfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	speakerfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	ttsfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/tts/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
)

var errDown = &provider.Error{Kind: provider.KindAuth, Provider: "fake", Message: "down"}

const story = "Once there was a rabbit who lived in the woods. It liked to eat carrots all day long. One day it met a fox who was very hungry."

// later recognises text when so much audio has come, and its end 600 ms later.
func later(text string, after time.Duration) asrfake.Script {
	return asrfake.Script{Steps: []asrfake.Step{
		{AfterAudio: after, Event: asr.Event{Type: asr.Partial, Text: text}},
		{AfterAudio: after + 600*ms, Event: asr.Event{Type: asr.EndOfUtterance, Text: text}},
	}}
}

// finally recognises text only when it is told that the utterance is over.
func finally(text string) asrfake.Script {
	return asrfake.Script{Steps: []asrfake.Step{{AfterFinish: true, Event: asr.Event{Type: asr.Final, Text: text}}}}
}

func TestAuto(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.SayAndStop("What do rabbits eat?", 1500*ms)),
			llmfake.New(llmfake.Text("😊 They eat ", "**carrots**! ", "And sometimes a bit of fresh green grass.")), nil)
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.stopped(1)
		require.Equal(t, `user: What do rabbits eat?
face: thinking
face: happy
start
assistant: They eat carrots!
assistant: And sometimes a bit of fresh green grass.
stop
`, b.script())
		require.Equal(t, "en-US", b.asr.Sessions()[0].Options.Language)
		require.Equal(t, "en-US", b.tts.Sessions()[0].Options.Language)
		require.Equal(t, 24000, b.tts.Sessions()[0].Options.SampleRate)
		require.Contains(t, b.llm.Requests()[0].System, "Speak American English")
		require.Contains(t, b.llm.Requests()[0].System, "You are a rabbit.")

		// The device is not listening while it plays. It says when it does again.
		require.False(t, b.c.micOpen)
		b.close()
		b.wellFormed()
		require.Equal(t, []string{"What do rabbits eat?"}, b.archive.texts(chatmessage.RoleUser))
		require.Equal(t, []string{"They eat carrots! And sometimes a bit of fresh green grass."}, b.archive.texts(chatmessage.RoleAssistant))
		require.Equal(t, 1, b.archive.ended)
		last := b.archive.entries[len(b.archive.entries)-1]
		require.Equal(t, "happy", last.Emotion)
		for _, stage := range []string{stageEndpoint, stageTranscript, stageFirstText, stageFirstAudio, stageFirstFrame} {
			require.Contains(t, last.Latency, stage)
		}
		require.Positive(t, b.archive.usage.RecognizedSeconds)
		require.Positive(t, b.archive.usage.SynthesizedCharacters)
	})
}

// The pipeline adds nothing to what the vendors take.
func TestLatency(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.SayAndStop("Tell me a story", 1500*ms)), // 540 ms of silence
			llmfake.New(llmfake.Turn{Chunks: []llmfake.Chunk{{Text: "😊 Once upon ", DelayMS: 450}, {Text: "a time, there was a rabbit. ", DelayMS: 80}}}),
			ttsfake.New(ttsfake.Script{PerChar: 50 * ms, Delay: 250 * ms}))
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.stopped(1)
		b.close()
		l := b.archive.entries[1].Latency
		t.Log(l)
		require.LessOrEqual(t, l[stageEndpoint], int64(600))
		require.Equal(t, l[stageEndpoint], l[stageTranscript])
		require.Equal(t, l[stageTranscript]+450, l[stageFirstText])
		require.Equal(t, l[stageFirstText]+80+250, l[stageFirstAudio])
		require.Equal(t, l[stageFirstAudio], l[stageFirstFrame])
	})
}

func TestManual(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("Hello there")), llmfake.New(llmfake.Text("Hello! Nice to see you.")), nil)
		b.connect()
		b.open(core.ListenManual)
		b.speak(600 * ms)
		b.quiet(5 * time.Second) // pauses do not matter while the button is held
		require.Empty(t, b.s.messages())
		b.handle(core.MediaClose{Direction: core.Up})
		b.stopped(1)
		require.Contains(t, b.script(), "assistant: Hello!\nassistant: Nice to see you.\nstop\n")
		b.close()
	})
}

func TestRealtime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(
			asrfake.SayAndStop("Tell me a story", 900*ms),
			later("Stop, tell me a joke", 2700*ms),
		), llmfake.New(llmfake.Text(story), llmfake.Text("Why did the rabbit cross the road?")), nil)
		b.connect()
		b.open(core.ListenRealtime)
		b.say()
		b.started(1)
		b.quiet(1200 * ms)
		require.Zero(t, b.count(isStop), "silence does not interrupt")
		b.say()
		b.stopped(2)
		s := b.script()
		require.Contains(t, s, "stop\nuser: Stop, tell me a joke\n")
		require.Contains(t, s, "assistant: Why did the rabbit cross the road?\nstop\n")
		// The model knows how far the story went.
		msgs := b.llm.Requests()[1].Messages
		require.Len(t, msgs, 3)
		require.NotEmpty(t, msgs[1].Text)
		require.True(t, strings.HasPrefix(story, msgs[1].Text), msgs[1].Text)
		require.Less(t, len(msgs[1].Text), len(story)/2)
		require.True(t, b.c.micOpen)
		b.close()
		b.wellFormed()
		require.Equal(t, msgs[1].Text, b.archive.texts(chatmessage.RoleAssistant)[0])
	})
}

// What the microphone picks up from the speaker is not an interruption.
func TestRealtimeEcho(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(
			asrfake.SayAndStop("Tell me a story", 900*ms),
			later("there was a rabbit", 1500*ms),
			later("a", 900*ms), later("", time.Hour),
		), llmfake.New(llmfake.Text(story)), nil)
		b.connect()
		b.open(core.ListenRealtime)
		b.say()
		b.started(1)
		b.say()
		b.say()
		require.Zero(t, b.count(isStop))
		b.stopped(1)
		require.Len(t, b.llm.Requests(), 1)
		b.close()
	})
}

// A recogniser without intermediate results only has the voice to go by.
func TestRealtimeByVoice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(finally("Tell me a story"), finally("Something else please")),
			llmfake.New(llmfake.Text(story), llmfake.Text("Sure.")), nil)
		b.connect()
		b.open(core.ListenRealtime)
		b.say()
		b.started(1)
		b.speak(600 * ms)
		require.Zero(t, b.count(isStop))
		b.speak(600 * ms)
		require.Equal(t, 1, b.count(isStop))
		b.quiet(2 * time.Second)
		b.stopped(2)
		require.Contains(t, b.script(), "user: Something else please\n")
		b.close()
	})
}

func TestInterrupt(t *testing.T) {
	// Each step brings the conversation into a state; then the device aborts.
	states := map[string]func(b *bench){
		"idle":      func(b *bench) {},
		"listening": func(b *bench) { b.open(core.ListenAuto); b.speak(300 * ms) },
		"recognising": func(b *bench) {
			b.open(core.ListenManual)
			b.speak(600 * ms)
			b.handle(core.MediaClose{Direction: core.Up})
		},
		"thinking": func(b *bench) {
			b.open(core.ListenAuto)
			b.say()
			b.until("thinking", func() bool { return len(b.llm.Requests()) == 1 })
		},
		"synthesising": func(b *bench) {
			b.open(core.ListenAuto)
			b.say()
			b.until("synthesis", func() bool { ss := b.tts.Sessions(); return len(ss) > 0 && len(ss[0].Texts()) > 0 })
		},
		"speaking": func(b *bench) {
			b.open(core.ListenAuto)
			b.say()
			b.started(1)
			time.Sleep(700 * ms)
		},
	}
	for name, reach := range states {
		for _, how := range []string{"abort", "listen", "close"} {
			t.Run(name+"/"+how, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					b := newBench(t, asrfake.New(asrfake.Say("Tell me a story"), asrfake.Say("Hello again")),
						llmfake.New(llmfake.Turn{Chunks: []llmfake.Chunk{{Text: "Once there was a rabbit. ", DelayMS: 300}, {Text: story, DelayMS: 300}}}, llmfake.Text("Hi!")),
						ttsfake.New(ttsfake.Script{PerChar: 50 * ms, Delay: 200 * ms}))
					b.connect()
					reach(b)
					if how == "close" {
						b.close()
						return
					}
					b.handle(core.MediaAbort{})
					if how == "listen" {
						b.handle(core.MediaOpen{Direction: core.Up, Mode: core.ListenAuto})
					}
					synctest.Wait()
					n := len(b.s.messages())
					b.wellFormed()
					require.Nil(t, b.c.turn)
					time.Sleep(5 * time.Second)
					require.Len(t, b.s.messages(), n, "nothing follows")
					for _, s := range b.tts.Sessions() {
						require.True(t, s.Closed())
					}
					b.close()
				})
			})
		}
	}
}

// The words that count as said are those that were played, not those that were
// on their way.
func TestInterruptedText(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("Tell me a story")), llmfake.New(llmfake.Text(story)),
			ttsfake.New(ttsfake.Script{PerChar: 50 * ms}))
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.started(1)
		time.Sleep(3 * time.Second) // of 50 ms a character: 60 characters
		b.handle(core.MediaAbort{})
		b.close()
		said := b.archive.texts(chatmessage.RoleAssistant)[0]
		require.True(t, strings.HasPrefix(story, said), said)
		require.InDelta(t, 60, len(said), 14, said)
	})
}

// Frames that never left the gateway were not heard either, and are not
// subtracted twice.
func TestInterruptedInGateway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(), llmfake.New(), nil)
		b.connect()
		o := newOutput(t.Context(), b.s, b.s.media.Down, 240*ms, nil)
		seg := &segment{text: "0123456789", frames: 10, complete: true}
		for range 10 {
			o.packets = append(o.packets, packet{seg, []byte{1}})
		}
		o.step(time.Now())
		time.Sleep(4 * frame) // 8 are due now, 4 of them ahead of time
		o.step(time.Now())
		require.Equal(t, 8, seg.sent)
		b.s.gateway = 2
		require.True(t, o.stop())
		require.Equal(t, 4, seg.sent)
		b.close()
	})
}

func TestPacing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("Tell me a story")), llmfake.New(llmfake.Text(story)),
			ttsfake.New(ttsfake.Script{PerChar: 100 * ms}))
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.stopped(1)
		var first time.Duration
		n := 0
		for _, m := range b.s.messages() {
			f, ok := m.Message.(core.MediaFrame)
			if !ok {
				continue
			}
			if n == 0 {
				first = m.at
			}
			ahead := time.Duration(n+1)*frame - (m.at - first)
			require.LessOrEqual(t, ahead, 240*ms, "frame %d", n)
			require.GreaterOrEqual(t, ahead, time.Duration(0), "frame %d", n)
			require.Equal(t, time.Duration(n)*frame, f.Timestamp)
			n++
		}
		require.Greater(t, n, 100)
		b.close()
	})
}

// A fast synthesiser is not asked for more than is soon needed.
func TestBuffering(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var turn llmfake.Turn
		for i := range 60 {
			turn.Chunks = append(turn.Chunks, llmfake.Chunk{Text: fmt.Sprintf("This is sentence number %d of the story. ", i)})
		}
		b := newBench(t, asrfake.New(asrfake.Say("Tell me a story")), llmfake.New(turn), ttsfake.New(ttsfake.Script{PerChar: 50 * ms}))
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.started(1)
		time.Sleep(time.Second)
		written := 0
		for _, s := range b.tts.Sessions() {
			written += len(s.Texts())
		}
		require.Less(t, written, 12)
		time.Sleep(3 * time.Minute)
		require.Equal(t, 60, strings.Count(b.script(), "assistant:"))
		b.close()
	})
}

func TestGap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("Tell me a story")), llmfake.New(llmfake.Turn{Chunks: []llmfake.Chunk{
			{Text: "Let me think about it. "}, {Text: "Now I know what to say.", DelayMS: 6000},
		}}), nil)
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.stopped(1)
		require.Equal(t, 1, b.count(isStart), "a gap does not end the reply")
		require.Contains(t, b.script(), "assistant: Now I know what to say.\nstop\n")
		b.close()
	})
}

// End of utterance without the help of the vendor.
func TestEndOfUtterance(t *testing.T) {
	partial := asrfake.Script{Steps: []asrfake.Step{
		{AfterAudio: 500 * ms, Event: asr.Event{Type: asr.Partial, Text: "Hello there"}},
		{AfterFinish: true, Event: asr.Event{Type: asr.Final, Text: "Hello there"}},
	}}
	stuck := asrfake.Script{Steps: partial.Steps[:1]}
	for name, tt := range map[string]struct {
		script asrfake.Script
		talk   func(b *bench)
		within time.Duration
	}{
		"silence":        {asrfake.Script{Steps: []asrfake.Step{partial.Steps[1]}}, func(b *bench) { b.speak(600 * ms); b.quiet(1200 * ms) }, 300 * ms},
		"vendor missing": {partial, func(b *bench) { b.speak(600 * ms); b.quiet(2400 * ms) }, 300 * ms},
		"frames stop":    {partial, func(b *bench) { b.speak(600 * ms) }, 2500 * ms},
		"no final":       {stuck, func(b *bench) { b.speak(600 * ms) }, 5500 * ms},
		"noise":          {partial, func(b *bench) { b.speak(5 * time.Second) }, 300 * ms},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := newBench(t, asrfake.New(tt.script), llmfake.New(llmfake.Text("Hi!")), nil)
				b.connect()
				b.open(core.ListenAuto)
				tt.talk(b)
				time.Sleep(tt.within)
				synctest.Wait()
				require.Contains(t, b.script(), "user: Hello there\n")
				b.stopped(1)
				b.close()
			})
		})
	}
	t.Run("too long", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			b := newBench(t, asrfake.New(asrfake.Say("Blah blah")), llmfake.New(llmfake.Text("Hi!")), nil)
			b.connect()
			b.open(core.ListenManual)
			b.speak(31 * time.Second)
			b.stopped(1)
			b.close()
		})
	})
}

func TestIdle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(), llmfake.New(), nil)
		b.connect()
		b.open(core.ListenAuto)
		b.quiet(59 * time.Second)
		require.Empty(t, b.s.reason())
		b.quiet(2 * time.Second)
		require.Equal(t, core.ReasonFinished, b.s.reason())
		require.Empty(t, b.s.messages())
		b.close()
	})
}

func TestGreeting(t *testing.T) {
	greeting := func(v *SettingsValue) { v.Greeting = "Hi, I am Momo!" }
	t.Run("spoken", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			b := newBench(t, asrfake.New(asrfake.Say(""), asrfake.Say("Hello Momo")), llmfake.New(llmfake.Text("Hello!")), nil)
			b.settings.set(greeting)
			b.connect()
			b.open(core.ListenAuto)
			b.quiet(2100 * ms)
			b.stopped(1)
			require.Equal(t, "face: neutral\nstart\nassistant: Hi, I am Momo!\nstop\n", b.script())
			b.open(core.ListenAuto)
			b.say()
			b.stopped(2)
			m := b.llm.Requests()[0].Messages
			require.Equal(t, llm.RoleUser, m[0].Role)
			require.Equal(t, "Hi, I am Momo!", m[1].Text)
			b.close()
		})
	})
	t.Run("not needed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			b := newBench(t, asrfake.New(asrfake.Say("Hello Momo")), llmfake.New(llmfake.Text("Hello!")), nil)
			b.settings.set(greeting)
			b.connect()
			b.open(core.ListenAuto)
			b.say()
			b.stopped(1)
			require.NotContains(t, b.script(), "I am Momo")
			b.close()
		})
	})
}

func TestFailures(t *testing.T) {
	trouble := phraseTrouble.say("en-US")
	hello := func() *asrfake.Provider { return asrfake.New(asrfake.Say("Hello"), asrfake.Say("Hello")) }
	reply := func() *llmfake.Provider { return llmfake.New(llmfake.Text("Hi! "+story), llmfake.Text("Hi!")) }
	busy := &provider.Error{Kind: provider.KindOverloaded, Provider: "fake"}
	for name, tt := range map[string]struct {
		asr    *asrfake.Provider
		llm    *llmfake.Provider
		tts    *ttsfake.Provider
		change func(v *SettingsValue)
		want   []string
		not    string
	}{
		"asr open":     {asr: asrfake.New(asrfake.Script{OpenErr: errDown}), want: []string{trouble}},
		"asr stream":   {asr: asrfake.New(asrfake.Script{Steps: []asrfake.Step{{AfterAudio: 300 * ms, Err: errDown}}}), want: []string{trouble}},
		"asr missing":  {change: func(v *SettingsValue) { v.ASR = Vendor[asr.Provider]{Err: errNotConfigured} }, want: []string{trouble}},
		"llm missing":  {change: func(v *SettingsValue) { v.LLM = Vendor[llm.Provider]{Err: errNotConfigured} }, want: []string{"user: Hello", trouble}},
		"llm fails":    {llm: llmfake.New(llmfake.Failed(errDown)), want: []string{"user: Hello", trouble}},
		"llm retried":  {llm: llmfake.New(llmfake.Failed(busy), llmfake.Text("Hi there!")), want: []string{"Hi there!"}, not: trouble},
		"llm later":    {llm: llmfake.New(llmfake.Turn{Chunks: []llmfake.Chunk{{Text: "Well, let me see now. "}}, Err: errDown}), want: []string{"Well, let me see now.", trouble}},
		"llm slow":     {change: func(v *SettingsValue) { v.LLM.Provider = hangingLLM{} }, want: []string{trouble}},
		"llm silent":   {llm: llmfake.New(llmfake.Text("😊")), want: []string{trouble}},
		"llm declines": {llm: llmfake.New(llmfake.Declined()), want: []string{phraseDeclined.say("en-US")}},
		"tts open":     {tts: ttsfake.New(ttsfake.Script{OpenErr: errDown}), want: []string{trouble}},
		"tts missing":  {change: func(v *SettingsValue) { v.TTS = Vendor[tts.Provider]{Err: errNotConfigured} }, want: []string{trouble}},
		"tts later":    {tts: ttsfake.New(ttsfake.Script{PerChar: 50 * ms, Err: errDown, FailAt: 1}), want: []string{trouble}},
		"tts slow":     {change: func(v *SettingsValue) { v.TTS.Provider = stallingTTS{} }, want: []string{trouble}},
		"in chinese":   {llm: llmfake.New(llmfake.Failed(errDown)), change: func(v *SettingsValue) { v.Language = "zh-TW" }, want: []string{phraseTrouble.say("zh-CN")}},
		"bad words in": {asr: asrfake.New(asrfake.Say("I want to kill myself")), want: []string{phraseCare.say("en-US")}, not: "Hi!"},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				if tt.asr == nil {
					tt.asr = hello()
				}
				if tt.llm == nil {
					tt.llm = reply()
				}
				b := newBench(t, tt.asr, tt.llm, tt.tts)
				if tt.change != nil {
					b.settings.set(tt.change)
				}
				b.connect()
				b.open(core.ListenAuto)
				b.say()
				b.stopped(1)
				s := b.script()
				for _, w := range tt.want {
					require.Contains(t, s, w)
				}
				if tt.not != "" {
					require.NotContains(t, s, tt.not)
				}
				require.Less(t, b.s.messages()[len(b.s.messages())-1].at, 35*time.Second)
				b.close()
				b.wellFormed()
			})
		})
	}
	t.Run("settings", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			b := newBench(t, hello(), reply(), nil)
			b.settings.err = errors.New("database is down")
			b.connect()
			b.open(core.ListenAuto)
			b.say()
			b.stopped(1)
			require.Contains(t, b.script(), "assistant: "+trouble)
			b.settings.mu.Lock()
			b.settings.err = nil
			b.settings.mu.Unlock()
			b.open(core.ListenAuto)
			b.say()
			b.stopped(2)
			require.Contains(t, b.script(), "assistant: Hi!")
			b.close()
		})
	})
	t.Run("gives up", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			bad := asrfake.Script{OpenErr: errDown}
			b := newBench(t, asrfake.New(bad, bad, bad, bad), reply(), nil)
			b.connect()
			for i := range 3 {
				b.open(core.ListenAuto)
				b.say()
				b.stopped(i + 1)
			}
			time.Sleep(2 * time.Second)
			require.Equal(t, core.ReasonFinished, b.s.reason())
			b.close()
		})
	})
}

// Once the voice has worked, the apology is heard even without the vendor.
func TestKeptApology(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("Hello"), asrfake.Say("Hello")), llmfake.New(llmfake.Text("Hi!"), llmfake.Text("Hi!")), nil)
		b.d.Config.SettingsMaxAge = time.Second
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.stopped(1)
		b.settings.set(func(v *SettingsValue) { v.TTS.Provider = ttsfake.New(ttsfake.Script{OpenErr: errDown}) })
		time.Sleep(2 * time.Second)
		b.open(core.ListenAuto)
		n := b.count(isFrame)
		b.say()
		b.stopped(2)
		require.Contains(t, b.script(), phraseTrouble.say("en-US"))
		require.Greater(t, b.count(isFrame), n+20)
		b.close()
	})
}

type fakeTools struct {
	list  []Tool
	call  func(ctx context.Context, c llm.ToolCall) (string, error)
	calls atomic.Int32
}

func (f *fakeTools) List(context.Context, capability.Session) ([]Tool, error) { return f.list, nil }
func (f *fakeTools) Call(ctx context.Context, _ capability.Session, c llm.ToolCall) (string, error) {
	f.calls.Add(1)
	return f.call(ctx, c)
}

func tool(name string, adult bool) Tool {
	return Tool{Tool: llm.Tool{Name: name, InputSchema: json.RawMessage(`{"type":"object"}`)}, AdultOnly: adult}
}

func TestTools(t *testing.T) {
	run := func(t *testing.T, tools *fakeTools, l *llmfake.Provider, check func(b *bench)) {
		synctest.Test(t, func(t *testing.T) {
			b := newBench(t, asrfake.New(asrfake.Say("Light on")), l, nil)
			b.d.Tools = tools
			b.connect()
			b.open(core.ListenAuto)
			b.say()
			b.stopped(1)
			b.close()
			check(b)
		})
	}
	light := llm.ToolCall{ID: "1", Name: "light", Arguments: json.RawMessage(`{"on":true}`)}
	ok := func(context.Context, llm.ToolCall) (string, error) { return "done", nil }

	t.Run("used", func(t *testing.T) {
		tools := &fakeTools{list: []Tool{tool("light", false), tool("shop", true)}, call: ok}
		run(t, tools, llmfake.New(llmfake.Calls(light), llmfake.Text("The light is on.")), func(b *bench) {
			req := b.llm.Requests()
			require.Len(t, req[0].Tools, 1, "nobody is known to be an adult")
			last := req[1].Messages[len(req[1].Messages)-1]
			require.Equal(t, []llm.ToolResult{{CallID: "1", Content: "done"}}, last.ToolResults)
			require.Contains(t, b.script(), "assistant: The light is on.")
			require.Equal(t, []string{"done"}, b.archive.texts(chatmessage.RoleTool))
		})
	})
	t.Run("fails", func(t *testing.T) {
		tools := &fakeTools{list: []Tool{tool("light", false)}, call: func(ctx context.Context, c llm.ToolCall) (string, error) {
			switch c.ID {
			case "1":
				panic("oops")
			case "2":
				<-ctx.Done()
				return "", ctx.Err()
			}
			return strings.Repeat("é", maxToolResult), nil
		}}
		calls := []llm.ToolCall{{ID: "1", Name: "light"}, {ID: "2", Name: "light"}, {ID: "3", Name: "light"}, {ID: "4", Name: "unknown"}}
		run(t, tools, llmfake.New(llmfake.Calls(calls...), llmfake.Text("Sorry about that.")), func(b *bench) {
			res := b.llm.Requests()[1].Messages[1+1].ToolResults
			require.Len(t, res, 4)
			require.Contains(t, res[0].Content, "failed")
			require.Contains(t, res[1].Content, "in time")
			require.LessOrEqual(t, len(res[2].Content), maxToolResult+3)
			require.Contains(t, res[3].Content, "no such tool")
			require.Empty(t, b.s.reason())
		})
	})
	t.Run("endless", func(t *testing.T) {
		tools := &fakeTools{list: []Tool{tool("light", false)}, call: ok}
		l := llmfake.New(llmfake.Calls(light))
		l.Repeat = true
		run(t, tools, l, func(b *bench) {
			require.EqualValues(t, maxRounds, tools.calls.Load())
			require.Contains(t, b.script(), phraseTrouble.say("en-US"))
		})
	})
}

func TestToolInterrupted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("Light on")), llmfake.New(llmfake.Calls(llm.ToolCall{ID: "1", Name: "light"})), nil)
		ended := false
		b.d.Tools = &fakeTools{list: []Tool{tool("light", false)}, call: func(ctx context.Context, _ llm.ToolCall) (string, error) {
			<-ctx.Done()
			ended = true
			return "", ctx.Err()
		}}
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.until("the model", func() bool { return len(b.llm.Requests()) == 1 })
		time.Sleep(time.Second)
		b.handle(core.MediaAbort{})
		synctest.Wait()
		require.True(t, ended)
		b.close()
	})
}

func TestReplyModeration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("Tell me something"), asrfake.Say("And now?")),
			llmfake.New(llmfake.Text("Here is a nice little story. ", "Go and watch porn now. ", "The end of it."), llmfake.Text("Hi!")), nil)
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.stopped(1)
		require.NotContains(t, b.script(), "porn")
		require.NotContains(t, b.script(), "The end")
		require.Contains(t, b.script(), phraseDeflect.say("en-US"))
		b.open(core.ListenAuto)
		b.say()
		b.stopped(2)
		require.Len(t, b.llm.Requests()[1].Messages, 1, "the blocked turn is forgotten")
		b.close()
	})
}

// A slow database is noticed by nobody, and nothing is lost.
func TestSlowArchive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("One"), asrfake.Say("Two")), llmfake.New(llmfake.Text("Hi!"), llmfake.Text("Hi!")), nil)
		b.archive.delay, b.archive.failures = 2*time.Second, 1
		b.connect()
		for i := range 2 {
			b.open(core.ListenAuto)
			b.say()
			b.stopped(i + 1)
		}
		require.Less(t, b.s.messages()[len(b.s.messages())-1].at, 9*time.Second)
		b.close()
		require.Equal(t, []string{"One", "Two"}, b.archive.texts(chatmessage.RoleUser))
	})
}

func TestSummary(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		say, reply := []asrfake.Script{}, []llmfake.Turn{}
		for i := range 5 {
			say = append(say, asrfake.Say(fmt.Sprintf("Question %d", i)))
			reply = append(reply, llmfake.Text(fmt.Sprintf("Answer %d.", i)))
		}
		reply = append(reply, llmfake.Text("Asks many questions."), llmfake.Text("Yes."))
		b := newBench(t, asrfake.New(append(say, asrfake.Say("Really?"))...), llmfake.New(reply...), nil)
		b.d.Config.MemoryTurns = 4
		b.connect()
		for i := range 6 {
			b.open(core.ListenAuto)
			b.say()
			b.stopped(i + 1)
		}
		req := b.llm.Requests()
		require.Contains(t, req[5].Messages[0].Text, "Question 0")
		last := req[6]
		require.Contains(t, last.System, "Asks many questions.")
		require.Equal(t, "Question 3", last.Messages[0].Text)
		b.close()
		require.Equal(t, "Asks many questions.", b.archive.summary)
	})
}

func TestRecalled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("Hello")), llmfake.New(llmfake.Text("Hi!")), nil)
		b.archive.memory = Memory{Summary: "Afraid of dogs.", Recent: []Exchange{{User: "My name is Mia", Assistant: "Hi Mia!"}}}
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.stopped(1)
		r := b.llm.Requests()[0]
		require.Contains(t, r.System, "Afraid of dogs.")
		require.Equal(t, "My name is Mia", r.Messages[0].Text)
		b.close()
	})
}

// A new agent takes effect with the first turn after SettingsMaxAge.
func TestSettingsChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("One"), asrfake.Say("Zwei")), llmfake.New(llmfake.Text("Hi!"), llmfake.Text("Hallo!")), nil)
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.stopped(1)
		b.settings.set(func(v *SettingsValue) { v.AgentID, v.Persona, v.Language = uuid.New(), "You are a bear.", "de-DE" })
		time.Sleep(31 * time.Second)
		b.open(core.ListenAuto)
		b.say()
		b.stopped(2)
		r := b.llm.Requests()[1]
		require.Contains(t, r.System, "bear")
		require.Contains(t, r.System, "German")
		require.Len(t, r.Messages, 1, "the bear does not know what the rabbit was told")
		// Recognition starts before the new settings are read, so it follows one
		// utterance later.
		b.open(core.ListenAuto)
		b.say()
		require.Equal(t, "de-DE", b.asr.Sessions()[2].Options.Language)
		b.close()
		require.Len(t, b.archive.chats, 2)
	})
}

// Whatever happens at whatever moment, everything ends and the device sees a
// proper sequence of messages.
func TestChaos(t *testing.T) {
	rounds := 60
	if testing.Short() {
		rounds = 10
	}
	for seed := range rounds {
		synctest.Test(t, func(t *testing.T) {
			r := rand.New(rand.NewPCG(uint64(seed), 7))
			var says []asrfake.Script
			for i := range 40 {
				switch r.IntN(5) {
				case 0:
					says = append(says, asrfake.Script{OpenErr: errDown})
				case 1:
					says = append(says, asrfake.Say(fmt.Sprintf("Question %d", i)))
				default:
					says = append(says, asrfake.SayAndStop(fmt.Sprintf("Question %d", i), 600*ms))
				}
			}
			l := llmfake.New(
				llmfake.Turn{Chunks: []llmfake.Chunk{{Text: "Well. ", DelayMS: 200}, {Text: story, DelayMS: 400}}},
				llmfake.Calls(llm.ToolCall{ID: "1", Name: "light"}), llmfake.Failed(errDown), llmfake.Declined(), llmfake.Text(story))
			l.Repeat = true
			b := newBench(t, asrfake.New(says...), l, ttsfake.New(ttsfake.Script{PerChar: 40 * ms, Delay: 150 * ms, ChunkDelay: time.Duration(r.IntN(100)) * ms}))
			b.d.Tools = &fakeTools{list: []Tool{tool("light", false)}, call: func(ctx context.Context, _ llm.ToolCall) (string, error) {
				select {
				case <-time.After(300 * ms):
					return "ok", nil
				case <-ctx.Done():
					return "", ctx.Err()
				}
			}}
			b.d.Embedder = speakerfake.New(speakerfake.Answer{Vector: mom.Vector, Delay: 400 * ms}, tooSlow, stranger, speakerfake.Answer{Err: errDown}, isMia)
			b.d.Members, b.d.Observer = family{mom, mia}, &observer{delay: 100 * ms}
			b.d.Locks = lock([]speaker.Lock{speaker.LockOff, speaker.LockSoft, speaker.LockStrict}[r.IntN(3)])
			b.s.gateway = r.IntN(3)
			b.connect()
			modes := []core.ListenMode{core.ListenAuto, core.ListenManual, core.ListenRealtime}
			for range 25 {
				switch r.IntN(6) {
				case 0:
					b.handle(core.MediaAbort{})
				case 1:
					b.handle(core.MediaOpen{Direction: core.Up, Mode: modes[r.IntN(3)]})
				case 2:
					b.handle(core.MediaClose{Direction: core.Up})
				case 3:
					b.say()
				case 4:
					b.speak(time.Duration(r.IntN(1000)) * ms)
				case 5:
					time.Sleep(time.Duration(r.IntN(3000)) * ms)
				}
			}
			b.cancel()
			b.c.Close()
			n := len(b.s.messages())
			for _, s := range b.tts.Sessions() {
				require.True(t, s.Closed(), "seed %d", seed)
			}
			for _, s := range b.asr.Sessions() {
				require.True(t, s.Closed(), "seed %d", seed)
			}
			time.Sleep(time.Minute)
			require.Len(t, b.s.messages(), n, "seed %d", seed)
			playing := false
			for _, m := range b.s.messages() {
				switch {
				case isStart(m.Message):
					require.False(t, playing, "seed %d", seed)
					playing = true
				case isStop(m.Message), isFrame(m.Message):
					require.True(t, playing, "seed %d", seed)
					playing = isFrame(m.Message)
				}
			}
		})
	}
}

func TestCatalogue(t *testing.T) {
	require.Len(t, catalogue, len(catalogueTags))
	for _, tag := range catalogueTags {
		for p, s := range catalogue[tag.String()] {
			require.NotEmpty(t, s, "%s %d", tag, p)
			rest, found, ok := scripted("Well. " + s)
			if phrase(p) == phraseAwake {
				require.False(t, ok, "it is never stored, so a model's words stay the model's")
				continue
			}
			require.True(t, ok)
			require.Equal(t, "Well.", rest)
			require.Equal(t, phrase(p), found)
		}
	}
	require.Equal(t, phraseTrouble.say("en-US"), phraseTrouble.say("fr-FR"))
	require.Equal(t, phraseTrouble.say("zh-CN"), phraseTrouble.say("zh"))
}

// wake does what the firmware does when it hears its wake word: audio, detect,
// and listening at once.
func (b *bench) wake(mode core.ListenMode) {
	for range 8 {
		b.handle(core.MediaFrame{Payload: voiced})
	}
	b.handle(core.WakeWord{Text: "hi there"})
	b.open(mode)
}

func TestWakeWord(t *testing.T) {
	awake := phraseAwake.say("en-US")
	for name, tt := range map[string]struct {
		change func(v *SettingsValue)
		want   string
	}{
		"phrase":   {func(*SettingsValue) {}, awake},
		"greeting": {func(v *SettingsValue) { v.Greeting = "Hi, I am Momo!" }, "Hi, I am Momo!"},
		"language": {func(v *SettingsValue) { v.Language = "zh-CN" }, phraseAwake.say("zh-CN")},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := newBench(t, asrfake.New(asrfake.Say(""), asrfake.Say("Hello Momo")), llmfake.New(llmfake.Text("Hello!")), nil)
				b.settings.set(tt.change)
				b.connect()
				b.wake(core.ListenAuto)
				b.quiet(wakeQuiet - 2*frame)
				require.Zero(t, b.count(isStart), "not before it has been quiet")
				b.quiet(4 * frame)
				b.stopped(1)
				require.Equal(t, "face: neutral\nstart\nassistant: "+tt.want+"\nstop\n", b.script())
				require.Empty(t, b.llm.Requests())
				require.EqualValues(t, 8, b.counted("aiiot_voice_wake_word_frames_dropped_total"))

				b.open(core.ListenAuto)
				b.say()
				b.stopped(2)
				require.Len(t, b.llm.Requests()[0].Messages, 1, "the answer to the wake word is not remembered")
				b.close()
				require.Equal(t, []string{"Hello!"}, b.archive.texts(chatmessage.RoleAssistant), "nor stored")
			})
		})
	}
	t.Run("switched off", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			b := newBench(t, asrfake.New(asrfake.Say("")), llmfake.New(), nil)
			b.settings.set(func(v *SettingsValue) { v.QuietOnWake, v.Greeting = true, "Hi!" })
			b.connect()
			b.wake(core.ListenAuto)
			b.quiet(3 * time.Second)
			require.Empty(t, b.script())
			b.close()
		})
	})
	t.Run("the question follows at once", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			b := newBench(t, asrfake.New(asrfake.Say("Hello Momo")), llmfake.New(llmfake.Text("Hello!")), nil)
			b.connect()
			b.wake(core.ListenAuto)
			b.quiet(wakeQuiet - 3*frame) // it starts just before the answer is due
			b.say()
			b.stopped(1)
			require.NotContains(t, b.script(), awake)
			require.Contains(t, b.script(), "assistant: Hello!")
			b.close()
		})
	})
	t.Run("abort", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			b := newBench(t, asrfake.New(asrfake.Say(""), asrfake.Say("Hello Momo")), llmfake.New(llmfake.Text("Hello!")), nil)
			b.settings.set(func(v *SettingsValue) { v.Greeting = story })
			b.connect()
			b.wake(core.ListenAuto)
			b.quiet(wakeQuiet + 2*frame)
			b.started(1)
			b.handle(core.MediaAbort{Reason: "wake_word_detected"})
			b.stopped(1)
			b.open(core.ListenAuto)
			b.say()
			b.stopped(2)
			require.Contains(t, b.script(), "assistant: Hello!")
			b.wellFormed()
			b.close()
		})
	})
}

// counted is the value of a counter without labels.
func (b *bench) counted(name string) float64 {
	b.t.Helper()
	families, err := b.d.Metrics.(*prometheus.Registry).Gather()
	require.NoError(b.t, err)
	for _, f := range families {
		if f.GetName() == name {
			return f.GetMetric()[0].GetCounter().GetValue()
		}
	}
	b.t.Fatalf("there is no metric %s", name)
	return 0
}
