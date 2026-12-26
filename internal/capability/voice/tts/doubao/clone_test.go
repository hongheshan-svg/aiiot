package doubao

// The server here answers as the vendor's documents say it does.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/internal/volc"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/voiceclone"
)

func cloner(t *testing.T, answer func(path string, h http.Header, body map[string]any) (int, string)) *Provider {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		b, _ := io.ReadAll(r.Body)
		require.NoError(t, json.Unmarshal(b, &body))
		status, out := answer(r.URL.Path, r.Header, body)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, out)
	}))
	t.Cleanup(srv.Close)
	p, err := New(Config{Config: volc.Config{Secret: "not-a-real-key", Egress: egress.AllowingPrivate()}, CloneURL: srv.URL}, nil)
	require.NoError(t, err)
	return p
}

func TestCloneCalls(t *testing.T) {
	p := cloner(t, func(path string, h http.Header, body map[string]any) (int, string) {
		require.Equal(t, "not-a-real-key", h.Get("X-Api-Key"))
		require.NotEmpty(t, h.Get("X-Api-Request-Id"))
		require.Equal(t, "S_one", body["speaker_id"])
		if path == "/api/v3/tts/voice_clone" {
			audio := body["audio"].(map[string]any)
			require.Equal(t, "wav", audio["format"])
			require.Equal(t, base64.StdEncoding.EncodeToString([]byte("RIFF")), audio["data"])
			require.EqualValues(t, 1, body["language"])
			return 200, `{"speaker_id":"S_one","status":1,"available_training_times":14}`
		}
		require.Equal(t, "/api/v3/tts/get_voice", path)
		return 200, `{"speaker_id":"S_one","status":2,"available_training_times":14}`
	})
	got, err := p.CreateClone(t.Context(), tts.CloneRequest{Speaker: "S_one", WAV: []byte("RIFF"), Language: "en-US"})
	require.NoError(t, err)
	require.Equal(t, tts.CloneStatus{State: tts.CloneTraining, TrainingsLeft: 14}, got)
	got, err = p.CloneStatus(t.Context(), "S_one")
	require.NoError(t, err)
	require.Equal(t, tts.CloneReady, got.State)
	keep := false
	p.cfg.OverwriteOnDelete = &keep
	require.ErrorIs(t, p.DeleteClone(t.Context(), "S_one"), tts.ErrCloneKept)
	require.True(t, p.CloneLanguage("zh-CN"))
	require.False(t, p.CloneLanguage("sw-KE"))
}

func TestCloneRefusals(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		state  tts.CloneStatus
		err    error
	}{
		{400, `{"code":45001112,"message":"snr"}`, tts.CloneStatus{State: tts.CloneFailed, Failure: tts.CloneAudioUnusable, TrainingsLeft: -1}, nil},
		{400, `{"code":45001124,"message":"review"}`, tts.CloneStatus{State: tts.CloneFailed, Failure: tts.CloneRejected, TrainingsLeft: -1}, nil},
		{400, `{"code":45001123,"message":"limit"}`, tts.CloneStatus{}, tts.ErrSlotUnusable},
		{400, `{"code":45001107,"message":"no speaker"}`, tts.CloneStatus{}, tts.ErrSlotUnusable},
		{401, `{"message":"bad key not-a-real-key"}`, tts.CloneStatus{}, provider.ErrAuth},
		{500, `{"code":55001307,"message":"downstream"}`, tts.CloneStatus{}, provider.ErrUnavailable},
		{500, `not json`, tts.CloneStatus{}, provider.ErrUnavailable},
		{200, `not json`, tts.CloneStatus{}, provider.ErrBadResponse},
	} {
		p := cloner(t, func(string, http.Header, map[string]any) (int, string) { return tc.status, tc.body })
		got, err := p.CreateClone(t.Context(), tts.CloneRequest{Speaker: "S_one", WAV: []byte("x"), Language: "zh-CN"})
		if tc.err == nil {
			require.NoError(t, err, tc.body)
		} else {
			require.ErrorIs(t, err, tc.err, tc.body)
			require.NotContains(t, err.Error(), "not-a-real-key")
		}
		require.Equal(t, tc.state, got, tc.body)
	}
}

// The two kinds of voice are served by different resources, which the
// handshake names.
func TestResourceByKindOfVoice(t *testing.T) {
	var resources []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resources = append(resources, r.Header.Get("X-Api-Resource-Id"))
		conn, err := websocket.Accept(w, r, nil)
		if err == nil {
			_ = conn.CloseNow()
		}
	}))
	t.Cleanup(srv.Close)
	p, err := New(Config{Config: volc.Config{Secret: "not-a-real-key", Egress: egress.AllowingPrivate(),
		Endpoint: "ws" + strings.TrimPrefix(srv.URL, "http")}, Model: "seed-tts-2.0-expressive"}, nil)
	require.NoError(t, err)
	for _, o := range []tts.Options{{Voice: "zh_female_vv_uranus_bigtts"}, {Voice: "S_one", Cloned: true}, {Voice: "zh_female_vv_uranus_bigtts"}} {
		o.SampleRate = 24000
		_, _ = p.Open(context.Background(), o)
	}
	require.Equal(t, []string{"seed-tts-2.0", "seed-icl-2.0", "seed-tts-2.0"}, resources)
	for _, o := range []tts.Options{{Voice: "S_one", Cloned: true}, {Voice: "preset"}} {
		o.SampleRate = 24000
		req, err := p.startRequest(o)
		require.NoError(t, err)
		require.Equal(t, "seed-tts-2.0-expressive", req.ReqParams.Model)
	}
}

// A set-up for voices cloned by hand in the vendor's console, spoken as presets
// with the resource it names.
func TestConfiguredResourceOfASlotPresetIsKept(t *testing.T) {
	cfg := Config{}
	cfg.ResourceID, cfg.Secret = "seed-icl-1.0", "k"
	p, err := New(cfg, nil)
	require.NoError(t, err)
	require.Equal(t, "seed-icl-1.0", p.resource(tts.Options{Voice: "S_abc"}))
	require.Equal(t, defaultCloneResourceID, p.resource(tts.Options{Voice: "S_abc", Cloned: true}))
}

// The vendor deletes nothing: a deleted voice is trained over with a recording
// of nobody, if the slot can still be trained.
func TestDeletionOverwritesTheSlot(t *testing.T) {
	for name, tc := range map[string]struct {
		state   string
		answer  string
		trained bool
		err     error // nil: done; errAny: to be tried again
	}{
		"ready":       {`{"status":2,"available_training_times":3}`, `{"status":1}`, true, nil},
		"failed":      {`{"status":3,"available_training_times":3}`, `{"status":1}`, true, nil},
		"nothing":     {`{"status":0}`, "", false, nil},
		"training":    {`{"status":1,"available_training_times":3}`, "", false, errAny},
		"frozen":      {`{"status":4,"available_training_times":3}`, "", false, tts.ErrCloneKept},
		"spent":       {`{"status":2,"available_training_times":0}`, "", false, tts.ErrCloneKept},
		"refused":     {`{"status":2,"available_training_times":3}`, `{"code":45001112}`, true, tts.ErrCloneKept},
		"no training": {`{"status":2}`, `{"code":45001123}`, true, tts.ErrCloneKept},
	} {
		t.Run(name, func(t *testing.T) {
			var trained []byte
			p := cloner(t, func(path string, _ http.Header, body map[string]any) (int, string) {
				if path == "/api/v3/tts/get_voice" {
					return 200, tc.state
				}
				var err error
				trained, err = base64.StdEncoding.DecodeString(body["audio"].(map[string]any)["data"].(string))
				require.NoError(t, err)
				if strings.Contains(tc.answer, "code") {
					return 400, tc.answer
				}
				return 200, tc.answer
			})
			err := p.DeleteClone(t.Context(), "S_one")
			switch {
			case tc.err == nil:
				require.NoError(t, err)
			case errors.Is(tc.err, errAny):
				require.Error(t, err)
				require.NotErrorIs(t, err, tts.ErrCloneKept)
			default:
				require.ErrorIs(t, err, tc.err)
			}
			require.Equal(t, tc.trained, trained != nil)
			if trained != nil {
				require.NoError(t, voiceclone.Check(trained), "what is handed over would pass as a recording")
			}
		})
	}
}

var errAny = errors.New("some error")
