package sim

// A minimal server written from docs/reference/xiaozhi-esp32. It parses and
// builds the binary framing itself so that it does not share code with the
// client under test.

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/audio/opus"
)

const downRate = 24000

type mockFrame struct {
	payload []byte
	at      time.Time
	wire    []byte
}

type mock struct {
	t   *testing.T
	srv *httptest.Server

	// behaviour
	replyFrames int
	replyGap    time.Duration
	autoEnd     int  // auto/realtime: frames after which the reply starts
	ignoreAbort bool // keep sending after abort
	noReply     bool
	noHello     bool
	earlyAudio  bool // one audio frame before tts start
	helloExtra  func(send func(any))

	// activation
	activations int // activate calls answered 202 before 200; <0 forever
	challenge   string
	code        string
	ota         func(activated bool) map[string]any

	handlers   sync.WaitGroup // open websocket connections
	mu         sync.Mutex
	otaHeaders []http.Header
	otaBodies  []map[string]any
	actHeaders []http.Header
	actBodies  []string
	actPaths   []string
	activated  bool
	wsHeaders  http.Header
	controls   []map[string]any
	frames     []mockFrame
	replyFrame [][]byte
}

func newMock(t *testing.T) *mock {
	m := &mock{t: t, replyFrames: 5, replyGap: 20 * time.Millisecond, autoEnd: 8}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /xiaozhi/ota/", m.handleOTA)
	mux.HandleFunc("POST /xiaozhi/ota/activate", m.handleActivate)
	mux.HandleFunc("/xiaozhi/v1/", m.handleWS)
	m.srv = httptest.NewServer(mux)
	t.Cleanup(m.srv.Close)

	enc, err := audio.NewFrameEncoder(audio.FrameEncoderConfig{SampleRate: downRate})
	require.NoError(t, err)
	defer enc.Close()
	m.replyFrame, err = enc.Write(tone(downRate, 60*time.Millisecond))
	require.NoError(t, err)
	return m
}

func tone(rate int, d time.Duration) []int16 {
	pcm := make([]int16, int(int64(rate)*int64(d)/int64(time.Second)))
	for i := range pcm {
		pcm[i] = int16(8000 * math.Sin(2*math.Pi*440*float64(i)/float64(rate)))
	}
	return pcm
}

func (m *mock) otaURL() string { return m.srv.URL + "/xiaozhi/ota/" }
func (m *mock) wsURL() string {
	return "ws" + strings.TrimPrefix(m.srv.URL, "http") + "/xiaozhi/v1/"
}

func (m *mock) handleOTA(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	m.otaHeaders = append(m.otaHeaders, r.Header.Clone())
	m.otaBodies = append(m.otaBodies, body)
	activated := m.activated
	m.mu.Unlock()
	res := map[string]any{
		"websocket":   map[string]any{"url": m.wsURL(), "token": "test-token"},
		"server_time": map[string]any{"timestamp": 1794448800000, "timezone_offset": 480},
		"firmware":    map[string]any{"version": DefaultVersion, "url": ""},
	}
	if m.code != "" && !activated {
		a := map[string]any{"code": m.code, "message": "bind\n" + m.code}
		if m.challenge != "" {
			a["challenge"] = m.challenge
		}
		res["activation"] = a
	}
	if m.ota != nil {
		res = m.ota(activated)
	}
	_ = json.NewEncoder(w).Encode(res)
}

func (m *mock) handleActivate(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.actHeaders = append(m.actHeaders, r.Header.Clone())
	m.actBodies = append(m.actBodies, string(body))
	m.actPaths = append(m.actPaths, r.URL.Path)
	if m.activations < 0 || len(m.actBodies) <= m.activations {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	m.activated = true
}

type mockConn struct {
	m       *mock
	conn    *websocket.Conn
	ctx     context.Context
	version int
}

func (c *mockConn) json(v any) {
	b, err := json.Marshal(v)
	if err == nil {
		_ = c.conn.Write(c.ctx, websocket.MessageText, b)
	}
}

func (c *mockConn) audio(p []byte) error {
	var b []byte
	switch c.version {
	case 2: // version, type, reserved, timestamp, payload_size; network order
		b = binary.BigEndian.AppendUint16(b, 2)
		b = binary.BigEndian.AppendUint16(b, 0)
		b = binary.BigEndian.AppendUint32(b, 0)
		b = binary.BigEndian.AppendUint32(b, 1234)
		b = binary.BigEndian.AppendUint32(b, uint32(len(p)))
	case 3: // type, reserved, payload_size
		b = append(b, 0, 0)
		b = binary.BigEndian.AppendUint16(b, uint16(len(p)))
	}
	return c.conn.Write(c.ctx, websocket.MessageBinary, append(b, p...))
}

func (c *mockConn) unwrap(b []byte) []byte {
	t := c.m.t
	switch c.version {
	case 2:
		if len(b) < 16 || binary.BigEndian.Uint16(b) != 2 || binary.BigEndian.Uint16(b[2:]) != 0 ||
			int(binary.BigEndian.Uint32(b[12:])) != len(b)-16 {
			t.Errorf("bad version 2 frame % x", b)
			return nil
		}
		return b[16:]
	case 3:
		if len(b) < 4 || b[0] != 0 || int(binary.BigEndian.Uint16(b[2:])) != len(b)-4 {
			t.Errorf("bad version 3 frame % x", b)
			return nil
		}
		return b[4:]
	}
	return b
}

func (c *mockConn) reply(ctx context.Context) {
	m := c.m
	c.json(map[string]any{"session_id": "s1", "type": "stt", "text": "hello there"})
	c.json(map[string]any{"session_id": "s1", "type": "llm", "emotion": "happy", "text": "😀"})
	if m.earlyAudio {
		_ = c.audio(m.replyFrame[0])
	}
	c.json(map[string]any{"session_id": "s1", "type": "tts", "state": "start"})
	c.json(map[string]any{"session_id": "s1", "type": "tts", "state": "sentence_start", "text": "hi"})
	for range m.replyFrames {
		select {
		case <-ctx.Done():
			c.json(map[string]any{"session_id": "s1", "type": "tts", "state": "stop"})
			return
		case <-time.After(m.replyGap):
		}
		if c.audio(m.replyFrame[0]) != nil {
			return
		}
	}
	c.json(map[string]any{"session_id": "s1", "type": "tts", "state": "stop"})
}

func (m *mock) handleWS(w http.ResponseWriter, r *http.Request) {
	m.handlers.Add(1)
	defer m.handlers.Done()
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	m.mu.Lock()
	m.wsHeaders = r.Header.Clone()
	m.mu.Unlock()
	version, _ := strconv.Atoi(r.Header.Get("Protocol-Version"))
	ctx, cancel := context.WithCancel(r.Context())
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	c := &mockConn{m: m, conn: conn, ctx: ctx, version: version}

	var abort context.CancelFunc
	listening, mode, count := false, "", 0
	start := func() {
		listening, count = false, 0
		if m.noReply {
			return
		}
		rctx, rcancel := context.WithCancel(ctx)
		abort = rcancel
		wg.Go(func() { c.reply(rctx) })
	}
	for {
		typ, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if typ == websocket.MessageBinary {
			m.mu.Lock()
			m.frames = append(m.frames, mockFrame{c.unwrap(data), time.Now(), data})
			m.mu.Unlock()
			if listening && mode != "manual" {
				if count++; count == m.autoEnd {
					start()
				}
			}
			continue
		}
		var msg map[string]any
		if err := json.Unmarshal(data, &msg); err != nil {
			m.t.Errorf("bad JSON %q", data)
			return
		}
		m.mu.Lock()
		m.controls = append(m.controls, msg)
		m.mu.Unlock()
		switch msg["type"] {
		case "hello":
			if m.noHello {
				continue
			}
			c.json(map[string]any{"type": "hello", "transport": "websocket", "session_id": "s1",
				"audio_params": map[string]any{"format": "opus", "sample_rate": downRate, "channels": 1, "frame_duration": 60}})
			if m.helloExtra != nil {
				m.helloExtra(c.json)
			}
		case "listen":
			switch msg["state"] {
			case "start":
				listening, count = true, 0
				mode, _ = msg["mode"].(string)
			case "stop":
				start()
			}
		case "abort":
			if abort != nil && !m.ignoreAbort {
				abort()
			}
		}
	}
}

// recorded returns the control messages of one type. It first waits for the
// connections to end, so that everything the client sent has been read.
func (m *mock) recorded(typ string) []map[string]any {
	m.handlers.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []map[string]any
	for _, c := range m.controls {
		if c["type"] == typ {
			out = append(out, c)
		}
	}
	return out
}

func (m *mock) received() []mockFrame {
	m.handlers.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]mockFrame(nil), m.frames...)
}

func decodedSamples(t *testing.T, rate int, packet []byte) int {
	t.Helper()
	dec, err := opus.NewDecoder(rate, 1)
	require.NoError(t, err)
	defer dec.Close()
	n, err := dec.Decode(packet, make([]int16, rate*3/25))
	require.NoError(t, err)
	return n
}
