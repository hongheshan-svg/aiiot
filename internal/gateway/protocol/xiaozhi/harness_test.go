package xiaozhi_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/device/devicetest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol/xiaozhi"
	"github.com/hongheshan-svg/aiiot/internal/gateway/session"
	"github.com/hongheshan-svg/aiiot/internal/gateway/token"
	wstransport "github.com/hongheshan-svg/aiiot/internal/gateway/transport/websocket"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/bus/natsbus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/sim"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

const wait = 10 * time.Second

type logBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

type server struct {
	metrics *prometheus.Registry
	t       *testing.T
	url     string
	store   *store.Store
	ctx     context.Context // bound to the tenant
	product *ent.Product
	cfg     *config.Config
	devices *device.Registry
	master  []byte
	jwt     []byte
	tokens  *token.Signer
	logs    *logBuffer
	stub    *stub
	hub     *tap.Hub
	kv      kv.Store
	bus     bus.Bus
	stop    func(context.Context) error // the gateway part, not the check-in
	adapter protocol.Adapter

	secretMu sync.Mutex
	secrets  []string // what must not show up in the logs
}

// impatient lifts the limits for tests in which a simulator polls many times
// faster than the firmware does.
var impatient = []string{"AIIOT_XIAOZHI__REQUESTS_PER_MINUTE=100000", "AIIOT_XIAOZHI__ACTIVATION_FAILURES_PER_10M=100000"}

type options struct {
	env    []string
	limits func(*session.Limits)
	wrap   func(bus.Bus) bus.Bus // what the sessions see of the bus
	// peer makes the server a second node beside this one.
	peer *server
	// kv replaces the key-value store of a first node.
	kv kv.Store
}

func random(t *testing.T) []byte {
	b := make([]byte, 32)
	_, err := rand.Read(b)
	require.NoError(t, err)
	return b
}

func newServer(t *testing.T, s *store.Store, o options) *server {
	t.Helper()
	srv := &server{t: t, store: s, master: random(t), jwt: random(t), logs: &logBuffer{}, metrics: prometheus.NewRegistry()}
	if o.peer != nil {
		srv.master, srv.jwt, srv.ctx = o.peer.master, o.peer.jwt, o.peer.ctx
	} else {
		srv.ctx = storetest.Tenant(t, s)
	}
	cfg, err := config.Load("", config.WithEnviron(append([]string{
		"AIIOT_SECURITY__MASTER_KEY=" + base64.StdEncoding.EncodeToString(srv.master),
		"AIIOT_SECURITY__JWT_SECRET=" + base64.StdEncoding.EncodeToString(srv.jwt),
	}, o.env...)))
	require.NoError(t, err)
	srv.cfg = cfg
	log := slog.New(slog.NewTextHandler(srv.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	if o.peer != nil {
		srv.product, srv.kv, srv.bus = o.peer.product, o.peer.kv, o.peer.bus
	} else {
		srv.product = srv.addProduct(srv.ctx, "xiaozhi")
		srv.kv = infratest.NewKV()
		if o.kv != nil {
			srv.kv = o.kv
		}
		b, err := bus.Open(t.Context(), config.Bus{Driver: config.BusEmbedded}, bus.Env{NodeID: "test", DataDir: t.TempDir()})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, b.Close()) })
		srv.bus = b
	}
	kvs, b := srv.kv, srv.bus
	srv.devices = device.New(s, kvs, devicetest.Options())
	srv.tokens, err = token.NewSigner(srv.jwt)
	require.NoError(t, err)
	hub, err := tap.NewHub(b, log)
	require.NoError(t, err)
	srv.hub = hub
	t.Cleanup(hub.Close)
	adapter, err := xiaozhi.New(protocol.Env{
		Infra: &infra.Infra{Config: cfg, Log: log, Store: s, Bus: b, KV: kvs}, Tokens: srv.tokens, Log: log,
		Metrics: srv.metrics, Tap: hub,
	})
	require.NoError(t, err)
	require.Equal(t, "xiaozhi", adapter.Name())
	srv.adapter = adapter
	require.Equal(t, 1, protocol.Registered().Len())

	limits := session.Limits{
		MaxConnections: 100, HandshakeTimeout: wait, IdleTimeout: time.Minute, PresenceInterval: time.Minute,
		MaxFrameBytes: 64 << 10, ControlQueue: 64, MediaQueue: 64, WriteTimeout: wait,
	}
	if o.limits != nil {
		o.limits(&limits)
	}
	srv.stub = newStub(t)
	runtime, err := session.New(session.Deps{Store: s, Bus: wrapped(o, b), Metrics: prometheus.NewRegistry(), Log: log,
		Limits: limits, Capabilities: []capability.Capability{srv.stub.capability()}, Tap: hub})
	require.NoError(t, err)
	router := chi.NewRouter()
	acc := runtime.Acceptor(adapter)
	adapter.Mount(router, protocol.Endpoints{Acceptor: acc, WebSocket: wstransport.Handler(acc,
		wstransport.Options{MaxFrameBytes: limits.MaxFrameBytes, PingInterval: 30 * time.Second, Log: log})})
	runner := adapter.(protocol.Runner)
	require.NoError(t, runner.Start(t.Context()))
	srv.stop = func(ctx context.Context) error {
		return errors.Join(runner.Stop(ctx), runtime.Drain(ctx))
	}
	hs := httptest.NewServer(router)
	srv.url = hs.URL
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*wait)
		defer cancel()
		require.NoError(t, srv.stop(ctx))
		hs.Close()
		logs := srv.logs.String()
		for _, secret := range srv.secrets {
			require.NotContains(t, logs, secret, "a secret was logged")
		}
	})
	return srv
}

func (s *server) secret(v string) {
	s.secretMu.Lock()
	defer s.secretMu.Unlock()
	if v != "" && !slices.Contains(s.secrets, v) {
		s.secrets = append(s.secrets, v)
	}
}

func (s *server) addProduct(ctx context.Context, proto string) *ent.Product {
	return s.store.Client(ctx).Product.Create().SetKey("p-" + uuid.NewString()).SetName("Toy").
		SetCategory("ai_toy").SetProtocol(proto).SetCapabilities([]string{"stub"}).
		// The tests connect without TLS and control their devices.
		SetAllowPlaintextControl(true).SaveX(ctx)
}

func (s *server) otaURL() string { return s.url + "/d/" + s.product.Key + "/xiaozhi/ota/" }

func (s *server) device(mac string) *ent.Device {
	return s.store.Client(s.ctx).Device.Query().
		Where(entdevice.ProductID(s.product.ID), entdevice.DeviceKey(mac)).OnlyX(s.ctx)
}

// identity returns the identity of device number n.
func identity(t *testing.T, n int) sim.Identity {
	t.Helper()
	id, err := sim.NewIdentity("", n)
	require.NoError(t, err)
	id.Language = "zh-CN"
	return id
}

// simulator returns a simulated device whose user confirms the activation code
// through the registry as soon as the device has shown it.
type simulator struct {
	*sim.Device
	s *server

	mu     sync.Mutex
	events []sim.Event
}

type simOptions struct {
	transport string
	udp       sim.Impairment
	identity  sim.Identity
	scenario  sim.Scenario
	// on replaces the default reaction, which confirms each new code.
	on func(sim.Event)
}

func (s *server) simulator(o simOptions) *simulator {
	s.t.Helper()
	d := &simulator{s: s}
	on := o.on
	if on == nil {
		on = func(e sim.Event) {
			if code, ok := shownCode(e); ok {
				s.secret(code)
				_, err := s.devices.Confirm(s.ctx, code, nil)
				if err != nil {
					s.t.Error(err)
				}
			}
		}
	}
	if o.scenario.Speech == nil {
		o.scenario.Speech = make([]int16, 16000*3/10) // five 60 ms frames
	}
	dev, err := sim.NewDevice(sim.Config{
		Identity: o.identity, OTAURL: s.otaURL(), Scenario: o.scenario, Transport: o.transport, UDP: o.udp,
		Timeouts: sim.Timeouts{Activation: 3 * time.Second, ActivationPending: 20 * time.Millisecond,
			ActivationFailed: 20 * time.Millisecond, Reply: wait, ReplyTotal: wait,
			AbortGrace: 300 * time.Millisecond, AbortQuiet: 500 * time.Millisecond},
		OnEvent: func(e sim.Event) {
			d.mu.Lock()
			d.events = append(d.events, e)
			d.mu.Unlock()
			on(e)
		},
	})
	require.NoError(s.t, err)
	d.Device = dev
	return d
}

func shownCode(e sim.Event) (string, bool) {
	if e.Type != "activation" || e.State != "code" {
		return "", false
	}
	code, ok := e.Detail["code"].(string)
	return code, ok
}

// boot checks the device in, activated on the way, and remembers its token.
func (d *simulator) boot(ctx context.Context) *sim.OTAResponse {
	d.s.t.Helper()
	r, err := d.Boot(ctx)
	require.NoError(d.s.t, err)
	require.Nil(d.s.t, r.MQTT)
	d.s.secret(r.WebSocket.String("token"))
	return r
}

func ctxFor(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), 3*wait)
	t.Cleanup(cancel)
	return ctx
}

// stub is a capability that answers a turn with a few audio frames.
type stub struct {
	t        *testing.T
	sessions chan capability.Session
	messages chan core.Message // all but media frames
	replies  chan core.MCP

	mu        sync.Mutex
	frames    int // frames per reply
	pace      time.Duration
	once      bool // answer only the first turn
	languages []string
	media     []core.MediaParams
	uplink    []core.MediaFrame
}

func newStub(t *testing.T) *stub {
	return &stub{t: t, sessions: make(chan capability.Session, 64), messages: make(chan core.Message, 1024),
		replies: make(chan core.MCP, 16), frames: 3, pace: 10 * time.Millisecond}
}

func (s *stub) set(f func(*stub)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(s)
}

type turn struct {
	mode     core.ListenMode
	frames   int
	replied  bool
	answered int
	cancel   context.CancelFunc
}

func (s *stub) capability() capability.Capability {
	var mu sync.Mutex
	turns := map[string]*turn{}
	var wg sync.WaitGroup
	s.t.Cleanup(wg.Wait)
	return &gatewaytest.Capability{Called: "stub",
		OnAttach: func(_ context.Context, cs capability.Session) error {
			s.set(func(s *stub) { s.languages = append(s.languages, cs.Language()) })
			s.sessions <- cs
			return nil
		},
		OnHandle: func(ctx context.Context, cs capability.Session, m core.Message) {
			mu.Lock()
			defer mu.Unlock()
			t := turns[cs.ID()]
			if t == nil {
				t = &turn{}
				turns[cs.ID()] = t
			}
			answer := func() {
				s.mu.Lock()
				frames, pace, once := s.frames, s.pace, s.once
				s.mu.Unlock()
				if t.replied || (once && t.answered > 0) {
					return
				}
				t.replied = true
				t.answered++
				ctx, cancel := context.WithCancel(ctx)
				t.cancel = cancel
				media, _ := cs.Media()
				wg.Go(func() {
					speak(ctx, s.t, cs, media.Down, frames, pace)
					mu.Lock()
					defer mu.Unlock()
					if t.mode == core.ListenRealtime && ctx.Err() == nil {
						t.replied, t.frames = false, 0 // the microphone stays open
					}
				})
			}
			switch m := m.(type) {
			case core.MediaFrame:
				s.set(func(s *stub) { s.uplink = append(s.uplink, m) })
				t.frames++
				if t.mode != core.ListenManual && t.mode != "" && t.frames == 3 {
					answer()
				}
				return
			case core.MediaOpen:
				media, ok := cs.Media()
				if ok {
					s.set(func(s *stub) { s.media = append(s.media, media) })
				}
				t.mode, t.frames, t.replied = m.Mode, 0, false
			case core.MediaClose:
				if !m.End {
					answer()
				}
			case core.MediaAbort:
				if t.cancel != nil {
					t.cancel()
				}
				cs.DiscardMedia()
			case core.MCP:
				s.replies <- m
			}
			s.messages <- m
		},
	}
}

// speak sends one reply: transcript, emotion and audio at a steady pace.
func speak(ctx context.Context, t *testing.T, cs capability.Session, p core.AudioParams, frames int, pace time.Duration) {
	enc, err := audio.NewFrameEncoder(audio.FrameEncoderConfig{SampleRate: p.SampleRate, FrameDuration: p.FrameDuration})
	if err != nil {
		t.Error(err)
		return
	}
	defer func() { _ = enc.Close() }()
	packets, err := enc.Write(make([]int16, enc.FrameSize()))
	if err != nil {
		t.Error(err)
		return
	}
	send := func(m core.Message) bool {
		if ctx.Err() != nil {
			return false
		}
		return cs.Send(m) == nil
	}
	ok := send(core.Transcript{Role: core.RoleUser, Text: "hello there"}) &&
		send(core.Emotion{Name: "happy", Text: "🙂"}) &&
		send(core.MediaOpen{Direction: core.Down}) &&
		send(core.Transcript{Role: core.RoleAssistant, Text: "hi"})
	for i := 0; ok && i < frames; i++ {
		ok = send(core.MediaFrame{Payload: bytes.Clone(packets[0]), Timestamp: time.Duration(i) * p.FrameDuration})
		select {
		case <-ctx.Done():
			return
		case <-time.After(pace):
		}
	}
	if ok {
		send(core.MediaClose{Direction: core.Down})
	}
}

// message returns the next message the capability saw that is not audio.
func (s *stub) message() core.Message {
	s.t.Helper()
	select {
	case m := <-s.messages:
		return m
	case <-time.After(wait):
		s.t.Fatal("no message reached the capability")
		return nil
	}
}

func (s *stub) session() capability.Session {
	s.t.Helper()
	select {
	case cs := <-s.sessions:
		return cs
	case <-time.After(wait):
		s.t.Fatal("no session")
		return nil
	}
}

// request is one request of a hand-made device.
type request struct {
	path    string
	body    string
	headers map[string]string // empty values remove a default
	host    string
}

const clientID = "11111111-2222-4333-8444-555555555555"

func (s *server) post(r request) (int, map[string]any) {
	s.t.Helper()
	if r.path == "" {
		r.path = "/d/" + s.product.Key + "/xiaozhi/ota/"
	}
	req, err := http.NewRequestWithContext(ctxFor(s.t), http.MethodPost, s.url+r.path, strings.NewReader(r.body))
	require.NoError(s.t, err)
	headers := map[string]string{"Device-Id": "02:00:00:00:00:01", "Client-Id": clientID,
		"User-Agent": "test-board/2.6.1", "Activation-Version": "1", "Content-Type": "application/json"}
	for k, v := range r.headers {
		headers[k] = v
	}
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	req.Host = r.host
	res, err := http.DefaultClient.Do(req)
	require.NoError(s.t, err)
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	require.NoError(s.t, err)
	var out map[string]any
	if len(b) > 0 && b[0] == '{' {
		require.NoError(s.t, json.Unmarshal(b, &out))
	}
	return res.StatusCode, out
}

func section(o map[string]any, name string) map[string]any {
	m, _ := o[name].(map[string]any)
	return m
}

// dial opens a WebSocket with the firmware's headers, without a hello.
func (s *server) dial(headers map[string]string) (*websocket.Conn, int) {
	s.t.Helper()
	h := http.Header{}
	for k, v := range headers {
		if v != "" {
			h.Set(k, v)
		}
	}
	c, res, err := websocket.Dial(ctxFor(s.t), "ws"+strings.TrimPrefix(s.url, "http")+xiaozhi.SocketPath,
		&websocket.DialOptions{HTTPHeader: h})
	status := 0
	if res != nil {
		status = res.StatusCode
	}
	if err != nil {
		require.NotZero(s.t, status, "%v", err)
		return nil, status
	}
	s.t.Cleanup(func() { _ = c.CloseNow() })
	return c, status
}

func wrapped(o options, b bus.Bus) bus.Bus {
	if o.wrap == nil {
		return b
	}
	return o.wrap(b)
}
