package transport_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
)

// A video frame neither enters the queue nor pushes audio out of it.
func TestVideoFramesAreRefused(t *testing.T) {
	o := options()
	o.Dropped = func(transport.Lane) { t.Error("audio was dropped") }
	c, p := stalled(t, o)
	for _, s := range []string{"1", "2", "3"} { // a full media queue
		require.NoError(t, c.Send(media(s)))
	}
	err := c.Send(transport.Frame{Lane: transport.Media, Track: core.TrackVideo, Data: []byte("v")})
	require.ErrorIs(t, err, transport.ErrTrack)
	require.ErrorIs(t, err, core.ErrUnsupported)
	require.Empty(t, c.Reason(), "the connection survives")
	require.Equal(t, []string{"control first", "media 1", "media 2", "media 3"}, recvAll(t, p, 4))
}
