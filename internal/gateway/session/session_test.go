package session_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/session"
	"github.com/hongheshan-svg/aiiot/internal/gateway/token"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/memory"
	wstransport "github.com/hongheshan-svg/aiiot/internal/gateway/transport/websocket"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/bus/natsbus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

const wait = 10 * time.Second

// world is what the nodes of a cluster share, with one device in it.
type world struct {
	t       *testing.T
	store   *store.Store
	bus     bus.Bus
	ctx     context.Context // bound to the tenant
	product *ent.Product
	device  *ent.Device
}

func newWorld(t *testing.T, s *store.Store) *world {
	t.Helper()
	b, err := bus.Open(t.Context(), config.Bus{Driver: config.BusEmbedded}, bus.Env{NodeID: "test", DataDir: t.TempDir()})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	w := &world{t: t, store: s, bus: b, ctx: storetest.Tenant(t, s)}
	w.product = s.Client(w.ctx).Product.Create().SetKey("p-" + uuid.NewString()).SetName("Toy").
		SetCategory("generic").SetProtocol(gatewaytest.Protocol).SetCapabilities([]string{"first", "absent", "second"}).
		// The tests connect without TLS and control their devices.
		SetAllowPlaintextControl(true).SaveX(w.ctx)
	w.device = w.newDevice()
	return w
}

func (w *world) newDevice() *ent.Device {
	return w.store.Client(w.ctx).Device.Create().SetProductID(w.product.ID).
		SetDeviceKey(uuid.NewString()).SetStatus("active").SaveX(w.ctx)
}

func (w *world) reload() *ent.Device { return w.store.Client(w.ctx).Device.GetX(w.ctx, w.device.ID) }

func (w *world) tctx() context.Context {
	ctx, cancel := context.WithTimeout(w.ctx, wait)
	w.t.Cleanup(cancel)
	return ctx
}

func (w *world) eventually(what string, f func() bool) {
	w.t.Helper()
	require.Eventually(w.t, f, wait, 2*time.Millisecond, what)
}

type node struct {
	*world
	runtime *session.Runtime
	adapter *gatewaytest.Adapter
	url     string
	metrics *prometheus.Registry
	logs    *logBuffer
}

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

func limits() session.Limits {
	return session.Limits{
		MaxConnections: 100, HandshakeTimeout: wait, IdleTimeout: time.Minute, PresenceInterval: time.Minute,
		MaxFrameBytes: 64 << 10, ControlQueue: 64, MediaQueue: 64, WriteTimeout: wait,
	}
}

func (w *world) node(l session.Limits, caps ...capability.Capability) *node {
	return w.nodePing(l, 30*time.Second, caps...)
}

func (w *world) nodePing(l session.Limits, ping time.Duration, caps ...capability.Capability) *node {
	w.t.Helper()
	signer, err := token.NewSigner(bytes.Repeat([]byte{7}, 32))
	require.NoError(w.t, err)
	n := &node{world: w, adapter: &gatewaytest.Adapter{Store: w.store, Tokens: signer}, metrics: prometheus.NewRegistry(), logs: &logBuffer{}}
	log := slog.New(slog.NewTextHandler(n.logs, nil))
	n.runtime, err = session.New(session.Deps{Store: w.store, Bus: w.bus, Metrics: n.metrics, Log: log, Limits: l, Capabilities: caps})
	require.NoError(w.t, err)
	router := chi.NewRouter()
	acc := n.runtime.Acceptor(n.adapter)
	n.adapter.Mount(router, protocol.Endpoints{
		Acceptor:  acc,
		WebSocket: wstransport.Handler(acc, wstransport.Options{MaxFrameBytes: l.MaxFrameBytes, PingInterval: ping, Log: log}),
	})
	srv := httptest.NewServer(router)
	n.url = srv.URL
	w.t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*wait)
		defer cancel()
		require.NoError(w.t, n.runtime.Drain(ctx))
		srv.Close()
	})
	return n
}

func (n *node) token(d *ent.Device) string {
	n.t.Helper()
	tok, err := n.adapter.Tokens.Issue(gatewaytest.Protocol, core.DeviceRef{TenantID: d.TenantID, ProductID: d.ProductID, DeviceID: d.ID, ClientID: "client-1", Epoch: core.Epoch(d.CredentialEpoch)}, time.Minute)
	require.NoError(n.t, err)
	return tok
}

func (n *node) dial() *gatewaytest.Client {
	n.t.Helper()
	c, _, err := gatewaytest.Dial(n.tctx(), n.url, n.token(n.device))
	require.NoError(n.t, err)
	n.t.Cleanup(func() { _ = c.WS.CloseNow() })
	return c
}

// online waits until the connection of c is the current one.
func (n *node) online(c *gatewaytest.Client) {
	n.t.Helper()
	n.eventually("online", func() bool {
		d := n.reload()
		return d.Online && d.ConnectionID != nil && *d.ConnectionID == c.Hello.SessionID
	})
}

func (n *node) recv(c *gatewaytest.Client) core.Message {
	n.t.Helper()
	m, err := c.Recv(n.tctx())
	require.NoError(n.t, err)
	return m
}

// closed reads until the platform closes the connection.
func (n *node) closed(c *websocket.Conn) websocket.CloseError {
	n.t.Helper()
	for {
		_, _, err := c.Read(n.tctx())
		if err == nil {
			continue
		}
		ce, ok := errors.AsType[websocket.CloseError](err)
		require.True(n.t, ok, "%v", err)
		return ce
	}
}

// echo answers events with a transcript and sends media back.
func echo(name string) *gatewaytest.Capability {
	return &gatewaytest.Capability{Called: name, OnHandle: func(_ context.Context, s capability.Session, m core.Message) {
		switch m := m.(type) {
		case core.Event:
			_ = s.Send(core.Transcript{Role: core.RoleAssistant, Text: name + ":" + m.ID})
		case core.MediaFrame:
			_ = s.Send(m)
		}
	}}
}

func TestMessagesMediaAndPresence(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		opened := make(chan core.MediaParams, 1)
		first := echo("first")
		handle := first.OnHandle
		first.OnHandle = func(ctx context.Context, s capability.Session, m core.Message) {
			if m, ok := m.(core.MediaOpen); ok {
				params, ok := s.Media()
				if ok && s.Language() == "en-GB" && m.Mode == core.ListenAuto {
					opened <- params
				}
			}
			handle(ctx, s, m)
		}
		second := &gatewaytest.Capability{Called: "second", OnHandle: func(_ context.Context, s capability.Session, m core.Message) {
			if m, ok := m.(core.Event); ok {
				_ = s.Send(core.Transcript{Role: core.RoleUser, Text: "second:" + m.ID})
			}
		}}
		n := w.node(limits(), first, second)

		// The whole way a device takes: a token over HTTP, then the socket.
		path := strings.NewReplacer("{product}", w.product.Key, "{device}", w.device.DeviceKey).Replace(gatewaytest.TokenPath)
		req, err := http.NewRequestWithContext(n.tctx(), http.MethodGet, n.url+path, nil)
		require.NoError(t, err)
		req.Header.Set("Accept-Language", "en-gb")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		var tok bytes.Buffer
		_, err = tok.ReadFrom(resp.Body)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		c, _, err := gatewaytest.Dial(n.tctx(), n.url, tok.String())
		require.NoError(t, err)
		defer func() { _ = c.WS.CloseNow() }()
		require.Equal(t, 24000, c.Hello.SampleRate)
		n.online(c)
		require.WithinDuration(t, time.Now(), *w.reload().LastSeenAt, wait)

		require.NoError(t, c.Send(n.tctx(), core.Event{ID: "text"}))
		require.Equal(t, core.Transcript{Role: core.RoleAssistant, Text: "first:text"}, n.recv(c))
		require.Equal(t, core.Transcript{Role: core.RoleUser, Text: "second:text"}, n.recv(c), "in product order")
		require.NoError(t, c.SendBinary(n.tctx(), core.Event{ID: "bin"}))
		require.Equal(t, core.Transcript{Role: core.RoleAssistant, Text: "first:bin"}, n.recv(c), "the adapter looks inside binary messages")
		n.recv(c)

		require.NoError(t, c.Send(n.tctx(), core.MediaOpen{Direction: core.Up, Mode: core.ListenAuto}))
		require.Equal(t, core.MediaParams{
			Up:   core.AudioParams{Codec: core.CodecOpus, SampleRate: 16000, Channels: 1, FrameDuration: 60 * time.Millisecond},
			Down: gatewaytest.Down,
		}, <-opened)
		for i := range 20 {
			require.NoError(t, c.Send(n.tctx(), core.MediaFrame{Payload: []byte{0xf8, byte(i)}}))
		}
		for i := range 20 {
			require.Equal(t, core.MediaFrame{Payload: []byte{0xf8, byte(i)}}, n.recv(c))
		}

		require.NoError(t, c.WS.Close(websocket.StatusNormalClosure, ""))
		n.eventually("offline", func() bool { d := w.reload(); return !d.Online && d.ConnectionID == nil })
		n.eventually("metrics", func() bool {
			return n.metric("connections_closed_total", "mqtt-thing", "device_closed", "websocket") == 1
		})
		require.Zero(t, n.metric("connections"))
		require.EqualValues(t, 5, n.metric("messages_total", "mqtt-thing", "down", "control", "websocket"))
		require.EqualValues(t, 20, n.metric("messages_total", "mqtt-thing", "down", "media", "websocket"))
		require.EqualValues(t, 3, n.metric("messages_total", "mqtt-thing", "up", "control", "websocket"))
		require.EqualValues(t, 21, n.metric("messages_total", "mqtt-thing", "up", "media", "websocket"))
		logs := n.logs.String()
		require.Contains(t, logs, "capability=absent")
		require.NotContains(t, logs, tok.String())
		require.NotContains(t, logs, w.device.DeviceKey)
	})
}

func TestReachDeviceFromAnotherNode(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	tool := &gatewaytest.Capability{Called: "second", OnCall: func(ctx context.Context, call core.ServiceCall) (core.ServiceReply, bool, error) {
		switch call.Service {
		case "tool":
			return core.ServiceReply{Result: json.RawMessage(`"from the capability"`)}, true, nil
		case "stuck":
			<-ctx.Done()
			return core.ServiceReply{}, true, ctx.Err()
		case "panic":
			panic("kaboom")
		}
		return core.ServiceReply{}, false, nil
	}}
	holder := w.node(limits(), tool)
	other := w.node(limits()) // the api node; the client only shares the bus
	client := downlink.NewClient(other.bus)
	id := w.device.ID

	_, err := client.Call(w.tctx(), id, core.ServiceCall{Service: "x"})
	require.ErrorIs(t, err, downlink.ErrOffline)

	c := holder.dial()
	go func() { // the device
		for {
			m, err := c.Recv(w.ctx)
			if err != nil {
				return
			}
			switch m := m.(type) {
			case core.ServiceCall:
				switch m.Service {
				case "fail":
					_ = c.Send(w.ctx, core.ServiceReply{ID: m.ID, Error: &core.ServiceError{Message: "no"}})
				case "ignore":
				default:
					_ = c.Send(w.ctx, core.ServiceReply{ID: m.ID, Result: m.Arguments})
				}
			case core.Emotion:
				_ = c.Send(w.ctx, core.Event{ID: m.Name})
			}
		}
	}()

	// Straight after the hello: the client bridges the rest of the set-up.
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			arg := json.RawMessage(`{"n":` + string(rune('0'+i)) + `}`)
			r, err := client.Call(w.tctx(), id, core.ServiceCall{ID: "same", Service: "echo", Arguments: arg})
			if err != nil || !bytes.Equal(arg, r.Result) || r.ID != "same" {
				t.Errorf("call %d: %+v, %v", i, r, err)
			}
		})
	}
	wg.Wait()

	r, err := client.Call(w.tctx(), id, core.ServiceCall{Service: "fail"})
	require.NoError(t, err)
	require.Equal(t, "no", r.Error.Message)
	r, err = client.Call(w.tctx(), id, core.ServiceCall{Service: "tool"})
	require.NoError(t, err)
	require.JSONEq(t, `"from the capability"`, string(r.Result))
	require.NoError(t, client.Send(w.tctx(), id, core.Emotion{Name: "happy"}))
	require.ErrorIs(t, client.Send(w.tctx(), id, core.OTAStatus{}), core.ErrUnsupported)

	for _, service := range []string{"ignore", "stuck"} {
		short, cancel := context.WithTimeout(w.ctx, 100*time.Millisecond)
		_, err = client.Call(short, id, core.ServiceCall{Service: service})
		cancel()
		require.ErrorIs(t, err, downlink.ErrTimeout, service)
	}

	stranger := tenancy.WithTenant(t.Context(), uuid.New())
	require.ErrorIs(t, client.Send(stranger, id, core.Emotion{}), downlink.ErrOffline, "another tenant does not reach it")

	// The connection goes away while a call waits.
	time.AfterFunc(50*time.Millisecond, func() { _ = c.WS.CloseNow() })
	_, err = client.Call(w.tctx(), id, core.ServiceCall{Service: "ignore"})
	require.ErrorIs(t, err, downlink.ErrOffline)
}

func TestBusyDevice(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	n := w.node(limits())
	c := n.dial()
	n.online(c)
	client := downlink.NewClient(w.bus)
	ctx, cancel := context.WithCancel(w.ctx)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { _, _ = client.Call(ctx, w.device.ID, core.ServiceCall{Service: "slow"}) })
	}
	for range 8 {
		require.IsType(t, core.ServiceCall{}, n.recv(c))
	}
	_, err := client.Call(w.tctx(), w.device.ID, core.ServiceCall{Service: "one too many"})
	require.ErrorIs(t, err, downlink.ErrBusy)
	require.NoError(t, client.Send(w.tctx(), w.device.ID, core.Emotion{Name: "x"}), "plain messages still pass")
	cancel()
	wg.Wait()
}

func TestSecondConnectionReplacesFirst(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		a, b := w.node(limits()), w.node(limits())
		old := a.dial()
		a.online(old)
		for _, n := range []*node{a, b} { // same node, then another one
			next := n.dial()
			ce := n.closed(old.WS)
			require.Equal(t, wstransport.StatusReplaced, ce.Code)
			require.Equal(t, "replaced", ce.Reason)
			n.online(next)
			old = next
		}
		// All old sessions are gone, and the last one kept the device online.
		w.eventually("teardown", func() bool {
			return a.metric("connections") == 0
		})
		b.online(old)
		require.NoError(t, downlink.NewClient(w.bus).Send(w.tctx(), w.device.ID, core.Emotion{Name: "x"}))
		require.Equal(t, core.Emotion{Name: "x"}, b.recv(old))
	})
}

// metric sums a gateway metric over the series that have all the label values.
func (n *node) metric(name string, labels ...string) (sum float64) {
	n.t.Helper()
	mfs, err := n.metrics.Gather()
	require.NoError(n.t, err)
	for _, mf := range mfs {
		if mf.GetName() != "aiiot_gateway_"+name {
			continue
		}
		for _, m := range mf.GetMetric() {
			var have []string
			for _, l := range m.GetLabel() {
				have = append(have, l.GetValue())
			}
			if !slices.ContainsFunc(labels, func(l string) bool { return !slices.Contains(have, l) }) {
				sum += m.GetGauge().GetValue() + m.GetCounter().GetValue()
			}
		}
	}
	return sum
}

func TestConcurrentConnectionsLeaveOne(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	nodes := []*node{w.node(limits()), w.node(limits())}
	var mu sync.Mutex
	alive := map[string]bool{}
	var wg sync.WaitGroup
	for i := range 12 {
		n := nodes[i%2]
		tok := n.token(w.device)
		wg.Go(func() {
			c, _, err := gatewaytest.Dial(w.ctx, n.url, tok)
			if err != nil {
				t.Errorf("dial: %v", err)
				return
			}
			mu.Lock()
			alive[c.Hello.SessionID] = true
			mu.Unlock()
			go func() {
				for err == nil {
					_, err = c.Recv(w.ctx)
				}
				mu.Lock()
				delete(alive, c.Hello.SessionID)
				mu.Unlock()
			}()
		})
	}
	wg.Wait()
	w.eventually("one is left, the one in the database", func() bool {
		mu.Lock()
		defer mu.Unlock()
		d := w.reload()
		return len(alive) == 1 && d.Online && d.ConnectionID != nil && alive[*d.ConnectionID]
	})
}

func TestLateDisconnectKeepsNewerConnection(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		n := w.node(limits())
		c := n.dial()
		n.online(c)
		// Another node has taken over, and its announcement was lost.
		w.store.Client(w.ctx).Device.UpdateOneID(w.device.ID).SetConnectionID("newer").ExecX(w.ctx)
		require.NoError(t, c.WS.Close(websocket.StatusNormalClosure, ""))
		w.eventually("teardown", func() bool { return strings.Contains(n.logs.String(), "session ended") })
		d := w.reload()
		require.True(t, d.Online)
		require.Equal(t, "newer", *d.ConnectionID)
	})
}

func TestPresenceRenewal(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	l := limits()
	l.PresenceInterval = 20 * time.Millisecond
	n := w.node(l)
	c := n.dial()
	n.online(c)
	seen := *w.reload().LastSeenAt
	w.eventually("refreshed", func() bool { return w.reload().LastSeenAt.After(seen) })

	w.store.Client(w.ctx).Device.UpdateOneID(w.device.ID).SetOnline(false).ClearConnectionID().ExecX(w.ctx)
	n.online(c) // a sweep was wrong about a live connection

	w.store.Client(w.ctx).Device.UpdateOneID(w.device.ID).SetConnectionID("newer").ExecX(w.ctx)
	require.Equal(t, wstransport.StatusReplaced, n.closed(c.WS).Code, "replaced without having been told")
	w.eventually("teardown", func() bool { return strings.Contains(n.logs.String(), "session ended") })
	require.True(t, w.reload().Online)
}

func TestSlowConsumer(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	l := limits()
	l.WriteTimeout = 200 * time.Millisecond
	l.MediaQueue = 4
	sessions := make(chan capability.Session, 1)
	n := w.node(l, &gatewaytest.Capability{Called: "first", OnAttach: func(_ context.Context, s capability.Session) error {
		sessions <- s
		return nil
	}})
	n.dial() // and never read
	s := <-sessions
	var longest time.Duration
	big := bytes.Repeat([]byte{1}, 60<<10)
	for deadline := time.Now().Add(wait); ; {
		require.True(t, time.Now().Before(deadline), "never closed")
		start := time.Now()
		err := s.Send(core.MediaFrame{Payload: big})
		longest = max(longest, time.Since(start))
		if err != nil {
			closed, ok := errors.AsType[*transport.ClosedError](err)
			require.True(t, ok, "%v", err)
			require.Equal(t, core.ReasonSlowConsumer, closed.Reason)
			break
		}
		time.Sleep(100 * time.Microsecond)
	}
	require.Less(t, longest, l.WriteTimeout, "Send does not wait for the network")
	w.eventually("offline", func() bool { return !w.reload().Online })
	require.Positive(t, n.metric("messages_dropped_total", "media"))
}

func TestDrain(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	cause := make(chan error, 1)
	closed := make(chan struct{})
	n := w.node(limits(), &gatewaytest.Capability{
		Called: "first",
		OnAttach: func(ctx context.Context, _ capability.Session) error {
			context.AfterFunc(ctx, func() { cause <- context.Cause(ctx) })
			return nil
		},
		OnClose: func(capability.Session) { close(closed) },
	})
	c := n.dial()
	n.online(c)
	drained := make(chan error, 1)
	go func() { drained <- n.runtime.Drain(w.tctx()) }()
	require.Equal(t, core.Native{Name: "goodbye"}, n.recv(c), "the adapter may say farewell")
	ce := n.closed(c.WS)
	require.Equal(t, websocket.StatusServiceRestart, ce.Code)
	require.Equal(t, "server_shutdown", ce.Reason)
	require.NoError(t, <-drained)
	why, ok := errors.AsType[*transport.ClosedError](<-cause)
	require.True(t, ok)
	require.Equal(t, core.ReasonShutdown, why.Reason)
	select {
	case <-closed:
	default:
		t.Fatal("Drain returned before the handler was closed")
	}
	require.False(t, w.reload().Online, "Drain returns after the presence is cleared")

	_, status, err := gatewaytest.Dial(w.tctx(), n.url, n.token(w.device))
	require.Error(t, err)
	require.Equal(t, http.StatusServiceUnavailable, status)
}

// A node lets the idle devices go first, spread over time, and each
// conversation when it is over.
func TestDrainLetsConversationsEnd(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	var talking atomic.Bool
	talking.Store(true)
	n := w.node(limits())
	n.adapter.InConversation = func(d uuid.UUID) bool { return d == w.device.ID && talking.Load() }
	session.SetPace(n.runtime, session.Pace{IdleSpread: 900 * time.Millisecond, ConversationLimit: wait})

	busy := n.dial()
	n.online(busy)
	var others []*gatewaytest.Client
	var ids []uuid.UUID
	for range 3 {
		d := w.newDevice()
		c, _, err := gatewaytest.Dial(w.tctx(), n.url, n.token(d))
		require.NoError(t, err)
		t.Cleanup(func() { _ = c.WS.CloseNow() })
		others, ids = append(others, c), append(ids, d.ID)
	}
	w.eventually("all online", func() bool {
		for _, id := range ids {
			if !w.store.Client(w.ctx).Device.GetX(w.ctx, id).Online {
				return false
			}
		}
		return true
	})

	start := time.Now()
	drained := make(chan error, 1)
	go func() { drained <- n.runtime.Drain(w.tctx()) }()
	for _, c := range others {
		require.Equal(t, core.Native{Name: "goodbye"}, n.recv(c))
		n.closed(c.WS)
	}
	require.Greater(t, time.Since(start), 400*time.Millisecond, "not all at once")
	time.Sleep(300 * time.Millisecond)
	require.True(t, w.reload().Online, "the conversation goes on")
	require.Empty(t, drained, "Drain waits for the conversation")
	talking.Store(false)
	require.Equal(t, core.Native{Name: "goodbye"}, n.recv(busy))
	n.closed(busy.WS)
	require.NoError(t, <-drained)
}

func TestDrainEndsLongConversations(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	n := w.node(limits()) // its connections carry media: each is a conversation
	session.SetPace(n.runtime, session.Pace{ConversationLimit: 300 * time.Millisecond})
	c := n.dial()
	n.online(c)
	start := time.Now()
	drained := make(chan error, 1)
	go func() { drained <- n.runtime.Drain(w.tctx()) }()
	require.Equal(t, core.Native{Name: "goodbye"}, n.recv(c))
	n.closed(c.WS)
	require.NoError(t, <-drained)
	require.GreaterOrEqual(t, time.Since(start), 300*time.Millisecond)
}

func TestDrainIsBounded(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	release := make(chan struct{})
	n := w.node(limits(), &gatewaytest.Capability{Called: "first", OnClose: func(capability.Session) { <-release }})
	n.online(n.dial())
	ctx, cancel := context.WithTimeout(w.ctx, 50*time.Millisecond)
	defer cancel()
	err := n.runtime.Drain(ctx)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.ErrorContains(t, err, "1 connections")
	close(release)
}

func TestRefusals(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	l := limits()
	l.MaxConnections = 1
	n := w.node(l)
	c := w.store.Client(w.ctx)
	refused := func(name, token string, want int) {
		t.Helper()
		_, status, err := gatewaytest.Dial(w.tctx(), n.url, token)
		require.Error(t, err, name)
		require.Equal(t, want, status, name)
	}
	refused("no token", "", http.StatusUnauthorized)
	refused("forged token", n.token(w.device)+"x", http.StatusUnauthorized)
	gone := w.newDevice()
	tok := n.token(gone)
	c.Device.DeleteOne(gone).ExecX(w.ctx)
	refused("deleted device", tok, http.StatusUnauthorized)

	for _, status := range []string{"inactive", "disabled"} {
		d := w.newDevice()
		d = d.Update().SetStatus(device.Status(status)).SaveX(w.ctx)
		refused(status, n.token(d), http.StatusForbidden)
	}
	other := c.Product.Create().SetKey("x-" + uuid.NewString()).SetName("X").SetCategory("generic").SetProtocol("xiaozhi").SaveX(w.ctx)
	d := c.Device.Create().SetProductID(other.ID).SetDeviceKey("k").SetStatus("active").SaveX(w.ctx)
	refused("other protocol", n.token(d), http.StatusForbidden)
	d.ProductID = w.product.ID
	refused("token for another product", n.token(d), http.StatusUnauthorized)

	first := n.dial()
	n.online(first)
	refused("over the limit", n.token(w.device), http.StatusServiceUnavailable)
	require.NoError(t, first.WS.Close(websocket.StatusNormalClosure, ""))
	w.eventually("the place is free again", func() bool {
		c, _, err := gatewaytest.Dial(w.tctx(), n.url, n.token(w.device))
		if err == nil {
			require.NoError(t, c.WS.Close(websocket.StatusNormalClosure, ""))
		}
		return err == nil
	})

	free := tenancy.Bypass(t.Context(), tenancy.Background)
	w.store.Client(free).Tenant.UpdateOneID(w.device.TenantID).SetStatus("suspended").ExecX(free)
	w.eventually("suspended tenant", func() bool {
		_, status, _ := gatewaytest.Dial(w.tctx(), n.url, n.token(w.device))
		return status == http.StatusForbidden
	})
}

func TestTimeouts(t *testing.T) {
	t.Run("handshake", func(t *testing.T) {
		w := newWorld(t, storetest.New(t))
		l := limits()
		l.HandshakeTimeout = 500 * time.Millisecond
		n := w.node(l)
		ws, _, err := gatewaytest.DialRaw(w.tctx(), n.url, n.token(w.device))
		require.NoError(t, err)
		ce := n.closed(ws) // without a hello
		require.Equal(t, wstransport.StatusHandshakeTimeout, ce.Code)
		require.False(t, w.reload().Online)
	})
	t.Run("idle", func(t *testing.T) {
		w := newWorld(t, storetest.New(t))
		l := limits()
		l.IdleTimeout = 300 * time.Millisecond
		n := w.nodePing(l, 50*time.Millisecond, echo("first"))
		c := n.dial()
		start := time.Now()
		for time.Since(start) < 2*l.IdleTimeout { // traffic keeps it open
			require.NoError(t, c.Send(w.tctx(), core.Event{ID: "x"}))
			n.recv(c)
			time.Sleep(20 * time.Millisecond)
		}
		require.Equal(t, wstransport.StatusIdle, n.closed(c.WS).Code, "pings do not")
	})
	t.Run("silent peer", func(t *testing.T) {
		w := newWorld(t, storetest.New(t))
		n := w.nodePing(limits(), 50*time.Millisecond)
		n.dial() // never reads, so never answers a ping
		w.eventually("closed", func() bool { return strings.Contains(n.logs.String(), "reason=connection_lost") })
		require.False(t, w.reload().Online)
	})
}

func TestBadPeersAndParts(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	l := limits()
	l.MaxFrameBytes = 2048
	attach := make(chan error, 1)
	n := w.node(l, &gatewaytest.Capability{
		Called: "first",
		OnAttach: func(context.Context, capability.Session) error {
			select {
			case err := <-attach:
				return err
			default:
				return nil
			}
		},
		OnHandle: func(_ context.Context, _ capability.Session, m core.Message) {
			if m, ok := m.(core.Event); ok && m.ID == "panic" {
				panic("kaboom")
			}
		},
	})

	c := n.dial()
	require.NoError(t, c.WS.Write(w.tctx(), websocket.MessageText, []byte("garbage")))
	require.Equal(t, websocket.StatusPolicyViolation, n.closed(c.WS).Code)

	c = n.dial()
	require.NoError(t, c.WS.Write(w.tctx(), websocket.MessageBinary, make([]byte, 4096)))
	require.Equal(t, websocket.StatusMessageTooBig, n.closed(c.WS).Code)

	c = n.dial()
	require.NoError(t, c.Send(w.tctx(), core.Event{ID: "panic"}))
	require.Equal(t, websocket.StatusInternalError, n.closed(c.WS).Code)

	attach <- errors.New("no such model")
	c = n.dial()
	require.Equal(t, websocket.StatusInternalError, n.closed(c.WS).Code)

	n.online(n.dial()) // the node has survived it all
}

// A transport with its own media parameters, such as WebRTC, goes through the
// same runtime.
func TestTransportWithFixedMedia(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	params := make(chan core.MediaParams, 1)
	lost := make(chan int, 1)
	n := w.node(limits(), &gatewaytest.Capability{Called: "first", OnHandle: func(_ context.Context, s capability.Session, m core.Message) {
		if m, ok := m.(core.MediaFrame); ok {
			p, _ := s.Media()
			params <- p
			lost <- m.Lost
			s.Close(core.ReasonFinished)
		}
	}})
	opus := core.AudioParams{Codec: core.CodecOpus, SampleRate: 48000, Channels: 1, FrameDuration: 20 * time.Millisecond}
	link, peer := memory.New(&core.MediaParams{Up: opus, Down: opus})
	ticket, err := n.runtime.Acceptor(n.adapter).Admit(w.ctx, transport.Handshake{
		Kind: transport.KindMemory, Header: http.Header{"Authorization": {"Bearer " + n.token(w.device)}},
	})
	require.NoError(t, err)
	ended := make(chan struct{})
	go func() { defer close(ended); ticket.Serve(link) }()
	require.NoError(t, peer.Send(w.tctx(), transport.Frame{Data: []byte(`{"hello":{}}`)}))
	f, err := peer.Recv(w.tctx())
	require.NoError(t, err)
	require.Contains(t, string(f.Data), `"frame_ms":20`)
	require.NoError(t, peer.Send(w.tctx(), transport.Frame{Lane: transport.Media, Data: []byte{0, 1}, Lost: 3}))
	require.Equal(t, opus, (<-params).Up)
	require.Equal(t, 3, <-lost)
	for err == nil {
		_, err = peer.Recv(w.tctx())
	}
	why, ok := errors.AsType[*transport.ClosedError](err)
	require.True(t, ok)
	require.Equal(t, core.ReasonFinished, why.Reason)
	<-ended
	ticket.Cancel() // harmless afterwards
}
