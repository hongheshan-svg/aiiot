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

// Speech the voice detector does not see has no time: ten minutes after a member
// spoke it does not pass as theirs.
func TestUnseenSpeechIsNotRecentSpeech(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("Hello"), asrfake.Say("Open the door")),
			llmfake.New(llmfake.Text("Hi."), llmfake.Text("Hi.")), nil)
		e := speakerfake.New(isMom)
		b.d.Embedder, b.d.Members, b.d.Locks = e, family{mom, mia}, lock(speaker.LockStrict)
		b.connect()
		b.open(core.ListenAuto)
		b.speak(1200 * ms)
		b.quiet(1200 * ms)
		time.Sleep(10 * time.Minute)
		b.open(core.ListenManual)
		b.quiet(1200 * ms) // below the detector, recognised all the same
		b.handle(core.MediaClose{Direction: core.Up})
		time.Sleep(10 * time.Second)
		b.close()
		r := b.llm.Requests()
		require.Len(t, r, 1, "answered somebody whose voice was never compared, 10 minutes later")
	})
}

// A comparison that runs while its member is deleted does not bring them back.
func TestDeletedMemberStaysDeletedAfterAComparison(t *testing.T) {
	members := &changing{members: family{mom, mia}}
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("Hello"), asrfake.Say("Yes"), asrfake.Say("No")),
			llmfake.New(llmfake.Text("Hi!"), llmfake.Text("Hi!"), llmfake.Text("Hi!")), nil)
		b.d.Embedder = speakerfake.New(speakerfake.Answer{Vector: mom.Vector, Delay: 9 * time.Second})
		b.d.Members, b.d.Locks = members, lock(speaker.LockOff)
		b.d.Config.SettingsMaxAge = time.Hour
		b.connect()
		turn := func(length, wait time.Duration) {
			b.open(core.ListenAuto)
			b.speak(length)
			b.quiet(1200 * ms)
			time.Sleep(wait)
		}
		turn(1200*ms, 3*time.Second)
		members.set(family{mia})
		turn(600*ms, 3*time.Second) // forgets, while mum's comparison still runs
		time.Sleep(6 * time.Second) // it ends
		turn(600*ms, 5*time.Second)
		b.close()
		r := b.llm.Requests()
		require.NotContains(t, r[len(r)-1].System, "Anna", "a deleted member is named again")
	})
}

// What a strict lock ignores is not kept.
func TestStrictLockKeepsNothingOfAStranger(t *testing.T) {
	converse(t, []speakerfake.Answer{stranger}, speaker.LockStrict, nil, 1, nil, func(b *bench) {
		require.Empty(t, b.llm.Requests())
		require.Empty(t, b.archive.entries, "an ignored stranger is in the history")
	})
}

// A speaker service that is slow is not waited for: about 600 ms after the end of
// speech, or as soon as that is known, a soft lock takes the speaker for a guest, and a strict one says that
// it cannot tell.
func TestSlowSpeakerServiceUnderALock(t *testing.T) {
	slow := speakerfake.Answer{Vector: mom.Vector, Delay: 30 * time.Second}
	for l, want := range map[speaker.Lock]string{speaker.LockSoft: "Hi!", speaker.LockStrict: phraseWho.say("en-US")} {
		t.Run(string(l), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := newBench(t, asrfake.New(asrfake.Say("Hello")), llmfake.New(llmfake.Text("Hi!")), nil)
				b.d.Embedder, b.d.Members, b.d.Locks = speakerfake.New(slow), family{mom, mia}, lock(l)
				b.connect()
				b.open(core.ListenManual)
				b.speak(1200 * ms)
				end := time.Since(b.s.start)
				b.quiet(180 * ms)
				b.handle(core.MediaClose{Direction: core.Up})
				b.started(1)
				// 600 ms of waiting and the synthesiser's 100 ms.
				require.InDelta(t, 700*ms, time.Since(b.s.start)-end, float64(150*ms))
				time.Sleep(time.Minute)
				b.close()
				require.Contains(t, b.script(), "assistant: "+want)
			})
		})
	}
}

// A soft lock keeps what a guest said, under nobody's name.
func TestSoftLockKeepsAGuestWithoutAName(t *testing.T) {
	converse(t, []speakerfake.Answer{stranger}, speaker.LockSoft, nil, 1, nil, func(b *bench) {
		require.Len(t, b.archive.entries, 2)
		require.Equal(t, uuid.Nil, b.archive.entries[0].Member)
		require.Empty(t, b.archive.entries[0].MemberName)
		require.False(t, b.archive.entries[0].Sure)
	})
}

// A raised family threshold holds for a voice that can be named as well.
func TestRaisedFamilyThresholdHoldsForNamedVoices(t *testing.T) {
	// Close enough to be named, not close enough to pass.
	near := speakerfake.Answer{Vector: speaker.Vector{0.7, 0, 0.714}}
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("Open the door")), llmfake.New(llmfake.Text("Hi.")), nil)
		e := speakerfake.New(near)
		e.Use(speaker.Model{Name: speakerfake.Model, Thresholds: speaker.Thresholds{Accept: 0.4, Margin: 0.05, Adult: 0.5, Family: 0.8}})
		b.d.Embedder, b.d.Members, b.d.Locks = e, family{mom, mia}, lock(speaker.LockStrict)
		b.connect()
		b.open(core.ListenAuto)
		b.speak(1200 * ms)
		b.quiet(1200 * ms)
		time.Sleep(5 * time.Second)
		b.close()
		require.Empty(t, b.llm.Requests())
		require.Empty(t, b.archive.entries)
	})
}

func TestComparedAudioIsBounded(t *testing.T) {
	pcm := make([]int16, 20*16000)
	for i := range pcm {
		pcm[i] = int16(i / 16000)
	}
	got := compared(pcm, 2*time.Second)
	require.Len(t, got, 6*16000)
	// The end of the speech, not of the silence after it.
	require.Equal(t, int16(18), got[len(got)-1])
	require.Len(t, compared(pcm[:16000], 0), 16000)
}

// With a soft lock and a service that hangs, a guest's answer is made at the
// pause, and after a few failures nothing waits for the service at all.
func TestHangingServiceUnderASoftLock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := quick(t, asrfake.New(asrfake.Say("Tell me about dogs"), asrfake.Say("Tell me about cats")),
			llmfake.New(llmfake.Text("Dogs bark."), llmfake.Text("Cats purr.")))
		e := speakerfake.New(speakerfake.Answer{Vector: mom.Vector, Delay: time.Hour})
		b.d.Embedder, b.d.Members, b.d.Locks = e, family{mom, mia}, lock(speaker.LockSoft)
		b.connect()
		for i := range 2 {
			b.open(core.ListenAuto)
			b.speak(1200 * ms)
			b.quiet(1500 * ms)
			b.stopped(i + 1)
			time.Sleep(time.Second)
		}
		b.close()
		require.Equal(t, 2.0, b.speculations("used"))
		for _, r := range b.llm.Requests() {
			require.Contains(t, r.System, "You do not know this voice")
			require.NotContains(t, r.System, "Anna")
			require.Empty(t, r.Tools)
		}
		require.LessOrEqual(t, len(e.Calls()), 3, "a failing service is still asked every time")
	})
}

// A member who is known soon after the pause gets their own answer in place of
// the guest's.
func TestMemberReplacesTheGuestInTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := quick(t, asrfake.New(asrfake.Say("Tell me about dogs")),
			llmfake.New(llmfake.Text("Dogs bark."), llmfake.Text("Dogs bark.")))
		b.d.Embedder = speakerfake.New(speakerfake.Answer{Vector: mia.Vector, Delay: 120 * ms})
		b.d.Members, b.d.Locks = family{mom, mia}, lock(speaker.LockSoft)
		b.connect()
		b.open(core.ListenAuto)
		b.speak(1200 * ms)
		b.quiet(1500 * ms)
		time.Sleep(5 * time.Second)
		b.close()
		r := b.llm.Requests()
		require.Contains(t, r[len(r)-1].System, "Mia, a child of the family, is speaking")
		require.Equal(t, 1.0, b.speculations("used"))
	})
}
