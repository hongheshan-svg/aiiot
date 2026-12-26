package e2e

// Resetting a device ends its open session: at once through the admin API.
// `device reset` runs beside the server and cannot reach the embedded bus, so
// there the session ends at its next renewal of presence.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/sim"
)

// connected runs a server with these settings and a toy with an open session.
func connected(t *testing.T, transport string, settings ...string) (s *server, base string, toy sim.Identity, session *sim.Session) {
	t.Helper()
	data, addr := t.TempDir(), freeAddr(t)
	s = &server{binary: build(t, "demo")}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "AIIOT_") {
			s.env = append(s.env, v)
		}
	}
	s.env = append(s.env, "AIIOT_DATA_DIR="+data, "AIIOT_HTTP__LISTEN="+addr, "AIIOT_HTTP__PUBLIC_URL=http://"+addr,
		"AIIOT_OPS__LISTEN="+freeAddr(t))
	s.env = append(s.env, settings...)
	s.over(t, transport)
	var setup struct {
		CheckInURL string `json:"check_in_url"`
		ProductKey string `json:"product_key"`
	}
	require.NoError(t, json.Unmarshal([]byte(s.must(t, "setup", "--json", "--locale", "en-US", "--app-key", "e2e-app")), &setup))
	s.choose(t, setup.ProductKey)
	s.start(t, addr)

	toy = identity(t, 0)
	d, err := sim.NewDevice(sim.Config{Identity: toy, OTAURL: setup.CheckInURL, Transport: transport, Scenario: sim.Scenario{Speech: tone()}})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)
	answer, err := d.CheckIn(ctx)
	require.NoError(t, err)
	require.NotNil(t, answer.Activation, "%s", &s.logs)
	s.secret("code=" + answer.Activation.Code)
	s.must(t, "device", "confirm", answer.Activation.Code)
	answer, err = d.CheckIn(ctx)
	require.NoError(t, err)
	s.secret(answer.MQTT.String("password"))
	t.Cleanup(d.Disconnect)
	session, err = d.Connect(ctx)
	require.NoError(t, err, "%s", &s.logs)
	t.Cleanup(func() { _ = session.Close() })
	return s, "http://" + addr, toy, session
}

func TestResetThroughTheAPIEndsTheSessionAtOnce(t *testing.T) {
	parallel(t)
	resetThroughAPI(t, "")
}

func TestMQTTResetThroughTheAPIEndsTheSessionAtOnce(t *testing.T) {
	parallel(t)
	resetThroughAPI(t, sim.TransportMQTT)
}

func resetThroughAPI(t *testing.T, transport string) {
	if testing.Short() {
		t.Skip("builds and runs the server")
	}
	// The renewal of presence, at its default of minutes, cannot be what ends it.
	s, base, toy, session := connected(t, transport)
	password := rand.Text()
	s.secret(password)
	s.env = append(s.env, "E2E_CONSOLE_PASSWORD="+password)
	s.must(t, "account", "create", "--username", "toy.admin", "--role", "tenant_admin",
		"--password-env", "E2E_CONSOLE_PASSWORD")
	c := &console{t: t, base: base + "/api/admin/v1"}
	c.token = c.call(200, "POST", "/auth/login", map[string]any{"username": "toy.admin", "password": password})["access_token"].(string)
	s.secret(c.token)
	devices := c.call(200, "GET", "/devices?q="+toy.MAC, nil)["items"].([]any)
	require.Len(t, devices, 1)
	id := devices[0].(map[string]any)["id"].(string)
	require.NoError(t, session.Wait(t.Context(), time.Second), "it stays connected")

	c.call(200, "POST", "/devices/"+id+"/reset", map[string]any{})
	started := time.Now()
	require.Error(t, session.Wait(t.Context(), 20*time.Second), "%s", &s.logs)
	require.Less(t, time.Since(started), 10*time.Second)
}

func TestResetByCommandEndsTheSessionAtTheNextRenewal(t *testing.T) {
	parallel(t)
	resetByCommand(t, "")
}

func TestMQTTResetByCommandEndsTheSessionAtTheNextRenewal(t *testing.T) {
	parallel(t)
	resetByCommand(t, sim.TransportMQTT)
}

func resetByCommand(t *testing.T, transport string) {
	if testing.Short() {
		t.Skip("builds and runs the server")
	}
	s, _, toy, session := connected(t, transport, "AIIOT_GATEWAY__PRESENCE_INTERVAL=4s")
	require.Contains(t, s.must(t, "device", "reset", toy.MAC, "--yes"), "within 4s at the latest")
	require.Error(t, session.Wait(t.Context(), 20*time.Second), "%s", &s.logs)
}
