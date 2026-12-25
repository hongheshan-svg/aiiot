package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/capability/mcp"
	"github.com/hongheshan-svg/aiiot/internal/core"
	devices "github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/session"
	"github.com/hongheshan-svg/aiiot/internal/gateway/token"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/websocket"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/bus/natsbus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicemanifest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// The protocol of these tests is not the one of the toys: nothing here may
// depend on an adapter.

const model = `{
	"properties": [
		{"id":"level","type":"int","access":"rw","read":{"service":"status","path":"/a~1b/0/level"},"write":{"service":"set_level","argument":"value"}},
		{"id":"mode","type":"string","access":"rw","read":{"service":"status","path":"/mode"},"write":{"service":"set_mode","argument":"mode"}},
		{"id":"absent","type":"int","access":"rw","write":{"service":"no_such_tool","argument":"x"}},
		{"id":"native","type":"int","access":"rw"}],
	"services": [
		{"id":"secret","source":"mcp","hidden":true,"name":"Declared"},
		{"id":"gone","source":"mcp"},
		{"id":"protocol_service"}]}`

const integerValue = `{"type":"object","properties":{"value":{"type":"integer"}},"required":["value"]}`

// toolbox is the device: an MCP server whose tools the test scripts.
type toolbox struct {
	mu       sync.Mutex
	pages    [][]string                                    // tools/list, a JSON object for each tool
	call     func(name string, args map[string]any) string // the reply's members, or "" for none
	requests []string                                      // method, or the tool for tools/call
	params   []string
	levels   int
	mode     string
	mute     bool   // answers nothing
	refuse   string // the error members with which it answers initialize
}

func newToolbox() *toolbox {
	b := &toolbox{levels: 5, mode: "calm"}
	b.pages = [][]string{
		{`{"name":"status","description":"How it is","inputSchema":{"type":"object","properties":{}}}`,
			`{"name":"set_level","title":"Level","inputSchema":` + integerValue + `}`},
		{`{"name":"set_mode","inputSchema":{"type":"object"}}`,
			`{"name":"bad\u0000","inputSchema":{"type":"object"}}`,
			`{"name":"bad_schema","inputSchema":{"type":7}}`,
			`{"name":"not_object","inputSchema":{"type":"string"}}`,
			`{"name":"refers","inputSchema":{"type":"object","$defs":{"a":{}},"properties":{"x":{"$ref":"#/$defs/a"}}}}`},
		{`{"name":"secret","inputSchema":{"type":"object"}}`,
			`{"name":"reboot","annotations":{"audience":["user"]}}`,
			`{"name":"both","annotations":{"audience":["user","assistant"]}}`},
	}
	return b
}

// default behaviour of the tools; mu is held.
func (b *toolbox) answer(name string, args map[string]any) string {
	text := func(s string) string {
		quoted, _ := json.Marshal(s)
		return `"result":{"content":[{"type":"text","text":` + string(quoted) + `}],"isError":false}`
	}
	switch name {
	case "status":
		return text(fmt.Sprintf(`{"a/b":[{"level":%d}],"mode":%q}`, b.levels, b.mode))
	case "set_level":
		if v := int(args["value"].(float64)); v > 100 {
			return `"error":{"code":-32602,"message":"value 101 exceeds maximum 100"}`
		}
		b.levels = int(args["value"].(float64))
		return text("true")
	case "set_mode":
		b.mode = args["mode"].(string)
		return text("ok then")
	}
	return `"error":{"code":-32602,"message":"Unknown tool"}`
}

func (b *toolbox) asked() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.requests)
}

func (b *toolbox) script(f func(name string, args map[string]any) string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.call = f
}

// serve answers requests until the connection ends. Other messages go to rest.
func (b *toolbox) serve(ctx context.Context, c *gatewaytest.Client, rest func(core.Message)) {
	for {
		m, err := c.Recv(ctx)
		if err != nil {
			return
		}
		in, ok := m.(core.MCP)
		if !ok {
			rest(m)
			continue
		}
		var r struct {
			ID     *int64 `json:"id"`
			Method string `json:"method"`
			Params struct {
				Cursor    string         `json:"cursor"`
				Users     bool           `json:"withUserTools"`
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			} `json:"params"`
		}
		if json.Unmarshal(in.Payload, &r) != nil {
			continue
		}
		b.mu.Lock()
		name := r.Method
		reply := ""
		switch r.Method {
		case "initialize":
			reply = `"result":{"protocolVersion":"2024-11-05","capabilities":{"tools":{}},"serverInfo":{"name":"box","version":"1"}}`
		case "tools/list":
			page := 0
			_, _ = fmt.Sscanf(r.Params.Cursor, "p%d", &page)
			next := ""
			if page+1 < len(b.pages) {
				next = fmt.Sprintf(`,"nextCursor":"p%d"`, page+1)
			}
			reply = `"result":{"tools":[` + strings.Join(b.pages[page], ",") + `]` + next + `}`
		case "tools/call":
			name = r.Params.Name
			if b.call != nil {
				reply = b.call(name, r.Params.Arguments)
			} else {
				reply = b.answer(name, r.Params.Arguments)
			}
		}
		if r.Method == "initialize" && b.refuse != "" {
			reply = b.refuse
		}
		if b.mute {
			reply = ""
		}
		b.requests = append(b.requests, name)
		b.params = append(b.params, string(in.Payload))
		b.mu.Unlock()
		if r.ID == nil || reply == "" {
			continue
		}
		_ = c.Send(ctx, core.MCP{Payload: fmt.Appendf(nil, `{"jsonrpc":"2.0","id":%d,%s}`, *r.ID, reply)})
	}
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

type world struct {
	t       *testing.T
	store   *store.Store
	ctx     context.Context
	device  *ent.Device
	client  *downlink.Client
	runtime *session.Runtime
	url     string
	tokens  *token.Signer
	metrics *prometheus.Registry
	logs    *logBuffer

	mu       sync.Mutex
	session  capability.Session
	reported map[string]string
	conn     *gatewaytest.Client
}

func newWorld(t *testing.T, s *store.Store, allowPlaintext bool, o mcp.Options) *world {
	t.Helper()
	w := &world{t: t, store: s, ctx: storetest.Tenant(t, s), reported: map[string]string{}, metrics: prometheus.NewRegistry()}
	c := s.Client(w.ctx)
	p := c.Product.Create().SetKey(uuid.NewString()).SetName("P").SetCategory("generic").SetProtocol(gatewaytest.Protocol).
		SetCapabilities([]string{mcp.Name, "seen"}).SetThingModel(json.RawMessage(model)).SetAllowPlaintextControl(allowPlaintext).SaveX(w.ctx)
	w.device = c.Device.Create().SetProductID(p.ID).SetDeviceKey("box").SetStatus("active").SaveX(w.ctx)
	b, err := bus.Open(t.Context(), config.Bus{Driver: config.BusEmbedded}, bus.Env{NodeID: "test", DataDir: t.TempDir()})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	w.client = downlink.NewClient(b, downlink.WithStore(s))
	w.tokens, err = token.NewSigner(bytes.Repeat([]byte{7}, 32))
	require.NoError(t, err)
	tools, err := mcp.New(mcp.Deps{Store: s, Metrics: w.metrics, Options: o})
	require.NoError(t, err)
	w.logs = &logBuffer{}
	log := slog.New(slog.NewTextHandler(w.logs, nil))
	watcher := &gatewaytest.Capability{Called: "seen",
		OnAttach: func(_ context.Context, s capability.Session) error {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.session = s
			return nil
		},
		OnHandle: func(_ context.Context, _ capability.Session, m core.Message) {
			if r, ok := m.(core.PropertyReport); ok {
				w.mu.Lock()
				defer w.mu.Unlock()
				for id, v := range r.Values {
					w.reported[id] = string(v)
				}
			}
		}}
	w.runtime, err = session.New(session.Deps{Store: s, Bus: b, Metrics: prometheus.NewRegistry(), Log: log,
		Capabilities: []capability.Capability{tools, watcher},
		Limits: session.Limits{MaxConnections: 10, HandshakeTimeout: 10 * time.Second, IdleTimeout: time.Minute,
			PresenceInterval: time.Minute, MaxFrameBytes: 64 << 10, ControlQueue: 64, MediaQueue: 16, WriteTimeout: 10 * time.Second}})
	require.NoError(t, err)
	adapter := &gatewaytest.Adapter{Store: s, Tokens: w.tokens}
	router := chi.NewRouter()
	acceptor := w.runtime.Acceptor(adapter)
	adapter.Mount(router, protocol.Endpoints{Acceptor: acceptor,
		WebSocket: websocket.Handler(acceptor, websocket.Options{MaxFrameBytes: 64 << 10, PingInterval: time.Minute, Log: log})})
	srv := httptest.NewServer(router)
	w.url = srv.URL
	t.Cleanup(func() {
		if w.conn != nil {
			_ = w.conn.WS.CloseNow()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		require.NoError(t, w.runtime.Drain(ctx))
		srv.Close()
	})
	return w
}

// connect connects the device, which answers from box.
func (w *world) connect(box *toolbox) {
	w.t.Helper()
	tok, err := w.tokens.Issue(gatewaytest.Protocol, core.DeviceRef{TenantID: w.device.TenantID, ProductID: w.device.ProductID,
		DeviceID: w.device.ID, Epoch: core.Epoch(w.device.CredentialEpoch)}, time.Minute)
	require.NoError(w.t, err)
	c, _, err := gatewaytest.Dial(w.tctx(), w.url, tok)
	require.NoError(w.t, err)
	w.conn = c
	go box.serve(context.Background(), c, func(m core.Message) {
		switch m := m.(type) { // what no tool backs comes the protocol's way
		case core.PropertySet:
			_ = c.Send(context.Background(), core.ServiceReply{ID: m.ID})
		case core.ServiceCall:
			_ = c.Send(context.Background(), core.ServiceReply{ID: m.ID, Result: json.RawMessage(`"mine"`)})
		}
	})
}

func (w *world) tctx() context.Context {
	ctx, cancel := context.WithTimeout(w.ctx, 20*time.Second)
	w.t.Cleanup(cancel)
	return ctx
}

func (w *world) eventually(what string, f func() bool) {
	w.t.Helper()
	require.Eventually(w.t, f, 15*time.Second, 10*time.Millisecond, what)
}

func (w *world) value(id string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.reported[id]
}

func (w *world) services() []core.ServiceSpec {
	w.mu.Lock()
	s := w.session
	w.mu.Unlock()
	if s == nil {
		return nil
	}
	return s.Services()
}

func ids(list []core.ServiceSpec) (out []string) {
	for _, s := range list {
		out = append(out, s.ID)
	}
	return out
}

func (w *world) call(service, arguments string) (core.ServiceReply, error) {
	return w.client.Call(w.tctx(), w.device.ID, core.ServiceCall{Service: service, Arguments: json.RawMessage(arguments)})
}

func TestDiscovery(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, true, mcp.Options{})
		box := newToolbox()
		before, err := devices.Model(w.ctx, s, w.withProduct())
		require.NoError(t, err)
		require.Equal(t, []string{"secret", "gone", "protocol_service"}, ids(before.Services), "until the device has said")
		w.connect(box)
		want := []string{"secret", "protocol_service", "status", "set_level", "set_mode", "reboot", "both"}
		w.eventually("discovered", func() bool { return slices.Equal(ids(w.services()), want) })
		list := core.ThingModel{Services: w.services()}
		for id, flags := range map[string][2]bool{"secret": {true, false}, "reboot": {false, true}, "both": {}, "status": {}} {
			got, ok := list.Service(id)
			require.True(t, ok)
			require.Equal(t, flags, [2]bool{got.Hidden, got.UserOnly}, id)
			require.Equal(t, core.SourceMCP, got.Source)
		}
		require.Equal(t, 1, strings.Count(w.logs.String(), "left out"), "one warning for all of them")
		require.Contains(t, w.logs.String(), "unusable=4")
		level, _ := list.Service("set_level")
		require.Equal(t, "Level", level.Name)
		require.JSONEq(t, integerValue, string(level.InputSchema))
		secret, _ := list.Service("secret")
		require.Equal(t, "Declared", secret.Name)

		// What the platform says of itself, and that it asks for all tools.
		asked := box.asked()
		require.Equal(t, []string{"initialize", "notifications/initialized", "tools/list", "tools/list", "tools/list"}, asked[:5])
		box.mu.Lock()
		require.Contains(t, box.params[0], `"capabilities":{}`)
		require.NotContains(t, box.params[0], "token")
		require.Contains(t, box.params[3], `"cursor":"p1","withUserTools":true`)
		box.mu.Unlock()

		// It is there after the device has gone, for whoever asks the database.
		w.eventually("saved", func() bool {
			m, err := devices.Model(w.ctx, s, w.withProduct())
			return err == nil && slices.Equal(ids(m.Services), want)
		})
		// Another firmware has other tools; an unchanged list is not written.
		row := s.Client(w.ctx).DeviceManifest.Query().OnlyX(w.ctx)
		require.NoError(t, devices.SaveServices(w.ctx, s, w.device.ID, row.Services))
		require.Equal(t, row.UpdatedAt, s.Client(w.ctx).DeviceManifest.GetX(w.ctx, row.ID).UpdatedAt)
		box.pages = [][]string{{`{"name":"status"}`}}
		w.connect(box)
		w.eventually("replaced", func() bool {
			row := s.Client(w.ctx).DeviceManifest.Query().Where(devicemanifest.DeviceID(w.device.ID)).OnlyX(w.ctx)
			return slices.Equal(ids(row.Services), []string{"status"})
		})
		// A firmware without tools leaves none behind.
		box.mu.Lock()
		box.refuse = `"error":{"code":-32601,"message":"Method not implemented"}`
		box.mu.Unlock()
		w.connect(box)
		w.eventually("forgotten", func() bool { return s.Client(w.ctx).DeviceManifest.Query().CountX(w.ctx) == 0 })
	})
}

func (w *world) withProduct() *ent.Device {
	d := *w.device
	d.Edges.Product = w.store.Client(w.ctx).Product.GetX(w.ctx, w.device.ProductID)
	return &d
}

func TestCalls(t *testing.T) {
	w := newWorld(t, storetest.New(t), true, mcp.Options{RefreshDelay: 20 * time.Millisecond})
	box := newToolbox()
	w.connect(box)
	// At once: the call waits for the discovery.
	r, err := w.call("set_mode", `{"mode":"wild"}`)
	require.NoError(t, err)
	require.Nil(t, r.Error)
	require.JSONEq(t, `"ok then"`, string(r.Result))
	r, err = w.call("status", `{}`)
	require.NoError(t, err)
	require.JSONEq(t, `{"a/b":[{"level":5}],"mode":"wild"}`, string(r.Result))

	r, err = w.call("set_level", `{"value":101}`)
	require.NoError(t, err)
	require.Equal(t, "invalid_arguments", r.Error.Code)
	box.script(func(name string, _ map[string]any) string {
		switch name {
		case "both":
			return `"result":{"content":[{"type":"text","text":"jammed"}],"isError":true}`
		case "reboot":
			return `"error":{"code":-32603,"message":"boom"}`
		case "secret":
			return `"result":{"content":[{"type":"text","text":"look:"},{"type":"image","image":"x"}]}`
		}
		return "" // no reply
	})
	for name, want := range map[string]string{"both": "jammed", "reboot": "boom"} {
		r, err = w.call(name, ``)
		require.NoError(t, err)
		require.Equal(t, &core.ServiceError{Code: "tool_failed", Message: want}, r.Error)
	}
	r, err = w.call("secret", ``)
	require.NoError(t, err)
	require.JSONEq(t, `"look:\n[image]"`, string(r.Result), "an operator still has a hidden service")

	// Without a reply: once, and not again.
	ctx, cancel := context.WithTimeout(w.ctx, 300*time.Millisecond)
	defer cancel()
	_, err = w.client.Call(ctx, w.device.ID, core.ServiceCall{Service: "set_mode", Arguments: json.RawMessage(`{"mode":"x"}`)})
	require.ErrorIs(t, err, downlink.ErrTimeout)

	// The connection ends during a call.
	failed := make(chan error, 1)
	seen := len(box.asked())
	go func() {
		_, err := w.client.Call(w.tctx(), w.device.ID, core.ServiceCall{Service: "set_level", Arguments: json.RawMessage(`{"value":7}`)})
		failed <- err
	}()
	w.eventually("under way", func() bool { return slices.Contains(box.asked()[seen:], "set_level") })
	require.NoError(t, w.conn.WS.CloseNow())
	select {
	case err := <-failed:
		require.Error(t, err)
		require.NotErrorIs(t, err, downlink.ErrTimeout)
	case <-time.After(10 * time.Second):
		t.Fatal("the call did not end with the connection")
	}
	count := 0
	for _, name := range box.asked() {
		if name == "set_mode" {
			count++
		}
	}
	require.Equal(t, 2, count, "no call is repeated")
}

func TestProperties(t *testing.T) {
	w := newWorld(t, storetest.New(t), true, mcp.Options{RefreshDelay: 20 * time.Millisecond})
	box := newToolbox()
	w.connect(box)
	w.eventually("read at connect", func() bool { return w.value("level") == "5" && w.value("mode") == `"calm"` })

	set := func(values string) core.ServiceReply {
		t.Helper()
		var v map[string]json.RawMessage
		require.NoError(t, json.Unmarshal([]byte(values), &v))
		r, err := w.client.SetProperties(w.tctx(), w.device.ID, core.PropertySet{Values: v})
		require.NoError(t, err)
		return r
	}
	r := set(`{"level":60,"mode":"wild"}`)
	require.Nil(t, r.Error)
	require.JSONEq(t, `{"values":{"level":60,"mode":"wild"}}`, string(r.Result))
	w.eventually("reported", func() bool { return w.value("level") == "60" && w.value("mode") == `"wild"` })

	// One that fails does not keep the others from being set.
	r = set(`{"absent":1,"level":101,"mode":"calm"}`)
	require.Equal(t, core.CodeUnsupported, r.Error.Code)
	require.JSONEq(t, `{"values":{"mode":"calm"}}`, string(r.Result))
	// A set for tools and for the protocol is divided; one for the protocol alone
	// goes there as it is.
	r = set(`{"level":7,"native":1}`)
	require.Nil(t, r.Error)
	require.JSONEq(t, `{"values":{"level":7,"native":1}}`, string(r.Result))
	require.Nil(t, set(`{"native":2}`).Error)

	// A service that sets a property is a change of it, whoever calls it.
	_, err := w.call("set_level", `{"value":33}`)
	require.NoError(t, err)
	w.eventually("reported after a call", func() bool { return w.value("level") == "33" })
	// What the device makes of a value wins in the end.
	box.script(func(name string, args map[string]any) string {
		if name == "set_level" {
			box.levels = 50
			return `"result":{"content":[{"type":"text","text":"true"}]}`
		}
		return box.answer(name, args)
	})
	require.Nil(t, set(`{"level":70}`).Error)
	w.eventually("corrected", func() bool { return w.value("level") == "50" })
}

func TestPlainLink(t *testing.T) {
	w := newWorld(t, storetest.New(t), false, mcp.Options{})
	box := newToolbox()
	w.connect(box)
	r, err := w.call("set_level", `{"value":60}`)
	require.NoError(t, err)
	require.Equal(t, core.CodeLinkNotEncrypted, r.Error.Code)
	w.eventually("the tools are known all the same", func() bool { return slices.Contains(ids(w.services()), "set_level") })
	time.Sleep(50 * time.Millisecond)
	require.Empty(t, slices.DeleteFunc(box.asked(), func(s string) bool {
		return s == "initialize" || s == "notifications/initialized" || s == "tools/list"
	}), "nothing else is sent")
}

// A device that does not say in time what it has gets its commands later.
func TestSilentDevice(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, true, mcp.Options{RequestTimeout: 50 * time.Millisecond, RetryDelay: 200 * time.Millisecond})
		box := newToolbox()
		box.mute = true
		id, err := w.client.Queue(w.tctx(), w.device.ID, downlink.Command{TTL: time.Hour,
			Message: core.PropertySet{Values: map[string]json.RawMessage{"level": json.RawMessage(`9`)}}})
		require.NoError(t, err)
		w.connect(box)
		// What does not depend on the tools works.
		r, err := w.call("protocol_service", ``)
		require.NoError(t, err)
		require.JSONEq(t, `"mine"`, string(r.Result))
		_, err = w.call("set_level", `{"value":1}`)
		require.ErrorIs(t, err, downlink.ErrTimeout, "it is not that there is no such tool")
		_, err = w.client.SetProperties(w.tctx(), w.device.ID, core.PropertySet{Values: map[string]json.RawMessage{"level": json.RawMessage(`1`)}})
		require.ErrorIs(t, err, downlink.ErrTimeout)
		command := func() *ent.PendingCommand { return s.Client(w.ctx).PendingCommand.GetX(w.ctx, id) }
		w.eventually("waits again", func() bool {
			c := command()
			return c.Status == "pending" && c.DeliveredAt == nil && c.UpdatedAt.After(c.CreatedAt)
		})
		require.GreaterOrEqual(t, len(box.asked()), 2, "the discovery is tried twice")

		box.mu.Lock()
		box.mute = false
		box.mu.Unlock()
		w.eventually("discovered later", func() bool { return slices.Contains(ids(w.services()), "set_level") })
		w.eventually("set in the end", func() bool {
			require.NoError(t, w.runtime.DeliverWaiting(t.Context()))
			return command().Status == "succeeded"
		})
		w.eventually("reported", func() bool { return w.value("level") == "9" })
		sets := slices.DeleteFunc(box.asked(), func(s string) bool { return s != "set_level" })
		require.Len(t, sets, 1)
	})
}

// A turn that is interrupted while it waits does not move the device any more.
func TestCancelledCallSendsNothing(t *testing.T) {
	w := newWorld(t, storetest.New(t), true, mcp.Options{})
	box := newToolbox()
	w.connect(box)
	w.eventually("discovered", func() bool { return slices.Contains(ids(w.services()), "set_level") })
	ctx, cancel := context.WithCancel(w.ctx)
	cancel()
	w.mu.Lock()
	s := w.session
	w.mu.Unlock()
	for range 100 {
		_, err := s.Call(ctx, core.ServiceCall{Service: "set_level", Arguments: json.RawMessage(`{"value":1}`)})
		require.ErrorIs(t, err, context.Canceled)
		_, err = s.Call(ctx, core.ServiceCall{Service: "protocol_service"})
		require.ErrorIs(t, err, context.Canceled)
		_, err = s.SetProperties(ctx, core.PropertySet{Values: map[string]json.RawMessage{"level": json.RawMessage(`1`)}})
		require.ErrorIs(t, err, context.Canceled)
	}
	_, err := w.call("status", ``) // comes after whatever was sent
	require.NoError(t, err)
	require.NotContains(t, box.asked(), "set_level")
}

// What a device says can be stored on both databases, whatever is in it.
func TestUnstorableTexts(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, true, mcp.Options{})
		box := newToolbox()
		box.pages = [][]string{{`{"name":"odd","title":"a\ud800b","description":"c\u0000\udfffd",
			"inputSchema":{"type":"object","description":"x\ud800\u0000y","properties":{"k\udc00":{"type":"string"}}}}`}}
		box.script(func(string, map[string]any) string {
			return `"result":{"content":[{"type":"text","text":"{\"v\":\"p\\ud800\\u0000q\"}"}]}`
		})
		w.connect(box)
		w.eventually("saved", func() bool { return s.Client(w.ctx).DeviceManifest.Query().CountX(w.ctx) == 1 })
		got := s.Client(w.ctx).DeviceManifest.Query().OnlyX(w.ctx).Services[0]
		require.Equal(t, "a\ufffdb", got.Name)
		require.Equal(t, "c\ufffdd", got.Description)
		require.Contains(t, string(got.InputSchema), "x\ufffdy")
		id, err := w.client.Queue(w.tctx(), w.device.ID, downlink.Command{Message: core.ServiceCall{Service: "odd"}, TTL: time.Hour})
		require.NoError(t, err)
		w.eventually("finished", func() bool { return s.Client(w.ctx).PendingCommand.GetX(w.ctx, id).FinishedAt != nil })
		cmd := s.Client(w.ctx).PendingCommand.GetX(w.ctx, id)
		require.EqualValues(t, "succeeded", cmd.Status)
		require.Empty(t, cmd.Error)
		require.JSONEq(t, `{"v":"p\ufffdq"}`, string(cmd.Result))
	})
}
