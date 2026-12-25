package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/audio"
)

// server answers every listen/stop with a one-frame reply.
func server(t *testing.T) string {
	enc, err := audio.NewFrameEncoder(audio.FrameEncoderConfig{SampleRate: 24000})
	require.NoError(t, err)
	defer enc.Close()
	frame, err := enc.Write(make([]int16, 1440))
	require.NoError(t, err)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		text := func(s string) { _ = c.Write(r.Context(), websocket.MessageText, []byte(s)) }
		for {
			_, data, err := c.Read(r.Context())
			if err != nil {
				return
			}
			switch s := string(data); {
			case strings.Contains(s, `"type":"hello"`):
				text(`{"type":"hello","transport":"websocket","session_id":"s","audio_params":{"sample_rate":24000,"frame_duration":60}}`)
			case strings.Contains(s, `"state":"stop"`):
				text(`{"type":"tts","state":"start"}`)
				_ = c.Write(r.Context(), websocket.MessageBinary, frame[0])
				text(`{"type":"tts","state":"stop"}`)
			}
		}
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func exec(t *testing.T, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(t.Context(), args, func(string) string { return "" }, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestConversation(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.wav"), filepath.Join(dir, "out.wav")
	require.NoError(t, writeWAV(in, 24000, make([]int16, 24000/5)))

	code, stdout, stderr := exec(t, "-ws-url", server(t), "-wav", in, "-out", out, "-json", "-devices", "2")
	require.Equal(t, exitOK, code, stderr)
	require.Contains(t, stderr, "succeeded 2, failed 0")
	seen := map[string]int{}
	for s := bufio.NewScanner(strings.NewReader(stdout)); s.Scan(); {
		var e struct{ Type, Dir string }
		require.NoError(t, json.Unmarshal(s.Bytes(), &e), s.Text())
		seen[strings.TrimSpace(e.Dir+" "+e.Type)]++
	}
	require.Equal(t, 8, seen["send audio"]) // 200 ms is four frames per device
	require.Equal(t, 2, seen["recv audio"])
	require.Equal(t, 1, seen["summary"])

	for _, name := range []string{"out-1.wav", "out-2.wav"} {
		f, err := os.Open(filepath.Join(dir, name))
		require.NoError(t, err)
		defer f.Close()
		w, err := audio.ReadWAV(f)
		require.NoError(t, err)
		require.Equal(t, 24000, w.SampleRate)
		require.Len(t, w.Samples, 1440)
	}
}

func TestLanguageFlag(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Accept-Language")
		http.Error(w, "stop here", http.StatusTeapot)
	}))
	t.Cleanup(srv.Close)
	_, stdout, _ := exec(t, "-ota-url", srv.URL, "-lang", "pt-BR", "-json", "-quiet")
	require.Equal(t, "pt-BR", got)
	require.Contains(t, stdout, `"lang":"pt-BR"`)
	code, _, _ := exec(t, "-lang", "not a tag")
	require.Equal(t, exitUsage, code)
}

func TestExitCodes(t *testing.T) {
	code, _, stderr := exec(t, "-transport", "webrtc")
	require.Equal(t, exitUsage, code)
	require.Contains(t, stderr, "not implemented yet")

	for _, args := range [][]string{
		{"-devices", "0"}, {"-mode", "x"}, {"-expect", "x"}, {"-hmac-key", "zz"}, {"-nope"}, {"extra"},
		{"-wav", "does-not-exist.wav"},
	} {
		code, _, _ = exec(t, args...)
		require.Equal(t, exitUsage, code, args)
	}

	code, _, stderr = exec(t, "-ws-url", server(t), "-expect", "stt,tts", "-quiet")
	require.Equal(t, exitFailed, code)
	require.Contains(t, stderr, "expected stt")
}

func TestDTUHoldFlag(t *testing.T) {
	var f holdFlags
	require.NoError(t, f.Set("2:0=2500"))
	require.NoError(t, f.Set("1:10=65535"))
	require.Equal(t, holdFlags{{2, 0, 2500}, {1, 10, 65535}}, f)
	for _, bad := range []string{"", "1:0", "0=1", "1:0=65536", "300:0=1", "1:x=1"} {
		require.ErrorContains(t, f.Set(bad), "unit:address=value", "%q", bad)
	}
	code, _, stderr := exec(t, "dtu", "-product", "p", "-serial", "s", "-hmac-key", "00", "-meters", "1", "-hold", "3:0=1")
	require.Equal(t, exitUsage, code)
	require.Contains(t, stderr, "there is no meter 3")
}
