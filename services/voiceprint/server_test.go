package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const testToken = "a-token-made-up-for-tests"

type fakeEngine struct {
	hold chan struct{}
	err  error
}

func (fakeEngine) Dim() int { return 2 }

func (f fakeEngine) Embed([]float32) ([]float32, error) {
	if f.hold != nil {
		<-f.hold
	}
	return []float32{3, 4}, f.err
}

func post(t *testing.T, url, token string, body []byte) (int, string) {
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	require.NoError(t, err)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return res.StatusCode, string(b)
}

func start(t *testing.T, e engine, concurrency int, logs io.Writer) (*server, string) {
	s := newServer(e, "m@1", testToken, concurrency, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	s.wait = 50 * time.Millisecond
	h := httptest.NewServer(s.handler())
	t.Cleanup(h.Close)
	return s, h.URL
}

func TestEmbed(t *testing.T) {
	var logs bytes.Buffer
	_, url := start(t, fakeEngine{}, 2, &logs)
	second := make([]byte, 2*sampleRate)

	status, body := post(t, url+"/v1/embed?rate=16000", testToken, second)
	require.Equal(t, http.StatusOK, status, body)
	var out struct {
		Model    string
		Vector   []float32
		Duration int `json:"duration_ms"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &out))
	require.Equal(t, "m@1", out.Model)
	require.Equal(t, 1000, out.Duration)
	require.InDeltaSlice(t, []float32{0.6, 0.8}, out.Vector, 1e-6)
	require.NotContains(t, logs.String(), "0.6")

	for name, c := range map[string]struct {
		query, token string
		body         []byte
		want         int
	}{
		"no token":    {"?rate=16000", "", second, http.StatusUnauthorized},
		"wrong token": {"?rate=16000", testToken + "x", second, http.StatusUnauthorized},
		"no rate":     {"", testToken, second, http.StatusBadRequest},
		"odd length":  {"?rate=16000", testToken, second[:minSamples*2+1], http.StatusBadRequest},
		"too short":   {"?rate=16000", testToken, second[:minSamples*2-2], http.StatusUnprocessableEntity},
		"too long":    {"?rate=16000", testToken, make([]byte, maxBody+2), http.StatusRequestEntityTooLarge},
	} {
		status, body := post(t, url+"/v1/embed"+c.query, c.token, c.body)
		require.Equal(t, c.want, status, "%s: %s", name, body)
	}
}

func TestLongWithoutLength(t *testing.T) {
	_, url := start(t, fakeEngine{}, 1, io.Discard)
	req, err := http.NewRequest(http.MethodPost, url+"/v1/embed?rate=16000",
		io.MultiReader(strings.NewReader(strings.Repeat("a", maxBody+2))))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+testToken)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	require.Equal(t, http.StatusRequestEntityTooLarge, res.StatusCode)
}

func TestBusy(t *testing.T) {
	hold := make(chan struct{})
	s, url := start(t, fakeEngine{hold: hold}, 1, io.Discard)
	second := make([]byte, 2*sampleRate)
	first := make(chan int)
	go func() {
		status, _ := post(t, url+"/v1/embed?rate=16000", testToken, second)
		first <- status
	}()
	require.Eventually(t, func() bool { return len(s.computing) == 1 }, time.Second, time.Millisecond)
	status, _ := post(t, url+"/v1/embed?rate=16000", testToken, second)
	require.Equal(t, http.StatusServiceUnavailable, status)
	close(hold)
	require.Equal(t, http.StatusOK, <-first)
}

// TestModel runs the real model: VOICEPRINT_MODEL=models/model.onnx go test.
func TestModel(t *testing.T) {
	path := os.Getenv("VOICEPRINT_MODEL")
	if path == "" {
		t.Skip("set VOICEPRINT_MODEL")
	}
	e, err := openEngine(path)
	require.NoError(t, err)
	require.Equal(t, 192, e.Dim())
	samples := make([]float32, sampleRate)
	for i := range samples {
		samples[i] = float32(i%160) / 320
	}
	v, err := e.Embed(samples)
	require.NoError(t, err)
	require.Len(t, v, 192)
}
