package e2e

// How long a toy takes to start answering, from the last voiced frame it sent
// to the first audio frame it got, with pretend vendors that take as long as
// real ones are hoped to. See docs/latency.md. It runs only when asked, on a
// machine that is not busy:
//
//	AIIOT_BENCH_LATENCY=1 go test -v -count=1 -run Latency ./test/e2e/

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

// The pretend vendors, in milliseconds: delay and how much it varies.
const (
	asrLag, asrFinal, asrJitter = 100, 100, 40
	modelFirst, modelJitter     = 350, 100
	ttsFirst, ttsJitter         = 200, 60
)

var parts = []string{"I saw a dog", " in the park"}

// speech is tones, without or with a pause of this length in the middle.
func speech(length, pause time.Duration) []int16 {
	stretch := slices.Concat(tone(), tone())[:int(length/time.Millisecond)*16]
	out := slices.Clone(stretch)
	if pause > 0 {
		out = append(out, make([]int16, int(pause/time.Millisecond)*16)...)
		out = append(out, stretch...)
	}
	return out
}

func TestLatency(t *testing.T) {
	if os.Getenv("AIIOT_BENCH_LATENCY") == "" {
		t.Skip("set AIIOT_BENCH_LATENCY=1")
	}
	// Before: the end is left to the vendor's 800 ms, nothing is made ahead.
	before := []string{"AIIOT_VOICE__SPECULATE_SILENCE=0s", "AIIOT_VOICE__CONFIRM_SILENCE=0s"}
	for _, mode := range []struct {
		name      string
		env       []string
		endWindow int
	}{{"before", before, 800}, {"after", nil, 500}} {
		for _, transport := range []string{"", sim.TransportMQTT} {
			for _, toys := range []int{1, 50} {
				name := fmt.Sprintf("%s/%s/%d", mode.name, cmpOr(transport, "websocket"), toys)
				t.Run(name, func(t *testing.T) { latency(t, transport, toys, mode.endWindow, mode.env, nil) })
			}
		}
	}
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// latency measures. With speakers, the toys belong to a user whose voice is
// recognised.
func latency(t *testing.T, transport string, toys, endWindow int, env []string, speakers *speakerSetup) {
	var asked atomic.Int64
	vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			return
		}
		asked.Add(1)
		select {
		case <-time.After(time.Duration(modelFirst-modelJitter+rand.N(2*modelJitter)) * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, s := range []string{"😊 What a lovely dog you saw, ", "tell me what colour it was."} {
			chunk, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": s}}}})
			fmt.Fprintf(w, "data: %s\n\n", chunk)
			w.(http.Flusher).Flush()
			time.Sleep(30 * time.Millisecond)
		}
		fmt.Fprint(w, `data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(vendor.Close)

	data, addr, ops := t.TempDir(), freeAddr(t), freeAddr(t)
	s := &server{binary: build(t, "demo")}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "AIIOT_") {
			s.env = append(s.env, v)
		}
	}
	s.env = append(s.env, "AIIOT_DATA_DIR="+data, "AIIOT_HTTP__LISTEN="+addr, "AIIOT_HTTP__PUBLIC_URL=http://"+addr,
		"AIIOT_OPS__LISTEN="+ops, "AIIOT_LOG__LEVEL=warn", "AIIOT_XIAOZHI__REQUESTS_PER_MINUTE=100000",
		"AIIOT_MQTT__CONNECTIONS_PER_SOURCE=1000", keyEnv+"=not-a-real-key")
	s.env = append(s.env, env...)
	s.over(t, transport)
	var setup struct {
		CheckInURL string `json:"check_in_url"`
		ProductKey string `json:"product_key"`
	}
	require.NoError(t, json.Unmarshal([]byte(s.must(t, "setup", "--json", "--locale", "en-US", "--app-key", benchApp)), &setup))
	s.choose(t, setup.ProductKey)

	db, err := store.Open(t.Context(), config.Store{Driver: config.StoreSQLite,
		DSN: config.DSN(filepath.Join(data, "aiiot.db"))}, driver.Env{})
	require.NoError(t, err)
	all := tenancy.Bypass(t.Context(), tenancy.Background)
	p := db.Client(all).Product.Query().Where(product.Key(setup.ProductKey)).OnlyX(all)
	own := tenancy.WithTenant(t.Context(), p.TenantID)
	// At least three, so that each kind of speech is heard.
	devices := max(toys, 3)
	identities := make([]sim.Identity, devices)
	var create []*ent.DeviceCreate
	for i := range identities {
		identities[i] = identity(t, i)
		create = append(create, db.Client(own).Device.Create().SetProductID(p.ID).SetDeviceKey(identities[i].MAC).
			SetStatus(entdevice.StatusActive).SetClientID(identities[i].ClientID))
	}
	created := db.Client(own).Device.CreateBulk(create...).SaveX(own)
	if speakers != nil {
		tenantID, _ := tenancy.Tenant(own)
		every := tenancy.Bypass(own, tenancy.Background)
		db.Client(every).Tenant.UpdateOneID(tenantID).SetPlatformServices(true).ExecX(every)
		brand := db.Client(own).Brand.Query().OnlyX(own)
		db.Client(own).Brand.UpdateOne(brand).SetFeatures(append(brand.Features, "voiceprint")).ExecX(own)
		s.start(t, addr)
		speakers.prepare(t, s, "http://"+addr, db, own, created)
		require.NoError(t, db.Close())
	} else {
		require.NoError(t, db.Close())
		s.start(t, addr)
	}

	set := func(kind, provider string, settings map[string]any, extra ...string) {
		raw, err := json.Marshal(settings)
		require.NoError(t, err)
		s.must(t, append([]string{"credential", "set", "--kind", kind, "--provider", provider, "--name", "bench-" + kind,
			"--default", "--settings", string(raw)}, extra...)...)
	}
	set("asr", "fake", map[string]any{"parts": parts, "lag_ms": asrLag, "end_window_ms": endWindow,
		"final_delay_ms": asrFinal, "jitter_ms": asrJitter})
	set("tts", "fake", map[string]any{"delay_ms": ttsFirst, "jitter_ms": ttsJitter, "per_char_ms": 25})
	set("llm", "openai_compat", map[string]any{"base_url": vendor.URL, "model": "bench"}, "--secret-env", keyEnv)

	// A child's short sentence, or one long enough for the voice to be compared.
	stretch := 800 * time.Millisecond
	if speakers != nil {
		stretch = 1600 * time.Millisecond
	}
	// Without a pause, and with one that a child makes in a sentence.
	pauses := []time.Duration{0, 300 * time.Millisecond, 420 * time.Millisecond}
	turns := 4
	if toys == 1 {
		turns = 8
	}
	var mu sync.Mutex
	var waits []float64
	var cut, failed, silent int
	run := func(i int) {
		pause := pauses[i%len(pauses)]
		d, err := sim.NewDevice(sim.Config{Identity: identities[i], OTAURL: setup.CheckInURL, Transport: transport,
			Scenario: sim.Scenario{Speech: speech(stretch, pause), Mode: sim.ModeAuto, Turns: turns},
			Timeouts: sim.Timeouts{Reply: 15 * time.Second, ReplyTotal: 30 * time.Second}})
		require.NoError(t, err)
		result := d.Run(t.Context())
		mu.Lock()
		defer mu.Unlock()
		if result.Err != nil {
			failed++
			t.Log(result.Err)
		}
		want := parts[0]
		if pause > 0 {
			want += parts[1]
		}
		for _, turn := range result.Turns {
			switch {
			case turn.FirstAudioMS == nil:
				silent++ // no time to tell of
			case len(turn.STT) == 0 || turn.STT[len(turn.STT)-1] != want:
				cut++ // answered before the child had finished
			default:
				waits = append(waits, *turn.FirstAudioMS)
			}
		}
	}
	if toys == 1 {
		for i := range devices {
			run(i)
		}
	} else {
		var wg sync.WaitGroup
		for i := range devices {
			wg.Go(func() {
				time.Sleep(time.Duration(i) * 40 * time.Millisecond)
				run(i)
			})
		}
		wg.Wait()
	}
	require.Zero(t, failed)
	require.NotEmpty(t, waits)
	slices.Sort(waits)
	at := func(q float64) float64 { return waits[max(0, int(math.Ceil(q*float64(len(waits))))-1)] }
	over := 0
	for _, w := range waits {
		if w > 900 {
			over++
		}
	}
	counts := scrape(t, ops)
	t.Logf("RESULT turns=%d p50=%.0f p95=%.0f p99=%.0f over900=%d silent=%d cut=%d model_requests=%d %s",
		len(waits), at(.5), at(.95), at(.99), over, silent, cut, asked.Load(), counts)
}

// scrape returns the speculation counters of the server.
func scrape(t *testing.T, ops string) string {
	res, err := http.Get("http://" + ops + "/metrics")
	require.NoError(t, err)
	defer res.Body.Close()
	var out []string
	for lines := bufio.NewScanner(res.Body); lines.Scan(); {
		line := lines.Text()
		if !strings.HasPrefix(line, "aiiot_voice_speculation") && !strings.HasPrefix(line, "aiiot_voice_first_sound_missing") &&
			!strings.HasPrefix(line, "aiiot_voice_provider_failures") {
			continue
		}
		name, value, _ := strings.Cut(line, " ")
		if v, _ := strconv.ParseFloat(value, 64); v > 0 {
			out = append(out, strings.TrimPrefix(name, "aiiot_voice_")+"="+value)
		}
	}
	return strings.Join(out, " ")
}
