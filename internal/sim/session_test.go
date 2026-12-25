package sim

import (
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const speechLength = 300 * time.Millisecond // five 60 ms frames

func scenario(mode ListenMode) Scenario {
	return Scenario{Speech: tone(uplinkRate, speechLength), Turns: 1, Mode: mode,
		Expect: []string{ExpectSTT, ExpectLLM, ExpectTTS, ExpectAudio}}
}

func TestFullTurn(t *testing.T) {
	m := newMock(t)
	var events []Event
	d := newTestDevice(t, Config{OTAURL: m.otaURL(), Scenario: scenario(ModeManual),
		OnEvent: func(e Event) { events = append(events, e) }})
	r := d.Run(t.Context())
	require.NoError(t, r.Err)

	require.Equal(t, "Bearer test-token", m.wsHeaders.Get("Authorization"))
	require.Equal(t, "1", m.wsHeaders.Get("Protocol-Version"))
	require.Equal(t, DefaultBaseMAC, m.wsHeaders.Get("Device-Id"))
	require.NotEmpty(t, m.wsHeaders.Get("Client-Id"))
	require.Empty(t, m.wsHeaders.Get("User-Agent"))

	hello := m.recorded("hello")[0]
	require.EqualValues(t, 1, hello["version"])
	require.Equal(t, "websocket", hello["transport"])
	require.Equal(t, map[string]any{"format": "opus", "sample_rate": 16000.0, "channels": 1.0,
		"frame_duration": 60.0}, hello["audio_params"])
	require.Equal(t, []map[string]any{
		{"session_id": "s1", "type": "listen", "state": "start", "mode": "manual"},
		{"session_id": "s1", "type": "listen", "state": "stop"},
	}, m.recorded("listen"))

	frames := m.received()
	require.Len(t, frames, 5)
	for _, f := range frames {
		require.Equal(t, 960, decodedSamples(t, uplinkRate, f.payload))
	}
	// Real time: four intervals of 60 ms, with room for scheduling jitter.
	span := frames[4].at.Sub(frames[0].at)
	require.Greater(t, span, 200*time.Millisecond)
	require.Less(t, span, 600*time.Millisecond)

	turn := r.Turns[0]
	require.Equal(t, []string{"hello there"}, turn.STT)
	require.Equal(t, []string{"happy"}, turn.Emotions)
	require.Equal(t, []string{"hi"}, turn.Sentences)
	require.Equal(t, 5, turn.SentFrames)
	require.Equal(t, 5, turn.RecvFrames)
	require.Equal(t, 5*len(m.replyFrame[0]), turn.RecvBytes)
	require.Zero(t, turn.DroppedFrames+turn.DecodeErrors+turn.OddDurationFrames)
	require.Equal(t, downRate, r.SampleRate)
	require.Len(t, r.Audio(), 5*1440)
	require.NotNil(t, turn.STTMS)
	require.NotNil(t, turn.TTSStartMS)
	require.NotNil(t, turn.FirstAudioMS)

	seen := map[string]int{}
	for _, e := range events {
		seen[e.Dir+" "+e.Type]++
	}
	require.Equal(t, 5, seen["send audio"])
	require.Equal(t, 5, seen["recv audio"])
	require.Equal(t, 2, seen["send listen"])
	require.Equal(t, 3, seen["recv tts"])
}

func TestBinaryFraming(t *testing.T) {
	for version, header := range map[int]int{1: 0, 2: 16, 3: 4} {
		m := newMock(t)
		m.ota = func(bool) map[string]any {
			return map[string]any{"websocket": map[string]any{"url": m.wsURL(), "version": version}}
		}
		d := newTestDevice(t, Config{OTAURL: m.otaURL(), Scenario: scenario(ModeManual)})
		r := d.Run(t.Context())
		require.NoError(t, r.Err, "version %d", version)
		require.EqualValues(t, version, m.recorded("hello")[0]["version"])
		require.Empty(t, m.wsHeaders.Get("Authorization"), "no token, no header")
		f := m.received()[0]
		require.Len(t, f.wire, header+len(f.payload))
		require.Equal(t, 960, decodedSamples(t, uplinkRate, f.payload))
		require.Equal(t, 5, r.Turns[0].RecvFrames)
		require.Len(t, r.Audio(), 5*1440)
	}
}

func TestDecodeFrameRejectsBadSizes(t *testing.T) {
	v2 := make([]byte, 18)
	binary.BigEndian.PutUint32(v2[12:], 3)
	require.NotEmpty(t, decodeFrame(2, v2).Invalid)
	require.NotEmpty(t, decodeFrame(2, v2[:15]).Invalid)
	require.NotEmpty(t, decodeFrame(3, []byte{0, 0, 0, 2, 1}).Invalid)
	require.NotEmpty(t, decodeFrame(3, []byte{0, 0}).Invalid)

	// The firmware ignores the type and any bytes after the payload.
	in := decodeFrame(3, []byte{1, 0, 0, 1, 7, 8})
	require.Empty(t, in.Invalid)
	require.Equal(t, []byte{7}, in.Audio)
	require.NotEmpty(t, in.Odd)

	b, err := encodeFrame(2, []byte{9}, 0x01020304)
	require.NoError(t, err)
	require.Equal(t, []byte{0, 2, 0, 0, 0, 0, 0, 0, 1, 2, 3, 4, 0, 0, 0, 1, 9}, b)
	b, err = encodeFrame(3, []byte{9}, 0)
	require.NoError(t, err)
	require.Equal(t, []byte{0, 0, 0, 1, 9}, b)
}

func TestAutoMode(t *testing.T) {
	m := newMock(t)
	sc := scenario(ModeAuto)
	sc.Turns = 2
	d := newTestDevice(t, Config{OTAURL: m.otaURL(), Scenario: sc})
	r := d.Run(t.Context())
	require.NoError(t, r.Err)
	listen := m.recorded("listen")
	require.Len(t, listen, 3, "one start per turn and the restart, never a stop")
	for _, msg := range listen {
		require.Equal(t, "start", msg["state"])
		require.Equal(t, "auto", msg["mode"])
	}
	for _, turn := range r.Turns {
		require.GreaterOrEqual(t, turn.SentFrames, 8, "silence follows the speech")
		require.Equal(t, 5, turn.RecvFrames)
	}
}

func TestRealtimeMode(t *testing.T) {
	m := newMock(t)
	m.replyFrames, m.replyGap = 8, 60*time.Millisecond
	d := newTestDevice(t, Config{OTAURL: m.otaURL(), Scenario: scenario(ModeRealtime)})
	r := d.Run(t.Context())
	require.NoError(t, r.Err)
	require.Len(t, m.recorded("listen"), 1)
	require.GreaterOrEqual(t, r.Turns[0].SentFrames, 12, "the microphone stays open during the reply")
}

func TestAbort(t *testing.T) {
	m := newMock(t)
	m.replyFrames, m.replyGap = 100, 60*time.Millisecond
	sc := scenario(ModeManual)
	sc.AbortAfter = 250 * time.Millisecond
	d := newTestDevice(t, Config{OTAURL: m.otaURL(), Scenario: sc})
	r := d.Run(t.Context())
	require.NoError(t, r.Err)
	turn := r.Turns[0]
	require.True(t, turn.Aborted)
	require.Positive(t, turn.RecvFrames)
	require.Less(t, turn.RecvFrames, 20)
	require.Zero(t, turn.LateFrames)
	require.Equal(t, []map[string]any{{"session_id": "s1", "type": "abort", "reason": "wake_word_detected"}},
		m.recorded("abort"))
	listen := m.recorded("listen")
	require.Equal(t, "auto", listen[len(listen)-1]["mode"], "listening restarts after the wake word")
}

func TestAbortAsButtonAndSecondTurn(t *testing.T) {
	m := newMock(t)
	m.replyFrames, m.replyGap = 100, 60*time.Millisecond
	sc := scenario(ModeManual)
	sc.Turns, sc.AbortAfter, sc.NoAbortReason = 2, 100*time.Millisecond, true
	d := newTestDevice(t, Config{OTAURL: m.otaURL(), Scenario: sc})
	r := d.Run(t.Context())
	require.NoError(t, r.Err)
	require.NotContains(t, m.recorded("abort")[0], "reason")
	require.Len(t, m.recorded("listen"), 4)
}

func TestAbortIgnoredByServer(t *testing.T) {
	m := newMock(t)
	m.replyFrames, m.replyGap, m.ignoreAbort = 30, 60*time.Millisecond, true
	sc := scenario(ModeManual)
	sc.AbortAfter = 100 * time.Millisecond
	d := newTestDevice(t, Config{OTAURL: m.otaURL(), Scenario: sc})
	r := d.Run(t.Context())
	require.ErrorContains(t, r.Err, "after abort")
	require.Positive(t, r.Turns[0].LateFrames)
	require.Positive(t, r.Turns[0].DroppedFrames)
}

func TestReplyEndsBeforeAbort(t *testing.T) {
	m := newMock(t)
	sc := scenario(ModeManual)
	sc.AbortAfter = 2 * time.Second
	d := newTestDevice(t, Config{OTAURL: m.otaURL(), Scenario: sc})
	require.ErrorContains(t, d.Run(t.Context()).Err, "ended before")
}

func TestMissingSteps(t *testing.T) {
	m := newMock(t)
	m.noReply = true
	to := fastTimeouts()
	to.Reply, to.Hello = 200*time.Millisecond, 200*time.Millisecond
	for _, mode := range []ListenMode{ModeManual, ModeAuto} {
		d := newTestDevice(t, Config{OTAURL: m.otaURL(), Scenario: scenario(mode), Timeouts: to})
		require.ErrorContains(t, d.Run(t.Context()).Err, "no tts start", mode)
	}

	m = newMock(t)
	m.noHello = true
	d := newTestDevice(t, Config{OTAURL: m.otaURL(), Timeouts: to})
	require.ErrorContains(t, d.Run(t.Context()).Err, "no server hello")

	m = newMock(t)
	m.replyFrames = 0
	d = newTestDevice(t, Config{OTAURL: m.otaURL(), Scenario: scenario(ModeManual)})
	require.ErrorContains(t, d.Run(t.Context()).Err, "expected audio")
}

func TestAudioOutsideTTSIsDropped(t *testing.T) {
	m := newMock(t)
	m.earlyAudio = true
	d := newTestDevice(t, Config{OTAURL: m.otaURL(), Scenario: scenario(ModeManual)})
	r := d.Run(t.Context())
	require.NoError(t, r.Err)
	require.Equal(t, 1, r.Turns[0].DroppedFrames)
	require.Equal(t, 5, r.Turns[0].RecvFrames)
}

func TestSystemReboot(t *testing.T) {
	m := newMock(t)
	m.helloExtra = func(send func(any)) {
		send(map[string]any{"session_id": "s1", "type": "system", "command": "reboot"})
	}
	sc := scenario(ModeManual)
	sc.Turns, sc.Linger = 0, 2*time.Second
	d := newTestDevice(t, Config{OTAURL: m.otaURL(), Scenario: sc})
	require.True(t, errors.Is(d.Run(t.Context()).Err, ErrRebootRequested))
}

func TestWakeWordAndFleet(t *testing.T) {
	m := newMock(t)
	sc := scenario(ModeManual)
	sc.WakeWord = "hi there"
	var devices []*Device
	for i := range 3 {
		id, err := NewIdentity("02:00:00:00:00:ff", i)
		require.NoError(t, err)
		devices = append(devices, newTestDevice(t, Config{Identity: id, OTAURL: m.otaURL(), Scenario: sc}))
	}
	results := RunFleet(t.Context(), devices)
	s := Summarize(results)
	require.Equal(t, 3, s.Succeeded, "%v", s.Errors)
	require.Equal(t, 3, s.Latency["first_audio"].Count)
	require.Equal(t, "02:00:00:00:01:01", results[2].Device)
	detect := 0
	for _, msg := range m.recorded("listen") {
		if msg["state"] == "detect" {
			require.Equal(t, "hi there", msg["text"])
			detect++
		}
	}
	require.Equal(t, 3, detect)
}

func TestPercentiles(t *testing.T) {
	require.Equal(t, Percentiles{Count: 4, P50: 2, P90: 4, P99: 4, Max: 4}, percentiles([]float64{4, 1, 3, 2}))
}
