package voice

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	llmfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	speakerfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker/fake"
	ttsfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/tts/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
)

// With a strict lock somebody who is not answered hears nothing of a parent's
// voice either: no filler, although the model would be slow. One of the family
// is answered ahead of the end as with any voice.
func TestAClonedVoiceBehindALock(t *testing.T) {
	for name, c := range map[string]struct {
		voice    speakerfake.Answer
		answered bool
	}{"family": {isMom, true}, "stranger": {stranger, false}} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				own := ttsfake.New(ttsfake.Script{PerChar: 50 * ms})
				b := clonedBench(t, own, llmfake.New(slow(1500, "Dogs bark.")), filler())
				b.d.Embedder = speakerfake.New(twice(c.voice)...)
				b.d.Members = family{mom, mia}
				b.d.Locks = lock(speaker.LockStrict)
				b.connect()
				b.open(core.ListenAuto)
				b.speak(1200 * ms)
				b.quiet(1500 * ms)
				time.Sleep(10 * time.Second)
				b.close()
				if c.answered {
					require.Positive(t, b.count(isFrame))
					require.Equal(t, 1.0, b.speculations("used"))
				} else {
					require.Zero(t, b.count(isFrame), b.script())
					require.Empty(t, b.llm.Requests())
				}
			})
		})
	}
}
