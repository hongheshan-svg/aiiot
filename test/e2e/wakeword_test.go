package e2e

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

func TestWakeStatisticsSQLite(t *testing.T) {
	parallel(t)
	wakeStatistics(t, config.Store{Driver: config.StoreSQLite}, "")
}

func TestMQTTWakeStatisticsSQLite(t *testing.T) {
	parallel(t)
	wakeStatistics(t, config.Store{Driver: config.StoreSQLite}, sim.TransportMQTT)
}

func TestWakeStatisticsPostgres(t *testing.T) {
	parallel(t)
	wakeStatistics(t, config.Store{Driver: config.StorePostgres, DSN: config.DSN(storetest.PostgresDSN(t))}, "")
}

func TestMQTTWakeStatisticsPostgres(t *testing.T) {
	parallel(t)
	wakeStatistics(t, config.Store{Driver: config.StorePostgres, DSN: config.DSN(storetest.PostgresDSN(t))}, sim.TransportMQTT)
}

// wakeStatistics follows a wake-up of a simulated toy to what the operator and
// the parent are told about it.
func wakeStatistics(t *testing.T, db config.Store, transport string) {
	if testing.Short() {
		t.Skip("builds and runs the server")
	}
	data, addr := t.TempDir(), freeAddr(t)
	llm := &model{reply: answer}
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
		"AIIOT_OPS__LISTEN="+freeAddr(t), "AIIOT_STORE__DRIVER="+db.Driver, "AIIOT_VOICE__WAKE_CONSENT_VERSION=e2e-1",
		"AIIOT_VOICE__SETTINGS_MAX_AGE=1s", "AIIOT_VOICE__WAKE_CHECK_CONSENT_VERSION=e2e-check",
		"AIIOT_XIAOZHI__REQUESTS_PER_MINUTE=100000", keyEnv+"="+apiKey)
	if db.DSN != "" {
		s.env = append(s.env, "AIIOT_STORE__DSN="+db.DSN.Reveal())
	} else {
		s.env = append(s.env, "AIIOT_STORE__DSN="+filepath.Join(data, "aiiot.db"))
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

	consolePassword := rand.Text()
	s.secret(consolePassword)
	s.env = append(s.env, "E2E_CONSOLE_PASSWORD="+consolePassword)
	s.must(t, "account", "create", "--username", "toy.admin", "--role", "tenant_admin",
		"--password-env", "E2E_CONSOLE_PASSWORD")
	c := &console{t: t, base: "http://" + addr + "/api/admin/v1"}
	c.token = c.call(200, "POST", "/auth/login", map[string]any{"username": "toy.admin", "password": consolePassword})["access_token"].(string)
	s.secret(c.token)
	products := c.call(200, "GET", "/products", nil)["items"].([]any)
	require.Len(t, products, 1)
	product := "/products/" + products[0].(map[string]any)["id"].(string)

	a := &parent{t: t, base: "http://" + addr + "/api/app/v1", key: "e2e-app"}
	password := rand.Text()
	s.secret(password)
	a.token = a.call(201, "POST", "/auth/email/register", map[string]any{
		"email": "parent@example.com", "password": password, "nickname": "Parent"})["access_token"].(string)
	s.secret(a.token)

	toy := identity(t, 0)
	deviceID := ""
	play := func() {
		t.Helper()
		d, err := sim.NewDevice(sim.Config{Identity: toy, OTAURL: setup.CheckInURL, Transport: transport,
			Scenario: sim.Scenario{Mode: sim.ModeAuto, Turns: 1, AwaitAck: true, Speech: tone(), WakeAudio: tone()[:8000],
				WakeWord: wakeWord, Expect: []string{sim.ExpectSTT, sim.ExpectTTS, sim.ExpectAudio}},
			Timeouts: sim.Timeouts{Activation: 20 * time.Second, ActivationPending: 100 * time.Millisecond,
				ActivationFailed: 100 * time.Millisecond, Reply: 15 * time.Second, ReplyTotal: 30 * time.Second},
			OnEvent: func(e sim.Event) {
				if e.Type == "activation" && e.State == "code" {
					code, _ := e.Detail["code"].(string)
					s.secret("code=" + code)
					deviceID = a.call(201, "POST", "/devices/bind", map[string]any{"activation_code": code})["id"].(string)
				}
			}})
		require.NoError(t, err)
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		require.NoError(t, d.Run(ctx).Err, "%s", &s.logs)
	}
	totals := func() map[string]any {
		return c.call(200, "GET", product+"/wake-statistics", nil)["totals"].(map[string]any)
	}
	await := func(name string, want float64) {
		t.Helper()
		require.Eventually(t, func() bool { return totals()[name] == want }, 15*time.Second, 100*time.Millisecond,
			"%s: %v\n%s", name, totals(), &s.logs)
	}
	recordings := func() any {
		return c.call(200, "GET", product+"/wake-recordings", nil)["recordings"]
	}

	// Counted; neither checked nor recorded, both being off.
	play()
	await("wakes", 1)
	await("followed_by_speech", 1)
	require.Zero(t, totals()["second_check_accepted"])
	require.Zero(t, totals()["second_check_rejected"])
	require.Zero(t, totals()["second_check_failed"])
	require.Zero(t, recordings())

	// With a word of the product, the second check and the parent's consent.
	c.call(201, "POST", product+"/wake-words", map[string]any{"text": "Hi there", "language": "en-US"})
	c.call(200, "PUT", product+"/wake-settings", map[string]any{"model_id": nil, "sensitivity": "medium", "second_check": true})
	path := "/devices/" + deviceID + "/wake-word"
	a.call(200, "PUT", path+"/recording-consent", map[string]any{"version": "e2e-1"})
	time.Sleep(1100 * time.Millisecond) // the node keeps a product's settings this long
	play()
	await("wakes", 2)
	await("followed_by_speech", 2)
	require.Zero(t, totals()["second_check_accepted"].(float64)+totals()["second_check_rejected"].(float64)+
		totals()["second_check_failed"].(float64), "the parent has not agreed to the check")
	a.call(200, "PUT", path+"/second-check-consent", map[string]any{"version": "e2e-check", "provider": "fake"})
	play()
	await("wakes", 3)
	require.Eventually(t, func() bool {
		n := totals()
		return n["second_check_accepted"].(float64)+n["second_check_rejected"].(float64) == 1
	}, 15*time.Second, 100*time.Millisecond, "%v\n%s", totals(), &s.logs)
	require.Zero(t, totals()["second_check_failed"], "%s", &s.logs)
	require.Eventually(t, func() bool { return recordings() == float64(2) }, 15*time.Second, 100*time.Millisecond, "%s", &s.logs)

	a.call(204, "DELETE", path+"/recording-consent", nil)
	require.Zero(t, recordings())
}
