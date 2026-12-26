package voice

import (
	"context"
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	asrfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	llmfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	speakerfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
)

// quick is a bench that answers ahead of the end of speech.
func quick(t testing.TB, a *asrfake.Provider, l *llmfake.Provider) *bench {
	b := newBench(t, a, l, nil)
	b.d.Config.SpeculateSilence = 180 * ms
	b.d.Config.ConfirmSilence = 480 * ms
	b.d.Config.ConfirmSilenceComplete = 360 * ms
	b.d.Config.ConfirmSilenceUnfinished = 1200 * ms
	return b
}

func slow(chunkMS int, s string) llmfake.Turn {
	return llmfake.Turn{Chunks: []llmfake.Chunk{{Text: s, DelayMS: chunkMS}}}
}

func (b *bench) speculations(result string) float64 {
	b.t.Helper()
	families, err := b.d.Metrics.(*prometheus.Registry).Gather()
	require.NoError(b.t, err)
	var n float64
	for _, f := range families {
		if f.GetName() != "aiiot_voice_speculation_total" {
			continue
		}
		for _, m := range f.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "result" && l.GetValue() == result {
					n += m.GetCounter().GetValue()
				}
			}
		}
	}
	return n
}

// firstFrame is when the first audio left, from the start of the session.
func (b *bench) firstFrame() time.Duration {
	for _, m := range b.s.messages() {
		if isFrame(m.Message) {
			return m.at
		}
	}
	return 0
}

func TestSpeculationIsUsed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := quick(t, asrfake.New(asrfake.Say("Tell me about dogs")), llmfake.New(slow(350, "😊 Dogs bark.")))
		b.connect()
		b.open(core.ListenAuto)
		b.speak(960 * ms)
		spoke := time.Since(b.s.start) - frame // the last voiced frame
		b.quiet(1200 * ms)
		b.stopped(1)
		b.close()

		require.LessOrEqual(t, b.firstFrame()-spoke, 750*ms)
		require.Len(t, b.llm.Requests(), 1)
		require.Equal(t, "user: Tell me about dogs\nface: thinking\nface: happy\nstart\nassistant: Dogs bark.\nstop\n", b.script())
		require.Equal(t, []string{"Tell me about dogs"}, b.archive.texts(chatmessage.RoleUser))
		require.Equal(t, []string{"Dogs bark."}, b.archive.texts(chatmessage.RoleAssistant))
		require.Equal(t, 1.0, b.speculations("used"))
		require.Zero(t, b.speculations("discarded"))
		b.wellFormed()
	})
}

func TestNothingHappensBeforeTheEndIsConfirmed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		call := llm.ToolCall{ID: "1", Name: "plain", Arguments: json.RawMessage(`{}`)}
		b := quick(t, asrfake.New(asrfake.Say("Switch it on")),
			llmfake.New(llmfake.Calls(call), llmfake.Text("😊 Done.")))
		b.d.Config.ConfirmSilence = 900 * ms
		b.d.Tools = deviceTools{}
		b.s.services = []core.ServiceSpec{{ID: "plain", Name: "Plain"}}
		called := 0
		b.s.call = func(context.Context, core.ServiceCall) (core.ServiceReply, error) {
			called++
			return core.ServiceReply{}, nil
		}
		b.connect()
		b.open(core.ListenAuto)
		b.speak(960 * ms)
		b.quiet(600 * ms)
		synctest.Wait()
		require.Len(t, b.llm.Requests(), 1, "the model was asked")
		require.Empty(t, b.s.messages())
		require.Zero(t, called)
		require.Empty(t, b.archive.texts(chatmessage.RoleUser))
		b.quiet(600 * ms)
		b.stopped(1)
		b.close()
		require.Equal(t, 1, called)
		require.Len(t, b.llm.Requests(), 2)
		b.wellFormed()
	})
}

func TestSpeculationIsDiscardedWhenSpeechGoesOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := quick(t, asrfake.New(asrfake.Say("I like dogs")),
			llmfake.New(llmfake.Text("😊 First."), llmfake.Text("😊 Second.")))
		b.connect()
		b.open(core.ListenAuto)
		b.speak(960 * ms)
		b.quiet(300 * ms)
		require.Len(t, b.llm.Requests(), 1)
		require.Empty(t, b.s.messages())
		b.speak(600 * ms)
		b.quiet(900 * ms)
		b.stopped(1)
		b.close()

		require.Len(t, b.llm.Requests(), 2)
		require.NotContains(t, b.script(), "First")
		require.Contains(t, b.script(), "assistant: Second.")
		require.Equal(t, []string{"Second."}, b.archive.texts(chatmessage.RoleAssistant))
		require.Equal(t, 1.0, b.speculations("discarded"))
		require.Equal(t, 1.0, b.speculations("used"))
		require.Positive(t, b.archive.usage.SynthesizedCharacters)
		b.wellFormed()
	})
}

func TestSpeculationIsDiscardedWhenTheTextChanges(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := quick(t, asrfake.New(asrfake.Script{Steps: []asrfake.Step{
			{AfterAudio: ms, Event: asr.Event{Type: asr.Partial, Text: "hello"}},
			{AfterFinish: true, Event: asr.Event{Type: asr.Final, Text: "goodbye"}},
		}}), llmfake.New(llmfake.Text("😊 Hi."), llmfake.Text("😊 Bye.")))
		b.connect()
		b.open(core.ListenAuto)
		b.speak(960 * ms)
		b.quiet(1200 * ms)
		b.stopped(1)
		b.close()

		req := b.llm.Requests()
		require.Len(t, req, 2)
		require.Equal(t, "goodbye", req[1].Messages[len(req[1].Messages)-1].Text)
		require.NotContains(t, b.script(), "Hi.")
		require.Contains(t, b.script(), "assistant: Bye.")
		require.Equal(t, 1.0, b.speculations("discarded"))
		require.Equal(t, 1.0, b.speculations("none"))
	})
}

func TestAtMostTwoAttempts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := quick(t, asrfake.New(asrfake.Say("I like dogs")), llmfake.New(
			llmfake.Text("😊 One."), llmfake.Text("😊 Two."), llmfake.Text("😊 Three.")))
		b.connect()
		b.open(core.ListenAuto)
		for range 4 {
			b.speak(600 * ms)
			b.quiet(300 * ms)
		}
		b.quiet(900 * ms)
		b.stopped(1)
		b.close()
		require.Len(t, b.llm.Requests(), 3)
		require.Equal(t, 2.0, b.speculations("discarded"))
		require.Equal(t, 1.0, b.speculations("none"))
	})
}

func TestUnfinishedTextWaitsLonger(t *testing.T) {
	for _, vendorEnds := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			script := asrfake.Say("I want to go and")
			if vendorEnds {
				script = asrfake.SayAndStop("I want to go and", 1200*ms)
			}
			b := quick(t, asrfake.New(script), llmfake.New(llmfake.Text("😊 Where?")))
			b.connect()
			b.open(core.ListenAuto)
			b.speak(960 * ms)
			b.quiet(840 * ms)
			require.Empty(t, b.s.messages())
			require.Empty(t, b.llm.Requests(), "no speculation about half a sentence")
			b.quiet(600 * ms)
			b.stopped(1)
			b.close()
			require.Len(t, b.llm.Requests(), 1)
		})
	}
}

func TestNoSpeculation(t *testing.T) {
	for name, change := range map[string]func(b *bench){
		"agent": func(b *bench) { b.settings.value.NoInstantReply = true },
		"off":   func(b *bench) { b.d.Config.SpeculateSilence = 0 },
		// Nothing is made ahead for a voice that the lock would not let pass.
		"lock": func(b *bench) {
			b.d.Embedder = speakerfake.New(stranger)
			b.d.Members = family{mom, mia}
			b.d.Locks = lock(speaker.LockStrict)
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := quick(t, asrfake.New(asrfake.Say("Hello there")), llmfake.New(llmfake.Text("😊 Hi.")))
				change(b)
				b.connect()
				b.open(core.ListenAuto)
				b.speak(1200 * ms)
				b.quiet(240 * ms)
				require.Empty(t, b.llm.Requests())
				b.quiet(900 * ms)
				if name != "lock" {
					b.stopped(1)
				}
				b.close()
				if name == "lock" {
					require.Empty(t, b.llm.Requests())
				} else {
					require.Len(t, b.llm.Requests(), 1)
				}
				require.Zero(t, b.speculations("used"))
			})
		})
	}
}

// A child who goes on while the answer is being made has asked one question.
func TestGoingOnIsOneQuestion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := quick(t, asrfake.New(asrfake.Say("I saw a dog"), asrfake.Say("in the park")), llmfake.New(
			slow(2000, "😊 Nice."), slow(2000, "😊 Nice."), llmfake.Text("😊 A park dog.")))
		b.connect()
		b.open(core.ListenAuto)
		b.speak(960 * ms)
		b.quiet(720 * ms)
		b.speak(960 * ms)
		b.quiet(1200 * ms)
		b.stopped(1)
		b.close()

		req := b.llm.Requests()
		last := req[len(req)-1].Messages
		require.Len(t, last, 1)
		require.Equal(t, "I saw a dog in the park", last[0].Text)
		b.wellFormed()
	})
}
