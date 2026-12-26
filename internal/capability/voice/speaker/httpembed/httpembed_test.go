package httpembed_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker/httpembed"
)

const token = "made-up-for-the-test"

func service(t *testing.T, model *string, status *int, received *int) string {
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if *status != 0 {
			w.WriteHeader(*status)
			return
		}
		if r.URL.Path == "/v1/embed" {
			b, _ := io.ReadAll(r.Body)
			*received = len(b)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": *model, "vector": []float32{0.6, 0.8}})
	}))
	t.Cleanup(h.Close)
	return h.URL
}

func TestEmbed(t *testing.T) {
	model, status, received := speaker.KnownModel, 0, 0
	url := service(t, &model, &status, &received)
	settings := json.RawMessage(`{"base_url":"` + url + `"}`)
	platform := provider.Config{Settings: settings, Secret: token, Platform: true}

	e, err := speaker.Open(t.Context(), httpembed.Name, platform, provider.Env{})
	require.NoError(t, err)
	m, err := e.Model(t.Context())
	require.NoError(t, err)
	require.Equal(t, speaker.KnownModel, m.Name)
	require.InDelta(t, 0.5, m.Thresholds.Adult, 1e-9)

	out, err := e.Embed(t.Context(), speaker.Audio{PCM: make([]int16, 48000), SampleRate: 48000})
	require.NoError(t, err)
	require.Equal(t, speaker.Vector{0.6, 0.8}, out.Vector)
	require.InDelta(t, 32000, received, 200, "resampled to 16 kHz")
	_, err = e.Embed(t.Context(), speaker.Audio{PCM: make([]int16, 40*16000), SampleRate: 16000})
	require.NoError(t, err)
	require.Equal(t, 30*16000*2, received)

	status = http.StatusServiceUnavailable
	_, err = e.Embed(t.Context(), speaker.Audio{PCM: make([]int16, 16000), SampleRate: 16000})
	require.Error(t, err)
	require.NotContains(t, err.Error(), token)

	// A model that was not measured needs thresholds of its own.
	status, model = 0, "another@1"
	_, err = e.Embed(t.Context(), speaker.Audio{PCM: make([]int16, 16000), SampleRate: 16000})
	require.ErrorContains(t, err, "thresholds")
	with, err := speaker.Open(t.Context(), httpembed.Name, provider.Config{Secret: token, Platform: true,
		Settings: json.RawMessage(`{"base_url":"` + url + `","accept":0.3,"margin":0.02,"adult":0.45}`)}, provider.Env{})
	require.NoError(t, err)
	m, err = with.Model(t.Context())
	require.NoError(t, err)
	require.Equal(t, speaker.Thresholds{Accept: 0.3, Margin: 0.02, Adult: 0.45, Family: 0.3, Same: 0.3, Similar: 0.45}, m.Thresholds)
}

// A tenant cannot reach a private address, and the platform's own set-up does
// not reach a public one in the clear.
func TestAddresses(t *testing.T) {
	for name, c := range map[string]struct {
		url      string
		platform bool
	}{
		"tenant plain":   {"http://127.0.0.1:1", false},
		"no scheme":      {"127.0.0.1:1", true},
		"user in url":    {"https://a:b@example.com", true},
		"query":          {"https://example.com/?a=1", true},
		"not http":       {"file:///etc/passwd", true},
		"nothing at all": {"", true},
	} {
		_, err := speaker.Open(t.Context(), httpembed.Name, provider.Config{
			Settings: json.RawMessage(`{"base_url":"` + c.url + `"}`), Secret: token, Platform: c.platform}, provider.Env{})
		require.Error(t, err, name)
	}
	refused := func(url string, platform bool) {
		e, err := speaker.Open(t.Context(), httpembed.Name, provider.Config{
			Settings: json.RawMessage(`{"base_url":"` + url + `"}`), Secret: token, Platform: platform}, provider.Env{})
		require.NoError(t, err)
		_, err = e.Model(t.Context())
		require.ErrorContains(t, err, "egress:", url)
	}
	refused("https://127.0.0.1:8100", false)
	refused("https://10.0.0.1", false)
	refused("http://93.184.216.34", true)
	refused("http://169.254.169.254", true)
}
