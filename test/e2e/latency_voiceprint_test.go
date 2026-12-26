package e2e

// The latency of a toy whose family is recognised by voice, with each setting of
// the lock:
//
//	AIIOT_BENCH_LATENCY=1 go test -v -count=1 -run VoiceprintLatency ./test/e2e/

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voicedevicesetting"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

const (
	benchApp = "bench-app"
	// What the speaker service is hoped to take, with its jitter.
	embedTime, embedJitter = 30, 10
)

type speakerSetup struct {
	lock string
	// hung: once the parent has enrolled, the service no longer answers.
	hung    bool
	hanging atomic.Bool
}

// embedding stands in for the speaker service: every voice is the same one.
func embedding(t *testing.T, hanging *atomic.Bool) string {
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if hanging.Load() {
			<-r.Context().Done()
			return
		}
		if r.URL.Path == "/v1/embed" {
			select {
			case <-time.After(time.Duration(embedTime-embedJitter+rand.N(2*embedJitter)) * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": "bench-1", "vector": []float32{1, 0}})
	}))
	t.Cleanup(h.Close)
	return h.URL
}

// call makes one request of a JSON API.
func call(t *testing.T, want int, method, url, token, contentType string, body []byte) map[string]any {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-App-Key", benchApp)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.Equal(t, want, res.StatusCode, "%s %s: %s", method, url, raw)
	out := map[string]any{}
	if len(raw) > 0 {
		require.NoError(t, json.Unmarshal(raw, &out))
	}
	return out
}

// prepare sets the service up in the console, signs a parent up who enrols, and
// gives them the toys.
func (p *speakerSetup) prepare(t *testing.T, s *server, base string, db *store.Store, own context.Context, devices []*ent.Device) {
	password := "a-password-made-for-this-run"
	s.env = append(s.env, "E2E_CONSOLE_PASSWORD="+password)
	s.must(t, "account", "create", "--username", "root.bench", "--role", "platform_admin", "--password-env", "E2E_CONSOLE_PASSWORD")
	raw := func(v any) []byte {
		b, err := json.Marshal(v)
		require.NoError(t, err)
		return b
	}
	for range 600 {
		if res, err := http.Get(base + "/api/admin/v1/openapi.json"); err == nil {
			res.Body.Close()
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	root := call(t, 200, "POST", base+"/api/admin/v1/auth/login", "", "application/json",
		raw(map[string]any{"username": "root.bench", "password": password}))["access_token"].(string)
	call(t, 201, "POST", base+"/api/admin/v1/platform/provider-credentials", root, "application/json",
		raw(map[string]any{"kind": "speaker", "provider": "voiceprint", "name": "bench",
			"secret": "a-token-made-for-this-run",
			"config": map[string]any{"base_url": embedding(t, &p.hanging), "accept": 0.4, "margin": 0.05, "adult": 0.5}}))

	app := base + "/api/app/v1"
	in := call(t, 201, "POST", app+"/auth/email/register", "", "application/json",
		raw(map[string]any{"email": "bench@example.com", "password": password, "nickname": "Bench"}))
	token := in["access_token"].(string)
	member := call(t, 201, "POST", app+"/members", token, "application/json",
		raw(map[string]any{"name": "Parent", "role": "adult"}))["id"].(string)
	var recording bytes.Buffer
	samples := append(make([]int16, 4800), append(append(tone(), tone()...), make([]int16, 4800)...)...)
	require.NoError(t, audio.WriteWAV(&recording, &audio.WAV{SampleRate: 16000, Channels: 1, Samples: samples}))
	var form bytes.Buffer
	m := multipart.NewWriter(&form)
	for i := range 3 {
		part, err := m.CreateFormFile("recordings", fmt.Sprintf("%d.wav", i))
		require.NoError(t, err)
		_, err = part.Write(recording.Bytes())
		require.NoError(t, err)
	}
	require.NoError(t, m.WriteField("consent", "true"))
	require.NoError(t, m.Close())
	call(t, 200, "PUT", app+"/members/"+member+"/voiceprint", token, m.FormDataContentType(), form.Bytes())
	p.hanging.Store(p.hung)

	c := db.Client(own)
	user := c.EndUser.Query().Where(enduser.Email("bench@example.com")).OnlyX(own)
	for _, d := range devices {
		c.DeviceBinding.Create().SetDeviceID(d.ID).SetUserID(user.ID).SetRole(devicebinding.RoleOwner).ExecX(own)
		c.VoiceDeviceSetting.Create().SetDeviceID(d.ID).SetVoiceLock(voicedevicesetting.VoiceLock(p.lock)).ExecX(own)
	}
}

func TestVoiceprintLatency(t *testing.T) {
	if os.Getenv("AIIOT_BENCH_LATENCY") == "" {
		t.Skip("set AIIOT_BENCH_LATENCY=1")
	}
	for _, c := range []struct {
		lock string
		hung bool
	}{{"off", false}, {"soft", false}, {"strict", false}, {"off", true}, {"soft", true}, {"strict", true}} {
		name := c.lock
		if c.hung {
			name += "-hung"
		}
		for _, transport := range []string{"", sim.TransportMQTT} {
			for _, toys := range []int{1, 50} {
				t.Run(fmt.Sprintf("%s/%s/%d", name, cmpOr(transport, "websocket"), toys), func(t *testing.T) {
					latency(t, transport, toys, 500, nil, &speakerSetup{lock: c.lock, hung: c.hung})
				})
			}
		}
	}
}
