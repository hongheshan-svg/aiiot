package voice

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	asrfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
	llmfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/wakecheck"
	checkfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/wakecheck/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/wakeword"
)

type fakeWakes struct {
	profile wakeword.Profile
	err     error
	// refused: the owner has not agreed to the second check, whatever the
	// profile says.
	refused bool
	asked   []string // providers that MayCheck was asked about

	mu       sync.Mutex
	counts   wakeword.Counts
	recorded []int // samples of each recording
	calls    int   // of Count
	// hold, when not nil, stalls every recording until it is closed, whatever
	// its context says.
	hold    chan struct{}
	started int // recordings begun
}

func (f *fakeWakes) Profile(context.Context, uuid.UUID) (wakeword.Profile, error) {
	return f.profile, f.err
}

func (f *fakeWakes) Count(_ context.Context, _ wakeword.Profile, n wakeword.Counts) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.counts.Add(n)
	f.calls++
	return nil
}

func (f *fakeWakes) Record(_ context.Context, _ wakeword.Profile, pcm []int16, _ int) (bool, error) {
	f.mu.Lock()
	f.started++
	hold := f.hold
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.recorded = append(f.recorded, len(pcm))
	return true, nil
}

func (f *fakeWakes) MayCheck(_ context.Context, _ uuid.UUID, provider string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, provider)
	return !f.refused, nil
}

func (f *fakeWakes) taken() (wakeword.Counts, []int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.counts, f.recorded
}

// wakeBench is a conversation that takes note of wake words.
func wakeBench(t *testing.T, w *fakeWakes, c wakecheck.Checker, texts ...asrfake.Script) *bench {
	b := newBench(t, asrfake.New(texts...), llmfake.New(llmfake.Text("Hello!")), nil)
	cfg := testConfig()
	cfg.WakeFollowWindow = 5 * time.Second
	b.d.Config, b.d.Wake, b.d.WakeChecker = cfg, w, c
	b.connect()
	return b
}

// answered says how long after its wake word a toy was answered.
func answered(b *bench) time.Duration {
	start := time.Now()
	b.wake(core.ListenAuto)
	b.say()
	b.started(1)
	return time.Since(start)
}

func TestWakeNotes(t *testing.T) {
	t.Run("followed by speech, everything switched off", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			w, check := &fakeWakes{}, &checkfake.Checker{}
			b := wakeBench(t, w, check, asrfake.Say("Hello Momo"))
			b.wake(core.ListenAuto)
			b.say()
			b.stopped(1)
			b.close()
			n, recorded := w.taken()
			require.Equal(t, wakeword.Counts{Wakes: 1, FollowedSpeech: 1}, n)
			require.Empty(t, recorded, "no consent")
			require.Empty(t, check.Requests(), "the second check is off")
		})
	})
	t.Run("followed by nothing", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			w := &fakeWakes{}
			b := wakeBench(t, w, &checkfake.Checker{}, asrfake.Say(""))
			b.wake(core.ListenAuto)
			b.quiet(12 * time.Second)
			synctest.Wait()
			n, _ := w.taken()
			require.Equal(t, wakeword.Counts{Wakes: 1, FollowedSilence: 1}, n)
			b.close()
		})
	})
	t.Run("hung up at once", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			w := &fakeWakes{}
			b := wakeBench(t, w, &checkfake.Checker{})
			b.wake(core.ListenAuto)
			b.close()
			n, _ := w.taken()
			require.EqualValues(t, 1, n.Wakes)
			require.EqualValues(t, 1, n.FollowedSilence)
		})
	})
	t.Run("recorded with consent and checked", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			w := &fakeWakes{profile: wakeword.Profile{SecondCheck: true, ConsentID: uuid.New(), Phrase: "Momo"}}
			check := &checkfake.Checker{Result: wakecheck.Result{Accepted: false}}
			b := wakeBench(t, w, check, asrfake.Say("Hello Momo"))
			b.wake(core.ListenAuto)
			b.say()
			b.stopped(1)
			require.Contains(t, b.script(), "assistant: Hello!", "a rejection stops nothing")
			b.close()
			n, recorded := w.taken()
			require.Equal(t, wakeword.Counts{Wakes: 1, FollowedSpeech: 1, CheckRejected: 1}, n)
			require.Equal(t, []int{8 * 960}, recorded, "the audio of the wake word, at 16 kHz")
			require.Len(t, check.Requests(), 1)
			require.Equal(t, []string{"fake"}, w.asked, "the provider the audio goes to")
			require.Equal(t, "Momo", check.Requests()[0].Phrase)
		})
	})
	for name, check := range map[string]*checkfake.Checker{
		"the check never answers": {Block: make(chan struct{})},
		"the check fails":         {Err: errors.New("no vendor")},
		"the check panics":        {Panic: true},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				if check.Block != nil {
					check = &checkfake.Checker{Block: make(chan struct{})} // of this bubble
				}
				w := &fakeWakes{profile: wakeword.Profile{SecondCheck: true}}
				b := wakeBench(t, w, check, asrfake.Say("Hello Momo"))
				took := answered(b)
				plain := wakeBench(t, &fakeWakes{}, &checkfake.Checker{}, asrfake.Say("Hello Momo"))
				require.Equal(t, answered(plain), took, "answered as soon as without a check")
				plain.close()
				b.stopped(1)
				b.quiet(10 * time.Second)
				synctest.Wait()
				n, _ := w.taken()
				require.Equal(t, wakeword.Counts{Wakes: 1, FollowedSpeech: 1, CheckFailed: 1}, n)
				require.Empty(t, b.s.reason(), "the session goes on")
				b.close()
			})
		})
	}
	t.Run("nothing is known", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			w := &fakeWakes{err: errors.New("database is down")}
			b := wakeBench(t, w, &checkfake.Checker{}, asrfake.Say("Hello Momo"))
			b.wake(core.ListenAuto)
			b.say()
			b.stopped(1)
			require.Contains(t, b.script(), "assistant: Hello!")
			b.close()
			n, _ := w.taken()
			require.Zero(t, n)
		})
	})
}

func TestWakeWorkIsOneAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &fakeWakes{profile: wakeword.Profile{ConsentID: uuid.New()}, hold: make(chan struct{})}
		b := wakeBench(t, w, &checkfake.Checker{})
		for range 500 {
			b.handle(core.MediaFrame{Payload: voiced})
			b.handle(core.WakeWord{Text: "x"})
			synctest.Wait()
		}
		w.mu.Lock()
		require.Equal(t, 1, w.started)
		w.mu.Unlock()
		require.GreaterOrEqual(t, b.counted("aiiot_voice_wake_work_dropped_total"), float64(498))
		b.cancel()
		start := time.Now()
		b.c.Close()
		require.LessOrEqual(t, time.Since(start), 5*time.Second, "a session does not wait for a stalled store")
		close(w.hold)
		synctest.Wait()
	})
}

func TestWakeAudioIsThatOfTheWakeWord(t *testing.T) {
	recorded := func(t *testing.T, before func(b *bench)) []int {
		w := &fakeWakes{profile: wakeword.Profile{ConsentID: uuid.New()}}
		b := wakeBench(t, w, &checkfake.Checker{}, asrfake.Say(""))
		before(b)
		b.wake(core.ListenAuto)
		b.close()
		_, out := w.taken()
		return out
	}
	stray := func(b *bench) {
		for range 3 {
			b.handle(core.MediaFrame{Payload: voiced})
		}
	}
	for name, before := range map[string]func(b *bench){
		"audio still on the way after a manual stop": func(b *bench) {
			b.open(core.ListenManual)
			b.speak(600 * ms)
			b.handle(core.MediaClose{Direction: core.Up})
			stray(b)
			time.Sleep(10 * time.Second)
			synctest.Wait()
		},
		"audio long before": func(b *bench) {
			stray(b)
			time.Sleep(time.Minute)
		},
		"audio before an abort": func(b *bench) {
			stray(b)
			b.handle(core.MediaAbort{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				require.Equal(t, []int{8 * 960}, recorded(t, before))
			})
		})
	}
}

func TestOneStatisticsWriteForAPlainWakeWord(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &fakeWakes{}
		b := wakeBench(t, w, &checkfake.Checker{}, asrfake.Say("Hello Momo"))
		b.wake(core.ListenAuto)
		b.say()
		b.stopped(1)
		b.close()
		require.Equal(t, 1, w.calls)
	})
}

func TestNothingIsSentToARecogniserWithoutConsent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// The product has the check on; the owner has not agreed, or has just
		// taken it back.
		w := &fakeWakes{profile: wakeword.Profile{SecondCheck: true}, refused: true}
		check := &checkfake.Checker{}
		b := wakeBench(t, w, check, asrfake.Say("Hello Momo"))
		b.wake(core.ListenAuto)
		b.say()
		b.stopped(1)
		b.close()
		require.Empty(t, check.Requests())
		n, _ := w.taken()
		require.Equal(t, wakeword.Counts{Wakes: 1, FollowedSpeech: 1}, n)
	})
}

func TestWakeRingIsBounded(t *testing.T) {
	var r wakeRing
	for range 1000 {
		r.add(make([]byte, 100), time.Now())
	}
	require.Len(t, r.frames, maxWakeFrames)
	for range 100 {
		r.add(make([]byte, 4000), time.Now())
	}
	require.LessOrEqual(t, r.bytes, maxWakeBytes)
	r.add(make([]byte, maxWakeBytes+1), time.Now())
	require.LessOrEqual(t, r.bytes, maxWakeBytes)
	require.NotEmpty(t, r.take(time.Now()))
	require.Empty(t, r.take(time.Now()))
}
