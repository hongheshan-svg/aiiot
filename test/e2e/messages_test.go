package e2e

// The live message stream of a device, end to end: the admin API, the bus, the
// gateway and a simulated toy or DTU.

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

// stream is what a watch has sent so far.
type stream struct{ output }

// watch opens the message stream of a device and reads it until the test ends.
func (c *console) watch(device string) *stream {
	c.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/devices/"+device+"/messages", nil)
	require.NoError(c.t, err)
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	require.Equal(c.t, http.StatusOK, res.StatusCode)
	s, done := &stream{}, make(chan struct{})
	go func() {
		defer close(done)
		lines := bufio.NewScanner(res.Body)
		lines.Buffer(nil, 1<<20)
		for lines.Scan() {
			// Each data line is stamped with when it arrived.
			line := lines.Text()
			if strings.HasPrefix(line, "data: ") {
				line = time.Now().UTC().Format(time.RFC3339Nano) + " " + line
			}
			_, _ = s.Write([]byte(line + "\n"))
		}
	}()
	c.t.Cleanup(func() {
		cancel()
		<-done
		_ = res.Body.Close()
	})
	// From here the gateway has been told.
	require.Eventually(c.t, func() bool { return strings.Contains(s.String(), "event: watching") },
		10*time.Second, 20*time.Millisecond)
	time.Sleep(200 * time.Millisecond)
	return s
}

func (s *stream) shows(t *testing.T, wanted ...string) string {
	t.Helper()
	require.Eventually(t, func() bool {
		got := s.String()
		for _, w := range wanted {
			if !strings.Contains(got, w) {
				return false
			}
		}
		return true
	}, 20*time.Second, 100*time.Millisecond, "of %q, the stream is:\n%s", wanted, s)
	return s.String()
}

// account creates a console account beside the server.
func account(t *testing.T, s *server, base, name string) (*console, string) {
	t.Helper()
	password := rand.Text()
	s.secret(password)
	s.env = append(s.env, "E2E_CONSOLE_PASSWORD="+password)
	s.must(t, "account", "create", "--username", name, "--role", "tenant_admin", "--password-env", "E2E_CONSOLE_PASSWORD")
	s.env = s.env[:len(s.env)-1]
	c := &console{t: t, base: base + "/api/admin/v1"}
	c.token = c.call(200, "POST", "/auth/login", map[string]any{"username": name, "password": password})["access_token"].(string)
	s.secret(c.token)
	return c, c.call(200, "GET", "/me", nil)["id"].(string)
}

func TestMessageStreamOfAToy(t *testing.T) {
	parallel(t)
	if testing.Short() {
		t.Skip("builds and runs the server")
	}
	llm := &model{reply: answer}
	vendor := httptest.NewServer(llm)
	t.Cleanup(vendor.Close)
	addr := freeAddr(t)
	s := &server{binary: build(t, "demo")}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "AIIOT_") {
			s.env = append(s.env, v)
		}
	}
	apiKey := rand.Text()
	s.secret(apiKey)
	s.env = append(s.env, "AIIOT_DATA_DIR="+t.TempDir(), "AIIOT_HTTP__LISTEN="+addr, "AIIOT_HTTP__PUBLIC_URL=http://"+addr,
		"AIIOT_OPS__LISTEN="+freeAddr(t), "AIIOT_XIAOZHI__REQUESTS_PER_MINUTE=100000", keyEnv+"="+apiKey)
	var setup struct {
		CheckInURL string `json:"check_in_url"`
	}
	require.NoError(t, json.Unmarshal([]byte(s.must(t, "setup", "--json", "--locale", "en-US")), &setup))
	s.start(t, addr)
	settings, err := json.Marshal(map[string]any{"base_url": vendor.URL, "model": "test-model"})
	require.NoError(t, err)
	s.must(t, "credential", "set", "--kind", "llm", "--provider", "openai_compat", "--name", "model",
		"--default", "--settings", string(settings), "--secret-env", keyEnv)

	base := "http://" + addr
	plain, _ := account(t, s, base, "plain.admin")
	reader, readerID := account(t, s, base, "reader.admin")
	plain.call(200, "PATCH", "/accounts/"+readerID, map[string]any{"grants": []string{"conversation.read"}})

	toy := identity(t, 0)
	converse := func() outcome {
		o := s.device(t, run{identity: toy, ota: setup.CheckInURL, confirm: true, scenario: sim.Scenario{
			Mode: sim.ModeManual, Turns: 1, Expect: []string{sim.ExpectSTT, sim.ExpectTTS, sim.ExpectAudio},
		}})
		require.NoError(t, o.result.Err, "%s", &s.logs)
		return o
	}
	converse()
	devices := plain.call(200, "GET", "/devices?q="+toy.MAC, nil)["items"].([]any)
	require.Len(t, devices, 1)
	id := devices[0].(map[string]any)["id"].(string)

	hidden, full := plain.watch(id), reader.watch(id)
	converse()
	wanted := []string{`"kind":"check_in"`, `"kind":"connect"`, `"kind":"hello"`, `"kind":"listen"`, `"name":"stt"`,
		`"kind":"tool"`, `"kind":"audio"`, `"kind":"disconnect"`, `"name":"tts.stop"`}
	got := hidden.shows(t, wanted...)
	require.Contains(t, got, `"content":false`)
	require.Contains(t, got, "characters]")
	require.NotContains(t, got, heard)
	require.NotContains(t, got, answer)
	require.NotContains(t, got, apiKey)
	all := full.shows(t, wanted...)
	require.Contains(t, all, `"content":true`)
	require.Contains(t, all, heard)
	for _, stream := range []string{got, all} {
		require.NotContains(t, stream, "Bearer ey")
		require.NotContains(t, stream, "d1.")
	}

	// Sending the device back to the start ends both.
	plain.call(200, "POST", "/devices/"+id+"/reset", map[string]any{})
	hidden.shows(t, `"reason":"device_changed"`)
	full.shows(t, `"reason":"device_changed"`)
}

func TestMessageStreamOfADTU(t *testing.T) {
	parallel(t)
	if testing.Short() {
		t.Skip("builds and runs the server")
	}
	data, addr, dtuAddr := t.TempDir(), freeAddr(t), freeAddr(t)
	certFile, keyFile, err := gatewaytest.Certificate(t.TempDir())
	require.NoError(t, err)
	s := &server{binary: build(t, "")}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "AIIOT_") {
			s.env = append(s.env, v)
		}
	}
	s.env = append(s.env, "AIIOT_DATA_DIR="+data, "AIIOT_HTTP__LISTEN="+addr, "AIIOT_HTTP__PUBLIC_URL=http://"+addr,
		"AIIOT_OPS__LISTEN="+freeAddr(t), "AIIOT_DTU__LISTEN="+dtuAddr, "AIIOT_DTU__HEARTBEAT=1s",
		"AIIOT_DTU__RELOAD_INTERVAL=1s", "AIIOT_DTU__TLS__LISTEN="+freeAddr(t),
		"AIIOT_DTU__TLS__CERT_FILE="+certFile, "AIIOT_DTU__TLS__KEY_FILE="+keyFile)
	s.must(t, "tenant", "create", "--name", "Plant", "--slug", "plant")
	s.start(t, addr)
	c, _ := account(t, s, "http://"+addr, "plant.admin")

	gatewayProduct := c.call(201, "POST", "/products", map[string]any{"name": "Gateway", "key": "gateway-watch",
		"category": "industrial_gateway", "protocol_config": json.RawMessage(dtuLink)})
	meterProduct := c.call(201, "POST", "/products", map[string]any{"name": "Meter", "category": "modbus_meter",
		"thing_model": json.RawMessage(dtuMeterModel), "protocol_config": json.RawMessage(dtuMeterTable)})
	gateway := c.call(201, "POST", "/devices", map[string]any{"product_id": gatewayProduct["id"], "device_key": "SN-W-1"})["id"].(string)
	c.call(201, "POST", "/devices", map[string]any{"product_id": meterProduct["id"], "device_key": "W1",
		"parent_id": gateway, "address": "1"})
	encoded := s.must(t, "device", "serial-key", "--product", "gateway-watch", "--serial", "SN-W-1")
	s.secret(encoded)
	key, err := hex.DecodeString(encoded)
	require.NoError(t, err)

	// Watched while it is still away.
	got := c.watch(gateway)
	meter := sim.DefaultMeter(1, 11)
	meter.SetHolding(0, 2301)
	d, err := sim.NewDTU(sim.DTUConfig{Address: dtuAddr, Product: "gateway-watch", Serial: "SN-W-1", Key: key,
		Meters: []*sim.Meter{meter}, Retry: 100 * time.Millisecond})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	stop := func() {
		cancel()
		require.NoError(t, <-done)
	}
	all := got.shows(t, `"kind":"hello"`, `"kind":"connect"`, `"kind":"frame"`, `"hex":"0103`, `"registers":[2301`,
		`"kind":"property"`, `"sub":"1"`, `"voltage"`)
	require.NotContains(t, all, encoded)
	stop()
	got.shows(t, `"kind":"disconnect"`)
}
