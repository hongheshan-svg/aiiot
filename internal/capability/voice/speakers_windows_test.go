package voice

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	asrfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
	llmfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	speakerfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
)

// Only the end of a long utterance is compared to name the speaker. What only
// adults may do, and whose memory it is, take all of it.
func TestAllOfALongUtteranceHasToFit(t *testing.T) {
	for name, c := range map[string]struct {
		voices []speakerfake.Answer
		adult  bool
	}{
		"one voice": {[]speakerfake.Answer{isMom}, true},
		// A child asks at length and an adult ends the sentence: the comparisons
		// on the way hear the adult, one window hears the child.
		"two voices": {[]speakerfake.Answer{isMom, isMom, isMia, isMom}, false},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := newBench(t, asrfake.New(asrfake.Say("Tell me a long story")), llmfake.New(llmfake.Text("Hi!")), nil)
				b.d.Embedder = speakerfake.New(c.voices...)
				b.d.Members, b.d.Locks = family{mom, mia}, lock(speaker.LockOff)
				b.connect()
				b.open(core.ListenAuto)
				b.speak(14 * time.Second)
				b.quiet(1500 * ms)
				time.Sleep(5 * time.Second)
				b.close()
				system := b.llm.Requests()[0].System
				if c.adult {
					require.Contains(t, system, "Anna, an adult of the family")
					require.Equal(t, mom.ID, b.archive.entries[0].Member)
					require.True(t, b.archive.entries[0].Sure)
				} else {
					require.Contains(t, system, "suitable for a young child")
					require.False(t, b.archive.entries[0].Sure, "the words went into a member's memory")
				}
			})
		})
	}
}

// A sentence with many pauses is not compared at every one of them.
func TestFewComparisonsForOneUtterance(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("and and and")), llmfake.New(llmfake.Text("Hi!")), nil)
		e := speakerfake.New(isMom)
		b.d.Embedder, b.d.Members, b.d.Locks = e, family{mom, mia}, lock(speaker.LockOff)
		b.connect()
		b.open(core.ListenManual)
		for range 8 {
			b.speak(600 * ms)
			b.quiet(240 * ms)
		}
		b.handle(core.MediaClose{Direction: core.Up})
		time.Sleep(5 * time.Second)
		b.close()
		// Three on the way, the last one, and one more window of its 6.7 s.
		require.LessOrEqual(t, len(e.Calls()), 6)
	})
}

// A member deleted while the toy answers them: the words are kept under nobody,
// and out of what the household is reminded of.
func TestMemberDeletedDuringTheReply(t *testing.T) {
	members := &changing{members: family{mom, mia}}
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("My secret"), asrfake.Say("Hello")),
			llmfake.New(slow(3000, "Hi!"), llmfake.Text("Hi!")), nil)
		b.d.Embedder = speakerfake.New(isMom, isMom, stranger)
		b.d.Members, b.d.Locks = members, lock(speaker.LockOff)
		b.connect()
		b.open(core.ListenAuto)
		b.speak(1200 * ms)
		b.quiet(1200 * ms)
		members.set(family{mia})
		time.Sleep(10 * time.Second)
		b.open(core.ListenAuto)
		b.speak(1200 * ms)
		b.quiet(1200 * ms)
		time.Sleep(10 * time.Second)
		b.close()
		r := b.llm.Requests()
		for _, m := range r[len(r)-1].Messages {
			require.NotContains(t, m.Text, "secret")
		}
		// The store does the same with a member who is gone.
		require.Equal(t, mom.ID, b.archive.entries[0].Member)
		require.False(t, b.archive.entries[0].Sure)
	})
}

// A voiceprint deleted and made again takes what was remembered by the old one
// with it, also out of a running conversation.
func TestNewVoiceprintForgetsTheOld(t *testing.T) {
	h := newHistory(MemoryKey{})
	h.forget([]speaker.Member{mom})
	h.recalled[mom.ID], h.summaries[mom.ID] = true, "Likes tea."
	h.add(Exchange{User: "mine", Member: mom.ID, Owner: mom.ID})
	h.add(Exchange{User: "anybody's", Member: uuid.Nil})
	again := mom
	again.Revision = 1
	h.forget([]speaker.Member{again})
	_, own, turns := h.snapshot(mom.ID)
	require.Empty(t, own)
	require.Len(t, turns, 1)
}
