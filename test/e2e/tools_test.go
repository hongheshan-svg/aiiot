package e2e

// The tools of a toy, end to end: the app API, the session runtime, the MCP
// capability, the xiaozhi adapter and a simulated toy, over a plain link.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

func TestDeviceToolsSQLite(t *testing.T) {
	parallel(t)
	deviceTools(t, config.Store{Driver: config.StoreSQLite}, "")
}

func TestMQTTDeviceToolsSQLite(t *testing.T) {
	parallel(t)
	deviceTools(t, config.Store{Driver: config.StoreSQLite}, sim.TransportMQTT)
}

func TestDeviceToolsPostgres(t *testing.T) {
	parallel(t)
	deviceTools(t, config.Store{Driver: config.StorePostgres, DSN: config.DSN(storetest.PostgresDSN(t))}, "")
}

func TestMQTTDeviceToolsPostgres(t *testing.T) {
	parallel(t)
	deviceTools(t, config.Store{Driver: config.StorePostgres, DSN: config.DSN(storetest.PostgresDSN(t))}, sim.TransportMQTT)
}

// toolModel is an OpenAI-compatible server that turns the volume to 20 with the
// first tool that can, and then says what became of it.
type toolModel struct {
	mu      sync.Mutex
	offered []string
	results []string
}

func (m *toolModel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
		Tools []struct {
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		} `json:"tools"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) == 0 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	delta, reason := map[string]any{"content": answer}, "stop"
	m.mu.Lock()
	m.offered = nil
	for _, tool := range req.Tools {
		m.offered = append(m.offered, tool.Function.Name)
	}
	if last := req.Messages[len(req.Messages)-1]; last.Role == "tool" {
		m.results = append(m.results, last.Content)
	} else if i := slices.IndexFunc(m.offered, func(s string) bool { return strings.Contains(s, "set_volume") }); i >= 0 {
		delta, reason = map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "call-1", "type": "function",
			"function": map[string]any{"name": m.offered[i], "arguments": `{"volume":20}`}}}}, "tool_calls"
	}
	m.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": delta}}})
	fmt.Fprintf(w, "data: %s\n\n", chunk)
	fmt.Fprintf(w, `data: {"choices":[{"index":0,"delta":{},"finish_reason":%q}],"usage":{"prompt_tokens":11,"completion_tokens":5}}`+"\n\n", reason)
	fmt.Fprint(w, "data: [DONE]\n\n")
}

// take returns what the model was offered last and the results it was given.
func (m *toolModel) take() (offered, results []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	offered, results = m.offered, m.results
	m.results = nil
	return offered, results
}

// parent is a signed-in client of the app API.
type parent struct {
	t                *testing.T
	base, key, token string
}

func (p *parent) call(want int, method, path string, in any) map[string]any {
	p.t.Helper()
	body, err := json.Marshal(in)
	require.NoError(p.t, err)
	req, err := http.NewRequestWithContext(p.t.Context(), method, p.base+path, bytes.NewReader(body))
	require.NoError(p.t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-App-Key", p.key)
	req.Header.Set("Idempotency-Key", "e2e-"+uuid.NewString())
	if p.token != "" {
		req.Header.Set("Authorization", "Bearer "+p.token)
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(p.t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	require.NoError(p.t, err)
	require.Equal(p.t, want, res.StatusCode, "%s %s: %s", method, path, raw)
	out := map[string]any{}
	if want != http.StatusNoContent {
		require.NoError(p.t, json.Unmarshal(raw, &out))
	}
	return out
}

func deviceTools(t *testing.T, db config.Store, transport string) {
	if testing.Short() {
		t.Skip("builds and runs the server")
	}
	data, addr := t.TempDir(), freeAddr(t)
	llm := &toolModel{}
	vendor := httptest.NewServer(llm)
	t.Cleanup(vendor.Close)
	s := &server{binary: build(t, "demo")}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "AIIOT_") {
			s.env = append(s.env, v)
		}
	}
	apiKey := rand.Text()
	s.secret(apiKey)
	s.env = append(s.env, "AIIOT_DATA_DIR="+data, "AIIOT_HTTP__LISTEN="+addr, "AIIOT_HTTP__PUBLIC_URL=http://"+addr,
		"AIIOT_OPS__LISTEN="+freeAddr(t), "AIIOT_STORE__DRIVER="+db.Driver,
		"AIIOT_XIAOZHI__REQUESTS_PER_MINUTE=100000", keyEnv+"="+apiKey)
	if db.DSN != "" {
		s.env = append(s.env, "AIIOT_STORE__DSN="+db.DSN.Reveal())
	} else {
		db.DSN = config.DSN(filepath.Join(data, "aiiot.db"))
	}
	s.over(t, transport)
	var setup struct {
		ProductKey string `json:"product_key"`
		CheckInURL string `json:"check_in_url"`
	}
	require.NoError(t, json.Unmarshal([]byte(s.must(t, "setup", "--json", "--locale", "en-US", "--app-key", "e2e-app")), &setup))
	s.choose(t, setup.ProductKey)
	s.start(t, addr)
	settings, err := json.Marshal(map[string]any{"base_url": vendor.URL, "model": "test-model"})
	require.NoError(t, err)
	s.must(t, "credential", "set", "--kind", "llm", "--provider", "openai_compat", "--name", "model",
		"--default", "--settings", string(settings), "--secret-env", keyEnv)

	a := &parent{t: t, base: "http://" + addr + "/api/app/v1", key: "e2e-app"}
	password := rand.Text()
	s.secret(password)
	a.token = a.call(201, "POST", "/auth/email/register", map[string]any{
		"email": "parent@example.com", "password": password, "nickname": "Parent"})["access_token"].(string)
	s.secret(a.token)

	// More tools than fit into one reply of the firmware, and one that the
	// category of toys hides.
	extra := []sim.Tool{{Name: "self.upgrade_firmware", Description: "Upgrade.", UserOnly: true,
		Properties: []sim.Property{{Name: "url", Type: sim.TypeString}}, Call: func(map[string]any) (any, error) { return true, nil }}}
	extra = append(extra, sim.FillerTools(12)...)
	codes := make(chan string, 1)
	// connect runs a toy until stop is called or its scenario is over.
	connect := func(scenario sim.Scenario) (d *sim.Device, done chan *sim.Result, stop func()) {
		t.Helper()
		scenario.Speech = tone()
		d, err := sim.NewDevice(sim.Config{Identity: identity(t, 0), OTAURL: setup.CheckInURL, Transport: transport, Scenario: scenario, Tools: extra,
			Timeouts: sim.Timeouts{Activation: 20 * time.Second, ActivationPending: 100 * time.Millisecond,
				ActivationFailed: 100 * time.Millisecond, Reply: 15 * time.Second, ReplyTotal: 30 * time.Second},
			OnEvent: func(e sim.Event) {
				if e.Type == "activation" && e.State == "code" {
					code, _ := e.Detail["code"].(string)
					s.secret("code=" + code)
					select {
					case codes <- code:
					default:
					}
				}
			}})
		require.NoError(t, err)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		done = make(chan *sim.Result, 1)
		ended := make(chan struct{})
		go func() { defer close(ended); done <- d.Run(ctx) }()
		stop = func() { cancel(); <-ended }
		t.Cleanup(stop)
		return d, done, stop
	}
	eventually := func(what string, f func() bool) {
		t.Helper()
		require.Eventually(t, f, 20*time.Second, 100*time.Millisecond, "%s: %s", what, &s.logs)
	}

	// The product does not allow control over a plain link, which this one is.
	toy, _, stop := connect(sim.Scenario{Mode: sim.ModeManual, Linger: time.Minute})
	var path string
	select {
	case code := <-codes:
		path = "/devices/" + a.call(201, "POST", "/devices/bind", map[string]any{"activation_code": code})["id"].(string)
	case <-time.After(20 * time.Second):
		t.Fatal("the toy showed no code")
	}
	online := func(want bool) {
		t.Helper()
		eventually("presence", func() bool { return a.call(200, "GET", path, nil)["online"] == want })
	}
	online(true)
	services := func() (ids []string) {
		for _, v := range a.call(200, "GET", path+"/services?limit=100", nil)["items"].([]any) {
			ids = append(ids, v.(map[string]any)["id"].(string))
		}
		return ids
	}
	eventually("the tools are listed", func() bool { return slices.Contains(services(), "self.extra.t11") })
	list := services()
	require.Subset(t, list, []string{"self.get_device_status", "self.audio_speaker.set_volume", "self.screen.set_brightness", "self.reboot"})
	require.NotContains(t, list, "self.upgrade_firmware", "hidden by the operator")

	out := a.call(200, "PUT", path+"/properties", map[string]any{"volume": 30})
	require.Empty(t, out["desired"], "refused, so nobody waits for it")
	require.NotContains(t, out["reported"], "volume")
	require.Equal(t, 70, toy.Status().Volume)
	refused(t, db)

	// With the consent of the operator it goes through, on the same connection.
	s.must(t, "product", "set", setup.ProductKey, "--allow-plaintext-control")
	out = a.call(200, "PUT", path+"/properties", map[string]any{"volume": 30})
	require.EqualValues(t, 30, out["reported"].(map[string]any)["volume"])
	require.Empty(t, out["desired"])
	require.Equal(t, 30, toy.Status().Volume)
	reported := func(id string, want any) {
		t.Helper()
		eventually(id, func() bool {
			shadow := a.call(200, "GET", path+"/shadow", nil)
			desired := shadow["desired"].(map[string]any)
			_, waiting := desired[id]
			return shadow["reported"].(map[string]any)[id] == want && !waiting
		})
	}
	reported("battery", 90.0) // the reading after the call brings the others too
	reported("brightness", 75.0)

	invoke := func(want int, service string, arguments map[string]any) map[string]any {
		t.Helper()
		return a.call(want, "POST", path+"/services/"+service+"/invoke", map[string]any{"arguments": arguments})
	}
	require.Equal(t, true, invoke(200, "self.screen.set_brightness", map[string]any{"brightness": 40})["result"])
	reported("brightness", 40.0)
	invoke(200, "self.reboot", map[string]any{})
	require.Equal(t, 1, toy.Status().Reboots, "a user may")
	require.Equal(t, "device.service_not_found", invoke(404, "self.upgrade_firmware", map[string]any{"url": "http://example.invalid"})["code"])

	// While the toy is away the value waits, and is set when it is back.
	stop()
	online(false)
	out = a.call(200, "PUT", path+"/properties", map[string]any{"volume": 55})
	require.EqualValues(t, 55, out["desired"].(map[string]any)["volume"])
	toy, _, stop = connect(sim.Scenario{Mode: sim.ModeManual, Linger: time.Minute})
	reported("volume", 55.0)
	require.Equal(t, 55, toy.Status().Volume)
	stop()
	online(false)

	// The model turns the volume down in a conversation. A wake-up takes longer
	// than the discovery with a person; here the first turn may be too early.
	toy, done, _ := connect(sim.Scenario{Mode: sim.ModeManual, Turns: 2, Linger: 3 * time.Second,
		Expect: []string{sim.ExpectSTT, sim.ExpectTTS, sim.ExpectAudio}})
	result := <-done
	require.NoError(t, result.Err, "%s", &s.logs)
	offered, results := llm.take()
	require.NotEmpty(t, results)
	require.Equal(t, "true", results[len(results)-1])
	require.Equal(t, 20, toy.Status().Volume)
	joined := strings.Join(offered, " ")
	require.Contains(t, joined, "set_brightness")
	require.NotContains(t, joined, "reboot", "only for the user")
	require.NotContains(t, joined, "upgrade_firmware")
	reported("volume", 20.0)

	// Without the consent the model is told that it did not work, once per turn.
	online(false)
	s.must(t, "product", "set", setup.ProductKey, "--allow-plaintext-control=false")
	toy, done, _ = connect(sim.Scenario{Mode: sim.ModeManual, Turns: 2,
		Expect: []string{sim.ExpectSTT, sim.ExpectTTS, sim.ExpectAudio}})
	result = <-done
	require.NoError(t, result.Err, "%s", &s.logs)
	_, results = llm.take()
	require.NotEmpty(t, results)
	require.LessOrEqual(t, len(results), 2)
	require.Contains(t, results[len(results)-1], "do not try again")
	require.Equal(t, 70, toy.Status().Volume)
}

// refused checks that the one command there is has failed for the link.
func refused(t *testing.T, db config.Store) {
	t.Helper()
	s, err := store.Open(t.Context(), db, driver.Env{})
	require.NoError(t, err)
	defer func() { require.NoError(t, s.Close()) }()
	ctx := tenancy.Bypass(t.Context(), tenancy.Background)
	cmd, err := s.Client(ctx).PendingCommand.Query().Only(ctx)
	require.NoError(t, err)
	require.Equal(t, pendingcommand.StatusFailed, cmd.Status)
	require.Equal(t, "link_not_encrypted", cmd.ErrorCode)
}
