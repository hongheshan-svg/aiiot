package e2e

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

const (
	heard  = "Hello, can you hear me?" // what the demo recogniser hears
	answer = "Yes, I can."
	// long is a reply that leaves time to interrupt it.
	long = "Once there was a little fox who lived by a river. Every morning it counted the fish. " +
		"One day a big fish asked the fox for help. Together they built a bridge of stones."
	keyEnv = "E2E_MODEL_KEY"
)

// model is an OpenAI-compatible server that remembers what it was asked.
type model struct {
	mu            sync.Mutex
	reply         string
	requests      []modelRequest
	authorization string
}

type modelRequest struct {
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
}

func (m *model) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req modelRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	m.requests = append(m.requests, req)
	m.authorization = r.Header.Get("Authorization")
	reply := m.reply
	m.mu.Unlock()
	w.Header().Set("Content-Type", "text/event-stream")
	chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": reply}}}})
	fmt.Fprintf(w, "data: %s\n\n", chunk)
	fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":11,"completion_tokens":5}}`+"\n\n")
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func (m *model) say(reply string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reply = reply
}

func (m *model) last(t *testing.T) modelRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	require.NotEmpty(t, m.requests)
	return m.requests[len(m.requests)-1]
}

type output struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}

type server struct {
	// transport of the simulated toys: empty for the WebSocket, else mqtt.
	transport string
	binary    string
	pid       int // of serve
	env       []string
	logs      output
	// secrets must not show up in the server's log.
	mu      sync.Mutex
	secrets []string
}

func (s *server) secret(v string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v != "" {
		s.secrets = append(s.secrets, v)
	}
}

// command runs an operator command and returns its standard output.
func (s *server) command(args ...string) (string, error) {
	cmd := exec.Command(s.binary, args...)
	var out, errs bytes.Buffer
	cmd.Env, cmd.Stdout, cmd.Stderr = s.env, &out, &errs
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("aiiotd %s: %w: %s", args[0], err, errs.String())
	}
	return strings.TrimSpace(out.String()), nil
}

func (s *server) must(t *testing.T, args ...string) string {
	t.Helper()
	out, err := s.command(args...)
	require.NoError(t, err)
	return out
}

func freeAddr(t *testing.T) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { require.NoError(t, l.Close()) }()
	return l.Addr().String()
}

// over makes the server serve the transport its toys are to use. It is called
// before the server's first command.
func (s *server) over(t *testing.T, transport string) {
	s.transport = transport
	if transport == sim.TransportMQTT {
		s.env = append(s.env, "AIIOT_MQTT__LISTEN="+freeAddr(t), "AIIOT_MQTT__UDP__LISTEN=127.0.0.1:0")
	}
}

// choose has the devices of a product use the transport of the server.
func (s *server) choose(t *testing.T, product string) {
	t.Helper()
	if s.transport == sim.TransportMQTT {
		s.must(t, "product", "set", product, "--protocol-config", `{"transport":"mqtt"}`)
	}
}

// start runs `aiiotd serve` until the test ends.
func (s *server) start(t *testing.T, addr string) {
	cmd := exec.Command(s.binary, "serve")
	cmd.Env, cmd.Stdout, cmd.Stderr = s.env, &s.logs, &s.logs
	require.NoError(t, cmd.Start())
	s.pid = cmd.Process.Pid
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() {
		require.NoError(t, cmd.Process.Signal(syscall.SIGTERM))
		select {
		case err := <-exited:
			require.NoError(t, err, "%s", s.logs.String())
		case <-time.After(30 * time.Second):
			_ = cmd.Process.Kill()
			t.Error("the server did not stop")
		}
		logs := s.logs.String()
		s.mu.Lock()
		defer s.mu.Unlock()
		for i, secret := range s.secrets {
			require.NotContains(t, logs, secret, "secret %d was logged", i)
		}
		if t.Failed() {
			t.Log(logs)
		}
	})
	require.Eventually(t, func() bool {
		res, err := http.Get("http://" + addr + "/readyz")
		if err != nil {
			return false
		}
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
		return res.StatusCode == http.StatusOK
	}, 30*time.Second, 50*time.Millisecond, "not ready: %s", &s.logs)
}

// build compiles the server, with the given build tags.
func build(t *testing.T, tags string) string {
	once, _ := builds.LoadOrStore(tags, sync.OnceValues(func() (string, error) {
		dir, err := os.MkdirTemp(binaries, "")
		if err != nil {
			return "", err
		}
		binary := filepath.Join(dir, "aiiotd")
		cmd := exec.Command("go", "build", "-tags="+tags, "-o", binary, "github.com/hongheshan-svg/aiiot/cmd/aiiotd")
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("go build: %w: %s", err, out)
		}
		return binary, nil
	}))
	binary, err := once.(func() (string, error))()
	require.NoError(t, err)
	return binary
}

// The server is built once for each set of tags, into a directory that goes
// with the test process.
var (
	builds   sync.Map
	binaries string
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "aiiot-e2e")
	if err != nil {
		panic(err)
	}
	binaries = dir
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// tone is one second of 440 Hz at 16 kHz.
func tone() []int16 {
	pcm := make([]int16, 16000)
	for i := range pcm {
		pcm[i] = int16(8000 * math.Sin(2*math.Pi*440*float64(i)/16000))
	}
	return pcm
}

type run struct {
	identity sim.Identity
	ota      string
	scenario sim.Scenario
	// confirm activates the code the device shows.
	confirm bool
	// wait is how long the device waits for its activation.
	wait time.Duration
}

type outcome struct {
	result *sim.Result
	events []sim.Event
	codes  int
}

func (s *server) device(t *testing.T, r run) outcome {
	t.Helper()
	var mu sync.Mutex
	var o outcome
	if r.scenario.Speech == nil {
		r.scenario.Speech = tone()
	}
	if r.wait == 0 {
		r.wait = 20 * time.Second
	}
	d, err := sim.NewDevice(sim.Config{
		Identity: r.identity, OTAURL: r.ota, Scenario: r.scenario, Transport: s.transport,
		Timeouts: sim.Timeouts{Activation: r.wait, ActivationPending: 100 * time.Millisecond,
			ActivationFailed: 100 * time.Millisecond, Reply: 15 * time.Second, ReplyTotal: 30 * time.Second},
		OnEvent: func(e sim.Event) {
			mu.Lock()
			o.events = append(o.events, e)
			mu.Unlock()
			if e.Type == "activation" && e.State == "code" {
				code, _ := e.Detail["code"].(string)
				s.secret(`code=` + code)
				mu.Lock()
				o.codes++
				mu.Unlock()
				if r.confirm {
					if _, err := s.command("device", "confirm", code); err != nil {
						t.Error(err)
					}
				}
			}
		},
	})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	o.result = d.Run(ctx)
	return o
}

func identity(t *testing.T, n int) sim.Identity {
	id, err := sim.NewIdentity("", n)
	require.NoError(t, err)
	return id
}

// inOrder checks that each turn received the transcript, the emotion, the start
// of speech, a sentence, audio and the end of speech, in this order.
func inOrder(t *testing.T, events []sim.Event, turns int) {
	t.Helper()
	var got []string
	for _, e := range events {
		// With MQTT, audio travels apart from the messages and a packet can miss
		// its reply, which a device then drops.
		if e.Dir != sim.DirRecv || e.Type == "audio" && e.State == "dropped" {
			continue
		}
		name := e.Type
		if e.Type == "tts" {
			name += " " + e.State
		}
		switch name {
		case "stt", "llm", "tts start", "tts sentence_start", "audio", "tts stop":
			if len(got) == 0 || got[len(got)-1] != name {
				got = append(got, name)
			}
		}
	}
	// Audio and further sentences of one reply alternate.
	var once []string
	for i, name := range got {
		if name == "tts sentence_start" && i > 0 && got[i-1] == "audio" {
			continue
		}
		if name == "audio" && len(once) > 0 && once[len(once)-1] == "audio" {
			continue
		}
		once = append(once, name)
	}
	var want []string
	for range turns {
		want = append(want, "stt", "llm", "tts start", "tts sentence_start", "audio", "tts stop")
	}
	require.Equal(t, want, once)
}

func TestSQLite(t *testing.T) {
	parallel(t)
	scenario(t, config.Store{Driver: config.StoreSQLite}, "")
}

func TestMQTTSQLite(t *testing.T) {
	parallel(t)
	scenario(t, config.Store{Driver: config.StoreSQLite}, sim.TransportMQTT)
}

func TestPostgres(t *testing.T) {
	parallel(t)
	scenario(t, config.Store{Driver: config.StorePostgres, DSN: config.DSN(storetest.PostgresDSN(t))}, "")
}

func TestMQTTPostgres(t *testing.T) {
	parallel(t)
	scenario(t, config.Store{Driver: config.StorePostgres, DSN: config.DSN(storetest.PostgresDSN(t))}, sim.TransportMQTT)
}

func scenario(t *testing.T, db config.Store, transport string) {
	if testing.Short() {
		t.Skip("builds and runs the server")
	}
	data := t.TempDir()
	addr := freeAddr(t)
	llm := &model{reply: answer}
	vendor := httptest.NewServer(llm)
	t.Cleanup(vendor.Close)
	random := make([]byte, 24)
	_, err := rand.Read(random)
	require.NoError(t, err)
	apiKey := hex.EncodeToString(random)

	s := &server{binary: build(t, "demo")}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "AIIOT_") {
			s.env = append(s.env, v)
		}
	}
	s.env = append(s.env, "AIIOT_DATA_DIR="+data, "AIIOT_HTTP__LISTEN="+addr, "AIIOT_HTTP__PUBLIC_URL=http://"+addr,
		"AIIOT_OPS__LISTEN="+freeAddr(t), "AIIOT_STORE__DRIVER="+db.Driver,
		"AIIOT_XIAOZHI__REQUESTS_PER_MINUTE=100000", keyEnv+"="+apiKey)
	if db.DSN != "" {
		s.env = append(s.env, "AIIOT_STORE__DSN="+db.DSN.Reveal())
	} else {
		db.DSN = config.DSN(filepath.Join(data, "aiiot.db"))
	}
	s.secret(apiKey)
	s.over(t, transport)

	// A command in the wrong place must not work on an empty database.
	if db.Driver == config.StoreSQLite {
		_, err := s.command("device", "list")
		require.ErrorContains(t, err, "no database")
	}

	var setup struct {
		TenantID   string `json:"tenant_id"`
		AgentID    string `json:"agent_id"`
		ProductKey string `json:"product_key"`
		CheckInURL string `json:"check_in_url"`
	}
	require.NoError(t, json.Unmarshal([]byte(s.must(t, "setup", "--json", "--locale", "en-US")), &setup))
	require.Equal(t, "http://"+addr+"/d/"+setup.ProductKey+"/xiaozhi/ota/", setup.CheckInURL)
	_, err = s.command("setup")
	require.ErrorContains(t, err, "already")
	require.Empty(t, s.must(t, "device", "list"))
	s.choose(t, setup.ProductKey)

	s.start(t, addr)

	// Set up while the server runs: the tenant's model is now the test's.
	settings, err := json.Marshal(map[string]any{"base_url": vendor.URL, "model": "test-model"})
	require.NoError(t, err)
	out := s.must(t, "credential", "set", "--kind", "llm", "--provider", "openai_compat", "--name", "model",
		"--default", "--settings", string(settings), "--secret-env", keyEnv)
	require.NotContains(t, out, apiKey)
	require.Equal(t, out, s.must(t, "credential", "set", "--kind", "llm", "--provider", "openai_compat",
		"--name", "model", "--default"), "setting it again keeps settings and secret")

	toy := identity(t, 0)
	turns := 0
	converse := func(mode sim.ListenMode, n int) outcome {
		t.Helper()
		o := s.device(t, run{identity: toy, ota: setup.CheckInURL, confirm: true, scenario: sim.Scenario{
			Mode: mode, Turns: n, Expect: []string{sim.ExpectSTT, sim.ExpectLLM, sim.ExpectTTS, sim.ExpectAudio},
		}})
		require.NoError(t, o.result.Err, "%s", &s.logs)
		require.Len(t, o.result.Turns, n)
		for _, turn := range o.result.Turns {
			require.Equal(t, []string{heard}, turn.STT)
			require.Equal(t, answer, strings.Join(turn.Sentences, " "))
			require.NotEmpty(t, turn.Audio)
		}
		inOrder(t, o.events, n)
		turns += n
		return o
	}

	// Check-in, activation by code and a first conversation.
	first := converse(sim.ModeManual, 1)
	require.Equal(t, 1, first.codes)
	require.Equal(t, "Bearer "+apiKey, llm.authorization)
	system := llm.last(t).Messages[0]
	require.Equal(t, "system", system.Role)
	require.Contains(t, system.Content, "English", "the character has no language, so it follows the device")
	require.Contains(t, s.must(t, "device", "list"), toy.MAC+"\tactive")

	// A second connection continues the stored history.
	require.Zero(t, converse(sim.ModeAuto, 2).codes)
	var history []string
	for _, m := range llm.last(t).Messages[1:] {
		history = append(history, m.Role+": "+m.Content)
	}
	require.Len(t, history, 5, "two earlier turns and the new question: %v", history)
	require.Equal(t, "assistant: "+answer, history[1])

	converse(sim.ModeRealtime, 2)

	// An interruption: no audio arrives after it, which the simulator checks.
	llm.say(long)
	cut := s.device(t, run{identity: toy, ota: setup.CheckInURL, scenario: sim.Scenario{
		Mode: sim.ModeManual, Turns: 1, AbortAfter: time.Second,
		Expect: []string{sim.ExpectSTT, sim.ExpectTTS, sim.ExpectAudio},
	}})
	require.NoError(t, cut.result.Err, "%s", &s.logs)
	require.True(t, cut.result.Turns[0].Aborted)
	turns++

	records(t, db, turns)
	proofOfPossession(t, s, setup.ProductKey, setup.AgentID, addr)
}

// records checks what the conversations left in the database.
func records(t *testing.T, db config.Store, turns int) {
	t.Helper()
	s, err := store.Open(t.Context(), db, driver.Env{})
	require.NoError(t, err)
	defer func() { require.NoError(t, s.Close()) }()
	ctx := tenancy.Bypass(t.Context(), tenancy.Background)
	c := s.Client(ctx)
	assert.EventuallyWithT(t, func(collect *assert.CollectT) {
		messages, err := c.ChatMessage.Query().Order(ent.Asc(chatmessage.FieldID)).All(ctx)
		require.NoError(collect, err)
		require.Len(collect, messages, 2*turns)
		for i, m := range messages {
			if i%2 == 0 {
				require.Equal(collect, chatmessage.RoleUser, m.Role)
				require.Equal(collect, heard, m.Text)
				continue
			}
			require.Equal(collect, chatmessage.RoleAssistant, m.Role)
			require.NotEmpty(collect, m.LatencyMs)
		}
		// The interrupted reply holds only what was played.
		last := messages[len(messages)-1].Text
		require.True(collect, len(last) < len(long) && strings.HasPrefix(long, strings.TrimRight(last, "… ")), "%q", last)
		sessions, err := c.ChatSession.Query().All(ctx)
		require.NoError(collect, err)
		require.Len(collect, sessions, 4)
		for _, session := range sessions {
			require.NotNil(collect, session.EndedAt)
		}
		usage, err := c.UsageRecord.Query().All(ctx)
		require.NoError(collect, err)
		require.Len(collect, usage, 1)
		require.Positive(collect, usage[0].AsrSeconds)
		require.Positive(collect, usage[0].TtsChars)
		require.Positive(collect, usage[0].LlmInputTokens)
		require.Positive(collect, usage[0].LlmOutputTokens)
	}, 15*time.Second, 100*time.Millisecond)
}

// proofOfPossession runs a product that only activates devices with the key of
// their serial number.
func proofOfPossession(t *testing.T, s *server, plain, agent, addr string) {
	t.Helper()
	key := s.must(t, "product", "create", "--name", "Keyed toy", "--agent", agent, "--require-proof")
	require.NotEqual(t, plain, key)
	s.choose(t, key)
	ota := "http://" + addr + "/d/" + key + "/xiaozhi/ota/"
	const serial = "SN-E2E-1"
	encoded := s.must(t, "device", "serial-key", "--product", key, "--serial", serial)
	s.secret(encoded)
	hmacKey, err := hex.DecodeString(encoded)
	require.NoError(t, err)
	require.Len(t, hmacKey, 32)

	refused := func(id sim.Identity) {
		t.Helper()
		o := s.device(t, run{identity: id, ota: ota, confirm: true, wait: 2 * time.Second,
			scenario: sim.Scenario{Mode: sim.ModeManual, Turns: 1, Expect: []string{sim.ExpectTTS}}})
		require.Error(t, o.result.Err)
		require.Zero(t, o.codes, "no code without a proof")
		require.Empty(t, o.result.Turns, "and no conversation")
	}
	// No serial number at all, and a wrong key.
	refused(identity(t, 1))
	wrong := identity(t, 2)
	wrong.SerialNumber, wrong.HMACKey = serial, make([]byte, 32)
	refused(wrong)

	genuine := identity(t, 3)
	genuine.SerialNumber, genuine.HMACKey = serial, hmacKey
	o := s.device(t, run{identity: genuine, ota: ota, confirm: true,
		scenario: sim.Scenario{Mode: sim.ModeManual, Turns: 1, Expect: []string{sim.ExpectTTS, sim.ExpectAudio}}})
	require.NoError(t, o.result.Err, "%s", &s.logs)
	require.Equal(t, 1, o.codes)

	list := s.must(t, "device", "list")
	var active []string
	scan := bufio.NewScanner(strings.NewReader(list))
	for scan.Scan() {
		if f := strings.Split(scan.Text(), "\t"); f[1] == key && f[3] == "active" {
			active = append(active, f[2])
		}
	}
	require.Equal(t, []string{genuine.MAC}, active)
}
