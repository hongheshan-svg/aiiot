package xiaozhi_test

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/audio/opus"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

// The whole way of a stock device: check-in, activation by code, connection,
// hello and turns, in every listening mode and binary framing.
func TestConversation(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		for framing := 1; framing <= 3; framing++ {
			t.Run("framing"+strconv.Itoa(framing), func(t *testing.T) {
				srv := newServer(t, s, options{env: []string{"AIIOT_XIAOZHI__PROTOCOL_VERSION=" + strconv.Itoa(framing)}})
				for n, mode := range []sim.ListenMode{sim.ModeManual, sim.ModeAuto, sim.ModeRealtime} {
					t.Run(string(mode), func(t *testing.T) { converse(t, srv, n+1, framing, mode) })
				}
			})
		}
	})
}

func converse(t *testing.T, srv *server, n, framing int, mode sim.ListenMode) {
	for len(srv.stub.messages) > 0 {
		<-srv.stub.messages
	}
	srv.stub.set(func(s *stub) {
		s.uplink, s.media, s.languages = nil, nil, nil
		if mode == sim.ModeRealtime {
			s.pace = 150 * time.Millisecond // the reply outlasts the utterance
		}
	})
	id := identity(t, n)
	d := srv.simulator(simOptions{identity: id, scenario: sim.Scenario{
		Turns: 2, Mode: mode, WakeWord: "hi there",
		Expect: []string{sim.ExpectSTT, sim.ExpectLLM, sim.ExpectTTS, sim.ExpectAudio},
	}})
	ota := d.boot(ctxFor(t))
	require.Equal(t, framing, ota.WebSocket.Int("version"))
	require.NotNil(t, ota.ServerTime)
	require.InDelta(t, float64(time.Now().UnixMilli()), ota.ServerTime.TimestampMS, 60_000)
	require.Equal(t, 480, ota.ServerTime.TimezoneOffset, "the tenant's default zone")
	require.NotNil(t, ota.Firmware)
	require.False(t, ota.Firmware.Upgrade)

	r := d.Run(ctxFor(t))
	require.NoError(t, r.Err)
	require.Equal(t, 24000, r.SampleRate)
	require.Len(t, r.Turns, 2)
	for _, turn := range r.Turns {
		require.Equal(t, []string{"hello there"}, turn.STT)
		require.Equal(t, []string{"happy"}, turn.Emotions)
		require.Equal(t, []string{"hi"}, turn.Sentences)
		require.True(t, turn.TTSStopped)
		require.Equal(t, 3, turn.RecvFrames)
		require.Zero(t, turn.DroppedFrames+turn.DecodeErrors+turn.OddDurationFrames)
	}

	require.Equal(t, core.WakeWord{Text: "hi there"}, srv.stub.message())
	open := core.MediaOpen{Direction: core.Up, Mode: core.ListenMode(mode)}
	require.Equal(t, open, srv.stub.message())
	if mode == sim.ModeManual {
		require.Equal(t, core.MediaClose{Direction: core.Up}, srv.stub.message())
	}

	srv.stub.set(func(s *stub) {
		require.Equal(t, []string{"zh-CN"}, s.languages)
		require.Equal(t, core.MediaParams{
			Up:   core.AudioParams{Codec: core.CodecOpus, SampleRate: 16000, Channels: 1, FrameDuration: 60 * time.Millisecond},
			Down: core.AudioParams{Codec: core.CodecOpus, SampleRate: 24000, Channels: 1, FrameDuration: 60 * time.Millisecond},
		}, s.media[0])
		require.GreaterOrEqual(t, len(s.uplink), 6)
		dec, err := opus.NewDecoder(16000, 1)
		require.NoError(t, err)
		defer func() { _ = dec.Close() }()
		pcm := make([]int16, 1920)
		for _, f := range s.uplink {
			samples, err := dec.Decode(f.Payload, pcm)
			require.NoError(t, err, "the framing was taken off")
			require.Equal(t, 960, samples)
		}
	})

	row := srv.device(id.MAC)
	require.EqualValues(t, "active", row.Status)
	require.Equal(t, id.ClientID, row.ClientID)
	require.Equal(t, sim.DefaultVersion, row.FirmwareVersion)
	require.Equal(t, sim.DefaultBoard, row.BoardType)
	require.Equal(t, "zh-CN", row.Language)
	require.Equal(t, "127.0.0.1", row.IP)
}

func TestAbort(t *testing.T) {
	srv := newServer(t, storetest.New(t), options{})
	srv.stub.set(func(s *stub) { s.frames, s.pace, s.once = 100, 60*time.Millisecond, true })
	for n, silent := range []bool{false, true} {
		d := srv.simulator(simOptions{identity: identity(t, n+1), scenario: sim.Scenario{
			Turns: 1, AbortAfter: 200 * time.Millisecond, NoAbortReason: silent,
		}})
		d.boot(ctxFor(t))
		r := d.Run(ctxFor(t))
		require.NoError(t, r.Err)
		require.True(t, r.Turns[0].Aborted)
		require.Zero(t, r.Turns[0].LateFrames)
		var abort core.MediaAbort
		for {
			if m, ok := srv.stub.message().(core.MediaAbort); ok {
				abort = m
				break
			}
		}
		want := sim.AbortWakeWord
		if silent {
			want = ""
		}
		require.Equal(t, want, abort.Reason)
	}
}

// The platform is the MCP client: it asks, the device answers, over a
// connection that the device opened.
func TestMCPRoundTrip(t *testing.T) {
	srv := newServer(t, storetest.New(t), options{})
	id := identity(t, 1)
	d := srv.simulator(simOptions{identity: id})
	d.boot(ctxFor(t))
	ctx := ctxFor(t)
	conn, err := d.Connect(ctx)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	cs := srv.stub.session()

	call := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"self.audio_speaker.set_volume","arguments":{"volume":31}}}`
	require.NoError(t, cs.Send(core.MCP{Payload: json.RawMessage(call)}))
	done := make(chan error, 1)
	waitCtx, stop := context.WithCancel(ctx)
	go func() { done <- conn.Wait(waitCtx, wait) }()
	select {
	case reply := <-srv.stub.replies:
		require.JSONEq(t, `{"jsonrpc":"2.0","id":7,"result":{"content":[{"type":"text","text":"true"}],"isError":false}}`,
			string(reply.Payload))
	case <-time.After(wait):
		t.Fatal("no MCP reply")
	}
	stop()
	require.ErrorIs(t, <-done, context.Canceled)
	require.Equal(t, 31, d.Status().Volume)

	// Services that are no MCP tool have no form in this protocol.
	require.ErrorIs(t, cs.Send(core.ServiceCall{Service: "x"}), core.ErrUnsupported)
	require.ErrorIs(t, cs.Send(core.PropertySet{Values: map[string]json.RawMessage{"x": json.RawMessage(`1`)}}), core.ErrUnsupported)
}
