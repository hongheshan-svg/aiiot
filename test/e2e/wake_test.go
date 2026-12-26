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

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

func TestWakeAndResetSQLite(t *testing.T) {
	parallel(t)
	wakeAndReset(t, config.Store{Driver: config.StoreSQLite}, "")
}

func TestMQTTWakeAndResetSQLite(t *testing.T) {
	parallel(t)
	wakeAndReset(t, config.Store{Driver: config.StoreSQLite}, sim.TransportMQTT)
}

func TestWakeAndResetPostgres(t *testing.T) {
	parallel(t)
	wakeAndReset(t, config.Store{Driver: config.StorePostgres, DSN: config.DSN(storetest.PostgresDSN(t))}, "")
}

func TestMQTTWakeAndResetPostgres(t *testing.T) {
	parallel(t)
	wakeAndReset(t, config.Store{Driver: config.StorePostgres, DSN: config.DSN(storetest.PostgresDSN(t))}, sim.TransportMQTT)
}

// wakeWord is what the firmware's Chinese builds listen for; here it is only
// the text of listen/detect.
const wakeWord = "hi there"

func wakeAndReset(t *testing.T, db config.Store, transport string) {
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

	// play runs a toy; a code that it shows is bound by the parent.
	toy := identity(t, 0)
	deviceID := ""
	play := func(id sim.Identity, scenario sim.Scenario) (*sim.Result, []sim.Event, int) {
		t.Helper()
		scenario.Speech, scenario.WakeAudio, scenario.WakeWord = tone(), tone()[:8000], wakeWord
		var events []sim.Event
		codes := 0
		d, err := sim.NewDevice(sim.Config{Identity: id, OTAURL: setup.CheckInURL, Transport: transport, Scenario: scenario,
			Timeouts: sim.Timeouts{Activation: 20 * time.Second, ActivationPending: 100 * time.Millisecond,
				ActivationFailed: 100 * time.Millisecond, Reply: 15 * time.Second, ReplyTotal: 30 * time.Second},
			OnEvent: func(e sim.Event) {
				events = append(events, e)
				if e.Type == "activation" && e.State == "code" {
					codes++
					code, _ := e.Detail["code"].(string)
					s.secret("code=" + code)
					deviceID = a.call(201, "POST", "/devices/bind", map[string]any{"activation_code": code})["id"].(string)
				}
			}})
		require.NoError(t, err)
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		return d.Run(ctx), events, codes
	}
	want := []string{sim.ExpectSTT, sim.ExpectTTS, sim.ExpectAudio}

	// Wake, the acknowledgement, a question and its answer.
	result, events, codes := play(toy, sim.Scenario{Mode: sim.ModeAuto, Turns: 1, AwaitAck: true, Expect: want})
	require.NoError(t, result.Err, "%s", &s.logs)
	require.Equal(t, 1, codes)
	require.Equal(t, []string{"I'm here."}, result.Ack.Sentences)
	require.Empty(t, result.Ack.STT, "the audio of the wake word is not heard")
	require.Equal(t, []string{heard}, result.Turns[0].STT)
	require.Equal(t, answer, strings.Join(result.Turns[0].Sentences, " "))
	var sent []string
	for _, e := range events {
		if e.Dir == sim.DirSend && (e.Type == "audio" || e.Type == "listen") {
			if name := strings.TrimSpace(e.Type + " " + e.State); len(sent) == 0 || sent[len(sent)-1] != name {
				sent = append(sent, name)
			}
		}
	}
	require.Equal(t, []string{"audio", "listen detect", "listen start"}, sent[:3], "as the firmware does")
	llm.mu.Lock()
	require.Len(t, llm.requests, 1, "the acknowledgement asks no model")
	llm.mu.Unlock()
	require.Len(t, llm.last(t).Messages, 2, "and is no turn: the prompt and the question")

	// Speaking over the acknowledgement: a device with echo cancellation is
	// heard while it plays.
	agent := s.must(t, "agent", "create", "--name", "Talker", "--greeting", long)
	s.must(t, "product", "set", setup.ProductKey, "--agent", agent)
	whole, _, _ := play(toy, sim.Scenario{Mode: sim.ModeRealtime, AwaitAck: true})
	require.NoError(t, whole.Err, "%s", &s.logs)
	over, events, _ := play(toy, sim.Scenario{Mode: sim.ModeRealtime, Turns: 1, SpeakOverAck: true, Expect: want})
	require.NoError(t, over.Err, "%s", &s.logs)
	require.Equal(t, []string{heard}, over.Turns[0].STT)
	require.Contains(t, strings.Join(over.Turns[0].Sentences, " "), answer)
	heardOfAck := 0
	for _, e := range events {
		if e.Dir == sim.DirRecv && e.Type == "tts" && e.State == "stop" {
			break
		}
		if e.Dir == sim.DirRecv && e.Type == "audio" {
			heardOfAck++
		}
	}
	require.Positive(t, heardOfAck)
	require.Less(t, heardOfAck, whole.Ack.RecvFrames, "it was cut short")

	// The board is erased: a new client id, which the bound device's owner does
	// not know about.
	database, err := store.Open(t.Context(), db, driver.Env{})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, database.Close()) })
	all := tenancy.Bypass(t.Context(), tenancy.Background)
	messages := func() int { return database.Client(all).ChatMessage.Query().CountX(all) }
	require.Eventually(t, func() bool { return messages() >= 4 }, 10*time.Second, 100*time.Millisecond)

	erased := toy
	erased.ClientID = uuid.NewString()
	plain := sim.Scenario{Mode: sim.ModeAuto, Turns: 1, Expect: want}
	refused, _, codes := play(erased, plain)
	require.Error(t, refused.Err)
	require.Zero(t, codes)
	// The log of the server arrives through a pipe, after its reply may have.
	require.Eventually(t, func() bool { return strings.Contains(s.logs.String(), "check-in with another client id") },
		5*time.Second, 20*time.Millisecond)

	_, err = s.command("device", "reset", toy.MAC)
	require.ErrorContains(t, err, "--yes")
	require.ErrorContains(t, err, "bindings 1")
	require.GreaterOrEqual(t, messages(), 4)
	require.Contains(t, s.must(t, "device", "reset", deviceID, "--yes"), "reset")
	require.Zero(t, messages(), "the old conversations are gone")

	back, _, codes := play(erased, plain)
	require.NoError(t, back.Err, "%s", &s.logs)
	require.Equal(t, 1, codes)
	require.Equal(t, []string{heard}, back.Turns[0].STT)
	require.Eventually(t, func() bool { return messages() == 2 }, 10*time.Second, 100*time.Millisecond)
}
