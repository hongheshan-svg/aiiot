package voice

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	asrfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
	llmfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/moderation"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	speakerfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
)

// family has a conversation of utterances of these lengths, with the pause
// after each.
type said struct {
	length, after time.Duration
}

func utterances(t *testing.T, who []speakerfake.Answer, l speaker.Lock, quickly bool, list []said, check func(b *bench)) {
	synctest.Test(t, func(t *testing.T) {
		var says []asrfake.Script
		var replies []llmfake.Turn
		for range list {
			says = append(says, asrfake.Say("Hello"))
			replies = append(replies, llmfake.Text("😊 Hi."))
		}
		var b *bench
		if quickly {
			b = quick(t, asrfake.New(says...), llmfake.New(replies...))
		} else {
			b = newBench(t, asrfake.New(says...), llmfake.New(replies...), nil)
		}
		b.d.Embedder = speakerfake.New(who...)
		b.d.Members = family{mom, mia}
		b.d.Locks = lock(l)
		b.connect()
		for _, u := range list {
			b.open(core.ListenAuto)
			b.speak(u.length)
			b.quiet(1200 * ms)
			time.Sleep(u.after)
		}
		b.close()
		check(b)
	})
}

// An utterance too short to compare gets the name the conversation uses, and
// nothing that is remembered about that member.
func TestShortUtteranceUsesNoMemory(t *testing.T) {
	utterances(t, []speakerfake.Answer{isMia}, speaker.LockOff, false,
		[]said{{1200 * ms, 3 * time.Second}, {600 * ms, 3 * time.Second}},
		func(b *bench) {
			r := b.llm.Requests()
			require.Len(t, r, 2)
			require.Contains(t, r[0].System, "Likes "+mia.ID.String()[:4])
			require.Contains(t, r[1].System, "Mia, a child of the family")
			require.NotContains(t, r[1].System, "Likes "+mia.ID.String()[:4])
			require.Equal(t, "[Mia] Hello", lastSaid(r[1]))
		})
}

// With a strict lock a short word passes only in a running conversation.
func TestStrictLockAndShortUtterances(t *testing.T) {
	for name, c := range map[string]struct {
		who      []speakerfake.Answer
		after    time.Duration
		requests int
	}{
		"at once":          {[]speakerfake.Answer{isMia}, 3 * time.Second, 2},
		"much later":       {[]speakerfake.Answer{isMia}, 20 * time.Second, 1},
		"after a stranger": {[]speakerfake.Answer{stranger}, 3 * time.Second, 0},
	} {
		t.Run(name, func(t *testing.T) {
			utterances(t, c.who, speaker.LockStrict, false,
				[]said{{1200 * ms, c.after}, {600 * ms, 3 * time.Second}},
				func(b *bench) { require.Len(t, b.llm.Requests(), c.requests) })
		})
	}
}

// A voice found in the start of an utterance does not make its end an adult's:
// all of it is compared when the pause begins, and that is what counts.
func TestPartlyComparedIsNotAnAdult(t *testing.T) {
	for _, quickly := range []bool{false, true} {
		utterances(t, []speakerfake.Answer{isMom, stranger}, speaker.LockOff, quickly,
			[]said{{1380 * ms, 3 * time.Second}},
			func(b *bench) {
				r := b.llm.Requests()
				require.Len(t, r, 1)
				require.NotContains(t, r[0].System, "an adult of the family")
				require.Contains(t, r[0].System, "suitable for a young child")
				require.NotContains(t, r[0].System, "Likes "+mom.ID.String()[:4])
			})
	}
}

// A long sentence of an adult is an adult's.
func TestLongSentenceOfAnAdult(t *testing.T) {
	for _, quickly := range []bool{false, true} {
		utterances(t, []speakerfake.Answer{isMom}, speaker.LockOff, quickly,
			[]said{{3000 * ms, 3 * time.Second}},
			func(b *bench) {
				r := b.llm.Requests()
				require.Len(t, r, 1)
				require.Contains(t, r[0].System, "Anna, an adult of the family, is speaking")
			})
	}
}

// stuck does not return for a text with an exclamation mark, the first time,
// whatever its context says.
type stuck struct {
	moderation.Moderator
	once    chan struct{}
	release chan struct{}
}

func (s stuck) Check(ctx context.Context, q moderation.Request) (moderation.Verdict, error) {
	if q.Text == "stay here!" {
		select {
		case s.once <- struct{}{}:
			<-s.release
		default:
		}
	}
	return s.Moderator.Check(ctx, q)
}

func TestAStuckFilterDoesNotStallTheConversation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := quick(t, asrfake.New(revised("stay here", "stay here!")),
			llmfake.New(llmfake.Text("😊 One."), llmfake.Text("😊 Two.")))
		release := make(chan struct{})
		b.d.Moderator = stuck{b.d.Moderator, make(chan struct{}, 1), release}
		b.connect()
		b.open(core.ListenAuto)
		b.speak(960 * ms)
		b.quiet(1800 * ms)
		b.stopped(1)
		require.Contains(t, b.script(), "assistant: Two.")
		close(release)
		b.close()
	})
}

// A synthesiser that was opened for the voice from before is not used.
func TestNoStaleVoice(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := quick(t, asrfake.New(asrfake.Say("Tell me about dogs")), llmfake.New(llmfake.Text("😊 Dogs bark.")))
		b.connect()
		b.open(core.ListenAuto)
		b.speak(480 * ms) // the line is opened at the first text
		b.settings.value.Voice, b.settings.value.VoiceKey = "v2", "v2"
		b.d.Config.SettingsMaxAge = 0
		b.c.post(func() {
			b.c.loader.d.Config.SettingsMaxAge = 0
			b.c.loader.refresh()
		})
		synctest.Wait()
		b.speak(480 * ms)
		b.quiet(1200 * ms)
		b.stopped(1)
		b.close()
		var spoke []string
		for _, s := range b.tts.Sessions() {
			if len(s.Texts()) > 0 {
				spoke = append(spoke, s.Options.Voice)
			}
		}
		require.NotEmpty(t, spoke)
		require.NotContains(t, spoke, "v1")
	})
}
