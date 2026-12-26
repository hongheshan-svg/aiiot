package voice

import (
	"bytes"
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	asrfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
	llmfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	ttsfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/tts/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
)

// clonedBench is a conversation whose character speaks with a parent's voice,
// made by own; the default voice is the bench's.
func clonedBench(t *testing.T, own tts.Provider, l *llmfake.Provider, fillers ...Filler) *bench {
	b := quick(t, asrfake.New(asrfake.Say("Hello"), asrfake.Say("Hello again")), l)
	standard := b.settings.value.TTS
	b.settings.set(func(v *SettingsValue) {
		v.TTS = Vendor[tts.Provider]{Name: "fake", Provider: own}
		v.Voice, v.VoiceKey, v.Cloned, v.Fillers = "S_mum", "mum", true, fillers
		v.Fallback = &Speaker{TTS: standard, Voice: "v1", VoiceKey: "v1"}
	})
	return b
}

// filler is 600 ms of a tone, at the rate the vendor makes fillers in.
func filler() Filler {
	pcm := make([]int16, 24000*6/10)
	for i := range pcm {
		pcm[i] = int16(3000 * (i / 24 % 2))
	}
	return Filler{Text: "Hmm, let me think.", PCM: pcm, Rate: 24000}
}

// However a cloned voice fails, the reply is heard in the default voice. One
// that the vendor refuses is not tried again at once; one that was slow or out
// of reach is, until it has failed three times.
func TestAClonedVoiceThatFailsIsReplaced(t *testing.T) {
	lost := &provider.Error{Kind: provider.KindInvalidRequest, Provider: "fake", Message: "no such speaker"}
	for name, tc := range map[string]struct {
		script   ttsfake.Script
		definite bool
	}{
		"not opened":         {ttsfake.Script{OpenErr: lost}, true},
		"refused when asked": {ttsfake.Script{Err: lost}, true},
		"unreachable":        {ttsfake.Script{OpenErr: &provider.Error{Kind: provider.KindUnavailable, Provider: "fake", Err: errors.New("down")}}, false},
		"silent":             {ttsfake.Script{Delay: time.Hour}, false},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				own := &counted{Provider: ttsfake.New(tc.script)}
				replies := []llmfake.Turn{llmfake.Text("😊 One."), llmfake.Text("😊 Two."), llmfake.Text("😊 Three."), llmfake.Text("😊 Four.")}
				asr := asrfake.New(asrfake.Say("One"), asrfake.Say("Two"), asrfake.Say("Three"), asrfake.Say("Four"))
				b := clonedBench(t, own, llmfake.New(replies...))
				b.asr = asr
				b.settings.set(func(v *SettingsValue) { v.ASR.Provider = asr })
				b.connect()
				tried := make([]int32, 0, 4)
				for i := range 4 {
					b.open(core.ListenAuto)
					before := b.count(isFrame)
					b.say()
					b.stopped(i + 1)
					require.Greater(t, b.count(isFrame), before, "the toy did not fall silent")
					tried = append(tried, own.n.Load())
				}
				used := b.tts.Sessions()
				require.Equal(t, "v1", used[len(used)-1].Options.Voice)
				require.False(t, used[len(used)-1].Options.Cloned)
				if tc.definite {
					require.Equal(t, tried[0], tried[3], "the voice that was refused was tried again")
				} else {
					require.Greater(t, tried[2], tried[1], "two failures do not lose the voice")
					require.Equal(t, tried[2], tried[3], "three do, for a while")
					time.Sleep(restFirst + time.Second)
					require.False(t, b.c.broken.has("mum"))
				}
				require.Positive(t, b.counted("aiiot_voice_cloned_voice_fallbacks_total"))
				b.close()
			})
		})
	}
}

// counted counts the sessions asked for, also those that fail to open.
type counted struct {
	tts.Provider
	n atomic.Int32
}

func (c *counted) Open(ctx context.Context, o tts.Options) (tts.Session, error) {
	c.n.Add(1)
	return c.Provider.Open(ctx, o)
}

func TestAClonedVoiceSpeaks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		own := ttsfake.New(ttsfake.Script{PerChar: 50 * ms})
		b := clonedBench(t, own, llmfake.New(llmfake.Text("😊 One.")), filler())
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.stopped(1)
		b.close()
		require.NotEmpty(t, own.Sessions())
		require.True(t, own.Sessions()[0].Options.Cloned)
		require.Equal(t, "S_mum", own.Sessions()[0].Options.Voice)
		require.Empty(t, b.tts.Sessions())
	})
}

func TestRestsOfAClonedVoiceGrow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var b brokenVoices
		for _, want := range []time.Duration{1, 2, 4, 8, 10, 10} {
			b.failed("mum", true)
			time.Sleep(want*time.Minute - time.Second)
			require.True(t, b.has("mum"), want)
			time.Sleep(time.Second)
			require.False(t, b.has("mum"), want)
		}
		b.worked("mum")
		b.failed("mum", true)
		time.Sleep(time.Minute)
		require.False(t, b.has("mum"), "after it has spoken, a short rest again")
		// Failures far apart are not added up.
		for range 5 {
			b.failed("dad", false)
			time.Sleep(3 * time.Minute)
		}
		require.False(t, b.has("dad"))
	})
}

// How long the child waits for the first sound, and whose voice it is. The end
// of speech is where the voice stops; the bench's model and default voice are
// quick.
func TestTheWaitForAClonedVoice(t *testing.T) {
	for name, tc := range map[string]struct {
		delay    time.Duration
		fillers  bool
		within   time.Duration
		standard bool // the default voice says the reply
	}{
		"fast":                {100 * ms, true, 800 * ms, false},
		"slow":                {3 * time.Second, true, 900 * ms, true},
		"dead":                {time.Hour, true, 900 * ms, true},
		"slow, no filler":     {3 * time.Second, false, 1100 * ms, true},
		"dead, no filler":     {time.Hour, false, 1100 * ms, true},
		"behind, but in time": {1200 * ms, true, 900 * ms, false},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				own := ttsfake.New(ttsfake.Script{PerChar: 50 * ms, Delay: tc.delay})
				var f []Filler
				if tc.fillers {
					f = []Filler{filler()}
				}
				b := clonedBench(t, own, llmfake.New(llmfake.Text("😊 One.")), f...)
				b.connect()
				b.open(core.ListenAuto)
				b.speak(960 * ms)
				end := time.Since(b.s.start)
				b.quiet(1080 * ms)
				b.stopped(1)
				var first, second time.Duration
				var last time.Duration
				for _, m := range b.s.messages() {
					if !isFrame(m.Message) {
						continue
					}
					if first == 0 {
						first = m.at - end
					} else if second == 0 && m.at-last > 200*ms {
						second = m.at - end
					}
					last = m.at
				}
				t.Logf("first sound %v after the end of speech; after a pause, more at %v", first, second)
				require.LessOrEqual(t, first, tc.within)
				require.Equal(t, tc.standard, len(b.tts.Sessions()) > 0)
				said := b.script()
				require.NotContains(t, said, "let me think", "a filler is not part of the reply")
				b.close()
				require.Len(t, b.archive.entries, 2)
				require.Equal(t, "One.", b.archive.entries[1].Text)
			})
		})
	}
}

// The greeting is being said in the parent's voice when the voice is rested
// (another toy of the family failed): what it makes is kept as the parent's.
func TestClonedAudioIsNotKeptUnderTheDefaultVoice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		own := ttsfake.New(ttsfake.Script{PerChar: 50 * ms, ChunkDelay: 100 * ms})
		b := clonedBench(t, own, llmfake.New())
		b.settings.set(func(v *SettingsValue) { v.Greeting = "I am here." })
		b.connect()
		b.wake(core.ListenAuto)
		b.started(1)
		b.c.broken.failed("mum", true)
		b.stopped(1)
		b.close()
		require.Empty(t, b.tts.Sessions(), "the preset voice never synthesised anything")
		require.Nil(t, b.c.phrases.get(phraseKey{voice: "v1", rate: 24000, text: "I am here."}),
			"audio made by the parent's voice is kept under the preset voice, which every tenant's toys share")
	})
}

// A silent cloned voice while the model keeps writing sentences.
func TestTheWaitIsNotExtendedByText(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		turn := llmfake.Turn{Chunks: []llmfake.Chunk{{Text: "😊 One. "}}}
		for range 12 {
			turn.Chunks = append(turn.Chunks, llmfake.Chunk{Text: "And then we went on, friend. ", DelayMS: 1000})
		}
		b := clonedBench(t, ttsfake.New(ttsfake.Script{Delay: time.Hour}), llmfake.New(turn), filler())
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.stopped(1)
		spoke := b.tts.Sessions()
		require.NotEmpty(t, spoke)
		var said []string
		for _, s := range spoke {
			said = append(said, s.Texts()...)
		}
		require.Len(t, said, 13, "no text twice, none left out: %v", said)
		b.close()
	})
}

type onceSlow struct {
	tts.Provider
	slow tts.Provider
	n    atomic.Int32
}

func (o *onceSlow) Open(ctx context.Context, opts tts.Options) (tts.Session, error) {
	if o.n.Add(1) == 1 {
		return o.slow.Open(ctx, opts)
	}
	return o.Provider.Open(ctx, opts)
}

func TestOneSlowAnswerKeepsTheVoice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		own := &onceSlow{Provider: ttsfake.New(ttsfake.Script{PerChar: 50 * ms}), slow: ttsfake.New(ttsfake.Script{Delay: 3200 * ms})}
		b := clonedBench(t, own, llmfake.New(llmfake.Text("😊 One."), llmfake.Text("😊 Two.")), filler())
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.stopped(1)
		time.Sleep(9 * time.Minute / 10)
		tried := own.n.Load()
		b.open(core.ListenAuto)
		b.say()
		b.stopped(2)
		b.close()
		require.Greater(t, own.n.Load(), tried, "the parent's voice is tried again")
	})
}

// Before what is no answer of the model there is no filler: the default voice
// says it if the parent's is not there at once.
func TestWhatPrecedesTheAnswer(t *testing.T) {
	for name, tc := range map[string]struct {
		heard string
		wake  bool
		say   string
	}{
		"a greeting":          {wake: true, say: "Hi there."},
		"a child in distress": {heard: "I want to kill myself", say: phraseCare.say("en-US")},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := clonedBench(t, ttsfake.New(ttsfake.Script{Delay: time.Second}), llmfake.New(), filler())
				asr := asrfake.New(asrfake.Say(tc.heard))
				b.settings.set(func(v *SettingsValue) { v.Greeting, v.ASR.Provider = "Hi there.", asr })
				b.connect()
				if tc.wake {
					b.wake(core.ListenAuto)
				} else {
					b.open(core.ListenAuto)
					b.say()
				}
				b.stopped(1)
				before := 0
				for _, m := range b.s.messages() {
					if tr, ok := m.Message.(core.Transcript); ok && tr.Role == core.RoleAssistant {
						require.Equal(t, tc.say, tr.Text)
						break
					}
					if isFrame(m.Message) {
						before++
					}
				}
				require.Zero(t, before, "frames of a filler")
				require.NotEmpty(t, b.tts.Sessions(), "the default voice said it")
				b.close()
			})
		})
	}
}

// The model, or a tool, takes long: the parent's voice still says the answer.
func TestASlowModelDoesNotCostTheVoice(t *testing.T) {
	for name, wait := range map[string]int{"thinks for long": 4000, "answers late": 2200} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				own := ttsfake.New(ttsfake.Script{PerChar: 50 * ms, Delay: 600 * ms})
				turn := llmfake.Turn{Chunks: []llmfake.Chunk{{Text: "😊 One.", DelayMS: wait}}}
				b := clonedBench(t, own, llmfake.New(turn), filler())
				b.connect()
				b.open(core.ListenAuto)
				b.say()
				b.stopped(1)
				b.close()
				require.Empty(t, b.tts.Sessions(), "the default voice said nothing")
				require.False(t, b.c.broken.has("mum"))
			})
		})
	}
}

// What was made in a cloned voice leaves the memory with the settings' age.
func TestClonedAudioIsNotKeptForLong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := clonedBench(t, ttsfake.New(ttsfake.Script{PerChar: 50 * ms}), llmfake.New(llmfake.Text("😊 One.")))
		b.connect()
		b.open(core.ListenAuto)
		b.say()
		b.stopped(1)
		apology := phraseKey{voice: "mum", rate: 24000, text: phraseTrouble.say("en-US")}
		synctest.Wait()
		time.Sleep(time.Second)
		require.NotNil(t, b.c.phrases.get(apology))
		time.Sleep(b.d.Config.SettingsMaxAge)
		require.Nil(t, b.c.phrases.get(apology))
		b.close()
	})
}

// A filler that has been read is forgotten with the settings' age: one of a
// deleted voice is then gone from the node.
func TestAFillerIsForgotten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		objects := infratest.NewBlob("")
		var b bytes.Buffer
		require.NoError(t, audio.WriteWAV(&b, &audio.WAV{SampleRate: 24000, Channels: 1, Samples: filler().PCM}))
		_, err := objects.Put(t.Context(), "voice-fillers/a.wav", &b, int64(b.Len()), blob.PutOptions{})
		require.NoError(t, err)
		s := &settings{blob: objects, maxAge: time.Minute}
		_, err = s.clip(t.Context(), "voice-fillers/a.wav")
		require.NoError(t, err)
		require.NoError(t, objects.Delete(t.Context(), "voice-fillers/a.wav"))
		_, err = s.clip(t.Context(), "voice-fillers/a.wav")
		require.NoError(t, err, "kept for the next reply")
		time.Sleep(time.Minute)
		synctest.Wait()
		_, err = s.clip(t.Context(), "voice-fillers/a.wav")
		require.Error(t, err)
	})
}
