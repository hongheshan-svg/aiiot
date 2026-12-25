package doubao

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
)

// Audio without end fails the session.
func TestAudioIsBounded(t *testing.T) {
	url, _ := serve(t, func(s *server, _ http.Header) {
		s.accept()
		id, _, _ := s.begin()
		audio := make([]byte, 3<<20)
		for range 40 {
			s.audio(id, audio)
		}
		s.drain()
	})
	s := open(t, t.Context(), url, options)
	require.NoError(t, s.Write("hello"))
	received, err := 0, error(nil)
	for err == nil {
		ev, e := s.Recv()
		received, err = received+len(ev.PCM)*2, e
	}
	require.ErrorIs(t, err, provider.ErrBadResponse)
	require.ErrorContains(t, err, "over the limit")
	require.LessOrEqual(t, received, maxAudio(options.SampleRate))
}

func TestAudioLimitFollowsTheFormat(t *testing.T) {
	require.Equal(t, 9_600_000, maxAudio(8000))
	require.Equal(t, 57_600_000, maxAudio(48000))
	require.Greater(t, limits(16000).Connection, int64(maxAudio(16000)))
}
