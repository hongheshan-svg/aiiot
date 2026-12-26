package voice

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	asrfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	llmfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/moderation"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	speakerfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
)

// revised is a recogniser whose final text differs from what it said first.
func revised(partial, final string) asrfake.Script {
	return asrfake.Script{Steps: []asrfake.Step{
		{AfterAudio: ms, Event: asr.Event{Type: asr.Partial, Text: partial}},
		{AfterFinish: true, Event: asr.Event{Type: asr.Final, Text: final}},
	}}
}

func lastSaid(r llm.Request) string { return r.Messages[len(r.Messages)-1].Text }

// refusing blocks what is heard with an exclamation mark.
type refusing struct{ moderation.Moderator }

func (r refusing) Check(ctx context.Context, q moderation.Request) (moderation.Verdict, error) {
	if q.Direction == moderation.Heard && strings.Contains(q.Text, "!") {
		return moderation.Verdict{Blocked: true, Category: moderation.SelfHarm}, nil
	}
	return r.Moderator.Check(ctx, q)
}

// The final text is moderated before anything of an answer made ahead is let
// out, and texts that only look alike are not the same.
func TestFinalTextIsModerated(t *testing.T) {
	care := phraseCare.say("en-US")
	for name, c := range map[string]struct {
		partial, final string
		want           string
		refuse         bool
	}{
		"word boundary":    {partial: "kill my self", final: "kill myself", want: care},
		"only the meaning": {partial: "stay here", final: "stay here!", want: care, refuse: true},
		"decimal point":    {partial: "what is 35", final: "what is 3.5", want: "Two."},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := quick(t, asrfake.New(revised(c.partial, c.final)),
					llmfake.New(llmfake.Text("😊 One."), llmfake.Text("😊 Two.")))
				if c.refuse {
					b.d.Moderator = refusing{b.d.Moderator}
				}
				b.connect()
				b.open(core.ListenAuto)
				b.speak(960 * ms)
				b.quiet(1200 * ms)
				b.stopped(1)
				b.close()
				require.Contains(t, b.script(), "assistant: "+c.want)
				require.NotContains(t, b.script(), "One.")
				require.Zero(t, b.speculations("used"))
			})
		})
	}
}

func TestStale(t *testing.T) {
	is := func(m speaker.Member) person {
		return person{Result: speaker.Result{Status: speaker.Identified, Member: m}}
	}
	unknown := person{Result: speaker.Result{Status: speaker.Unknown}}
	require.False(t, stale(is(mia), is(mia)))
	require.True(t, stale(is(mia), unknown))
	require.True(t, stale(is(mia), nobody))
	require.True(t, stale(is(mia), is(mom)))
	require.False(t, stale(nobody, is(mia)), "nothing personal was used")
	require.False(t, stale(unknown, nobody))
}

// While the voice is still being compared, the answer made ahead uses nothing
// that is about whoever spoke before.
func TestSpeculationUsesNoMemoryOnAGuess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := quick(t, asrfake.New(asrfake.Say("Hello"), asrfake.Say("Hello again")),
			llmfake.New(llmfake.Text("😊 Hi."), llmfake.Text("😊 Hi.")))
		b.d.Embedder = speakerfake.New(twice(isMia, speakerfake.Answer{Vector: stranger.Vector, Delay: time.Second})...)
		b.d.Members = family{mom, mia}
		b.d.Locks = lock(speaker.LockOff)
		b.connect()
		for i := range 2 {
			b.open(core.ListenAuto)
			b.speak(1200 * ms)
			b.quiet(1200 * ms)
			b.stopped(i + 1)
			time.Sleep(10 * time.Second)
		}
		b.close()
		r := b.llm.Requests()
		require.Len(t, r, 2)
		require.Contains(t, r[0].System, "Mia, a child of the family, is speaking")
		require.NotContains(t, r[1].System, "Mia")
		require.NotContains(t, r[1].System, "What you remember about")
		require.Equal(t, "Hello again", lastSaid(r[1]))
		require.Equal(t, 2.0, b.speculations("used"))
	})
}

// A question that was cut off is forgotten when the device gives up.
func TestAbortForgetsTheCutOffQuestion(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := quick(t, asrfake.New(asrfake.Say("I saw a dog"), asrfake.Say("in the park"), asrfake.Say("What is a cat")),
			llmfake.New(slow(2000, "😊 Nice."), slow(2000, "😊 Nice."), slow(2000, "😊 Nice."), llmfake.Text("😊 A cat.")))
		b.connect()
		b.open(core.ListenAuto)
		b.speak(960 * ms)
		b.quiet(720 * ms)
		b.speak(600 * ms) // goes on, and the answer is cut off
		b.handle(core.MediaAbort{})
		b.open(core.ListenAuto)
		b.speak(960 * ms)
		b.quiet(1200 * ms)
		time.Sleep(5 * time.Second)
		b.close()
		r := b.llm.Requests()
		require.NotContains(t, lastSaid(r[len(r)-1]), "dog")
		require.NotContains(t, lastSaid(r[len(r)-1]), "park")
	})
}

// Characters synthesised for a discarded answer are counted as wasted also when
// the synthesis had finished before.
func TestWastedAfterSynthesisFinished(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := quick(t, asrfake.New(asrfake.Say("I like dogs")),
			llmfake.New(llmfake.Text("😊 First."), llmfake.Text("😊 Second.")))
		b.connect()
		b.open(core.ListenAuto)
		b.speak(960 * ms)
		b.quiet(420 * ms)
		b.speak(600 * ms)
		b.quiet(1200 * ms)
		b.stopped(1)
		b.close()
		require.Equal(t, float64(len("First.")), b.counted("aiiot_voice_speculation_wasted_characters_total"))
	})
}

// Whoever began to speak may not be who finished: before an adult-only tool the
// whole utterance is compared.
func TestAdultOnlyToolsHearTheWholeUtterance(t *testing.T) {
	for name, c := range map[string]struct {
		whole speakerfake.Answer
		calls int
	}{"same adult": {isMom, 1}, "a child": {isMia, 0}, "a stranger": {stranger, 0}} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tools := &fakeTools{list: []Tool{tool("shop", true)}, call: func(context.Context, llm.ToolCall) (string, error) { return "bought", nil }}
				b := newBench(t, asrfake.New(asrfake.Say("Buy some toys")),
					llmfake.New(llmfake.Calls(llm.ToolCall{ID: "1", Name: "shop"}), llmfake.Text("All right.")), nil)
				embedder := speakerfake.New(isMom, c.whole)
				b.d.Embedder, b.d.Members, b.d.Locks, b.d.Tools = embedder, family{mom, mia}, lock(speaker.LockOff), tools
				b.connect()
				b.open(core.ListenAuto)
				b.speak(1380 * ms)
				b.quiet(1200 * ms)
				time.Sleep(10 * time.Second)
				b.close()
				require.EqualValues(t, c.calls, tools.calls.Load())
				require.Len(t, embedder.Calls(), 2)
			})
		})
	}
}

// What cannot be measured is counted.
func TestUnmeasuredTurnsAreCounted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := quick(t, asrfake.New(asrfake.SayAndStop("Hello there", 600*ms), asrfake.Say("I want to kill time")),
			llmfake.New(llmfake.Text("😊 Hi."), llmfake.Turn{Err: context.Canceled}))
		b.connect()
		b.open(core.ListenAuto)
		b.quiet(1800 * ms) // the recogniser hears what we do not
		b.stopped(1)
		b.close()
		require.Equal(t, 1.0, b.unmeasured("no_voice"))
		require.Zero(t, b.observed("aiiot_voice_first_sound_seconds"))
	})
	synctest.Test(t, func(t *testing.T) {
		b := quick(t, asrfake.New(asrfake.Say("Hello there")), llmfake.New(slow(2000, "😊 Hi.")))
		b.connect()
		b.open(core.ListenAuto)
		b.speak(960 * ms)
		b.quiet(540 * ms)
		b.handle(core.MediaAbort{}) // before a sound
		time.Sleep(5 * time.Second)
		b.close()
		require.Equal(t, 1.0, b.unmeasured("no_sound"))
	})
}

func (b *bench) unmeasured(reason string) (n float64) {
	b.t.Helper()
	families, err := b.d.Metrics.(*prometheus.Registry).Gather()
	require.NoError(b.t, err)
	for _, f := range families {
		if f.GetName() != "aiiot_voice_first_sound_missing_total" {
			continue
		}
		for _, m := range f.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "reason" && l.GetValue() == reason {
					n += m.GetCounter().GetValue()
				}
			}
		}
	}
	return n
}

func (b *bench) observed(name string) (n uint64) {
	b.t.Helper()
	families, err := b.d.Metrics.(*prometheus.Registry).Gather()
	require.NoError(b.t, err)
	for _, f := range families {
		if f.GetName() == name {
			for _, m := range f.GetMetric() {
				n += m.GetHistogram().GetSampleCount()
			}
		}
	}
	return n
}

// Only what follows closely, in the same voice, stops an answer that is still
// being made.
func TestOthersDoNotCancelTheAnswer(t *testing.T) {
	t.Run("long after the question", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			b := quick(t, asrfake.New(asrfake.Say("I saw a dog"), asrfake.Say("and now the weather")),
				llmfake.New(slow(4000, "😊 Nice."), slow(4000, "😊 Nice.")))
			b.connect()
			b.open(core.ListenAuto)
			b.speak(960 * ms)
			b.quiet(2400 * ms)
			b.speak(960 * ms) // a television
			b.quiet(3 * time.Second)
			b.stopped(1)
			b.close()
			require.Contains(t, b.script(), "assistant: Nice.")
			require.NotContains(t, b.script(), "weather")
		})
	})
	t.Run("another voice", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			b := quick(t, asrfake.New(asrfake.Say("I saw a dog"), asrfake.Say("and now the weather")),
				llmfake.New(slow(4000, "😊 Nice."), slow(4000, "😊 Nice.")))
			b.d.Embedder = speakerfake.New(twice(isMia, stranger)...)
			b.d.Members = family{mom, mia}
			b.d.Locks = lock(speaker.LockOff)
			b.connect()
			b.open(core.ListenAuto)
			b.speak(1200 * ms)
			b.quiet(720 * ms)
			b.speak(1200 * ms)
			b.quiet(5 * time.Second)
			b.stopped(1)
			b.close()
			require.Contains(t, b.script(), "assistant: Nice.")
			require.NotContains(t, b.script(), "weather")
		})
	})
}

// Also an answer that was not made ahead holds nothing about the previous
// speaker while the voice is still being compared: no name, no memory.
func TestPendingSpeakerIsNobody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("Hello"), asrfake.Say("Hello again")),
			llmfake.New(llmfake.Text("😊 Hi."), llmfake.Text("😊 Hi.")), nil)
		b.d.Embedder = speakerfake.New(twice(isMia, speakerfake.Answer{Vector: stranger.Vector, Delay: 8 * time.Second})...)
		b.d.Members = family{mom, mia}
		b.d.Locks = lock(speaker.LockOff)
		b.connect()
		for i := range 2 {
			b.open(core.ListenAuto)
			b.speak(1200 * ms)
			b.quiet(1200 * ms)
			b.stopped(i + 1)
			time.Sleep(10 * time.Second)
		}
		b.close()
		r := b.llm.Requests()
		require.Len(t, r, 2)
		require.Contains(t, r[0].System, "Mia, a child of the family, is speaking")
		require.NotContains(t, r[1].System, "Mia")
		require.NotContains(t, r[1].System, "What you remember about")
		require.Contains(t, r[1].System, "most likely talking to a young child")
		require.Equal(t, "Hello again", lastSaid(r[1]))
	})
}
