package voice

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"

	asrfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/asr/fake"
	llmfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/fake"
)

func TestIgnoresVideo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, asrfake.New(asrfake.Say("Hello there")), llmfake.New(llmfake.Text("Hello!")), nil)
		b.connect()
		video := func() {
			for range 10 {
				// Sound in a video frame would be heard, if it were decoded.
				b.handle(core.MediaFrame{Track: core.TrackVideo, Key: true, Payload: voiced})
			}
			synctest.Wait()
		}

		b.handle(core.MediaOpen{Direction: core.Up, Track: core.TrackVideo, Mode: core.ListenManual})
		video()
		require.False(t, b.c.micOpen)
		require.Nil(t, b.c.utterance)

		b.open(core.ListenManual)
		video()
		b.handle(core.MediaClose{Direction: core.Up, Track: core.TrackVideo})
		synctest.Wait()
		require.True(t, b.c.micOpen, "the video ending does not end the audio")
		require.NotNil(t, b.c.utterance)
		require.True(t, b.c.utterance.ended.IsZero())
		require.Zero(t, b.c.utterance.voice.Voiced())
		require.Empty(t, b.s.messages())
		b.close()
	})
}
