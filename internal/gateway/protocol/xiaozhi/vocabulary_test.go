package xiaozhi_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// The firmware has no devices behind it and no video: nothing of either may be
// turned into something it would act on.
func TestRefusesWhatTheFirmwareCannotExpress(t *testing.T) {
	srv := newServer(t, storetest.New(t), options{})
	d := srv.simulator(simOptions{identity: identity(t, 1)})
	d.boot(ctxFor(t))
	conn, err := d.Connect(ctxFor(t))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	cs := srv.stub.session()

	for _, m := range []core.Message{
		core.ServiceCall{Sub: "3", Service: "self.audio_speaker.set_volume"},
		core.MediaFrame{Track: core.TrackVideo, Key: true, Payload: []byte{1}},
		core.MediaOpen{Direction: core.Down, Track: core.TrackVideo},
		core.MediaClose{Direction: core.Down, Track: core.TrackVideo},
	} {
		require.ErrorIs(t, cs.Send(m), core.ErrUnsupported, "%#v", m)
	}
}
