package session_test

// Control over connections that are not encrypted.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	devices "github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/device/devicetest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	wstransport "github.com/hongheshan-svg/aiiot/internal/gateway/transport/websocket"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func (w *world) allowPlaintext(allow bool) {
	w.store.Client(w.ctx).Product.UpdateOneID(w.product.ID).SetAllowPlaintextControl(allow).ExecX(w.ctx)
}

// refused checks the reply with which the platform refuses control.
func refused(t *testing.T, r core.ServiceReply, err error) {
	t.Helper()
	require.NoError(t, err)
	require.NotNil(t, r.Error)
	require.Equal(t, core.CodeLinkNotEncrypted, r.Error.Code)
}

// Every way of controlling a device over a plain link is refused, unless the
// product of the connected device allows it, and a switch counts at once.
func TestControlOverAPlainLink(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		meter := w.child(w.device, "1")
		w.allowPlaintext(false)
		// The meter's product does not decide: the link is the gateway's.
		s.Client(w.ctx).Product.UpdateOneID(meter.ProductID).SetAllowPlaintextControl(true).ExecX(w.ctx)

		var offered atomic.Int32
		sessions := make(chan capability.Session, 1)
		first := &gatewaytest.Capability{Called: "first", SubDevices: true,
			OnAttach: func(_ context.Context, s capability.Session) error { sessions <- s; return nil },
			OnCall: func(context.Context, core.ServiceCall) (core.ServiceReply, bool, error) {
				offered.Add(1)
				return core.ServiceReply{}, false, nil
			}}
		n := w.node(limits(), first)
		c := n.dial()
		n.online(c)
		got := n.answering(c)
		sess := next(t, sessions)
		client := w.client()
		require.False(t, w.reload().LinkEncrypted)

		set := core.PropertySet{Values: values(1)}
		for _, id := range []uuid.UUID{w.device.ID, meter.ID} {
			r, err := client.Call(w.tctx(), id, core.ServiceCall{Service: "open"})
			refused(t, r, err)
			r, err = client.SetProperties(w.tctx(), id, set)
			refused(t, r, err)
			require.ErrorIs(t, client.Send(w.tctx(), id, core.ServiceCall{Service: "open"}), core.ErrLinkNotEncrypted)
			require.ErrorIs(t, client.Send(w.tctx(), id, set), core.ErrLinkNotEncrypted)
		}
		for _, sub := range []string{"", "1"} {
			r, err := sess.Call(w.tctx(), core.ServiceCall{ID: "mine", Sub: sub, Service: "open"})
			refused(t, r, err)
			require.Equal(t, []string{"mine", sub}, []string{r.ID, r.Sub})
			r, err = sess.SetProperties(w.tctx(), core.PropertySet{Sub: sub, Values: values(1)})
			refused(t, r, err)
			require.ErrorIs(t, sess.Send(core.PropertySet{Sub: sub, Values: values(1)}), core.ErrLinkNotEncrypted)
		}
		// What is not control goes through.
		require.NoError(t, sess.Send(core.Transcript{Role: core.RoleAssistant, Text: "hello"}))
		require.Equal(t, "hello", next(t, got).(core.Transcript).Text, "nothing else reached the device")
		require.Zero(t, offered.Load(), "nor a capability")
		require.EqualValues(t, 14, n.metric("control_refused_total"))
		require.Equal(t, 1, strings.Count(n.logs.String(), "refused to control"), "logged once")
		require.NotContains(t, n.logs.String(), "trusted_proxies", "no header was ignored")

		// MCP and native messages: discovery and what the adapter calls
		// harmless go through, the rest is refused from Send and counted.
		listing := core.MCP{Payload: json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)}
		tool := core.MCP{Payload: json.RawMessage(`{"jsonrpc":"2.0","id":2,"method":"tools/call"}`)}
		require.ErrorIs(t, sess.Send(tool), core.ErrLinkNotEncrypted)
		require.ErrorIs(t, client.Send(w.tctx(), w.device.ID, tool), core.ErrLinkNotEncrypted)
		require.ErrorIs(t, sess.Send(core.Native{Name: "reboot"}), core.ErrLinkNotEncrypted)
		require.EqualValues(t, 17, n.metric("control_refused_total"))
		require.NoError(t, sess.Send(listing))
		require.NoError(t, sess.Send(core.Native{Name: "goodbye"}))
		require.Equal(t, listing, next(t, got))
		require.Equal(t, core.Native{Name: "goodbye"}, next(t, got))

		w.allowPlaintext(true)
		require.NoError(t, sess.Send(tool))
		require.Equal(t, tool, next(t, got))
		r, err := client.Call(w.tctx(), meter.ID, core.ServiceCall{Service: "open"})
		require.NoError(t, err)
		require.Nil(t, r.Error)
		require.Equal(t, "1", core.SubOf(next(t, got)))
		require.EqualValues(t, 1, offered.Load())

		w.allowPlaintext(false)
		r, err = client.SetProperties(w.tctx(), meter.ID, set)
		refused(t, r, err)
	})
}

// A command that waited fails when the device connects over a plain link.
func TestQueuedCommandOverAPlainLink(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		w.allowPlaintext(false)
		meter := w.child(w.device, "1")
		own := w.queue(w.device.ID, call("open"))
		set := w.queue(meter.ID, core.PropertySet{Values: values(5)})
		n := w.node(limits(), echo("first"))
		c := n.dial()
		for _, id := range []uuid.UUID{own, set} {
			row := w.finished(id)
			require.EqualValues(t, "failed", row.Status)
			require.True(t, strings.HasPrefix(row.Error, core.CodeLinkNotEncrypted+": "), row.Error)
			require.Nil(t, row.DeliveredAt, "it was not delivered")
		}
		// Nothing reached the device: the first it gets is the answer to this.
		require.NoError(t, c.Send(w.tctx(), core.Event{ID: "e"}))
		require.Equal(t, "first:e", n.recv(c).(core.Transcript).Text)
	})
}

// Behind a trusted proxy that says the device used TLS, the link is encrypted
// and needs no opt-in; the same header from anybody else changes nothing.
func TestTrustedProxySaysTLS(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	w.allowPlaintext(false)
	n := w.node(limits())
	for _, c := range []struct {
		trusted string
		want    bool
	}{{"127.0.0.0/8", true}, {"192.0.2.0/24", false}} {
		router := chi.NewRouter()
		acceptor := n.runtime.Acceptor(n.adapter)
		n.adapter.Mount(router, protocol.Endpoints{Acceptor: acceptor, WebSocket: wstransport.Handler(acceptor,
			wstransport.Options{MaxFrameBytes: 64 << 10, PingInterval: wait,
				TrustedProxies: []netip.Prefix{netip.MustParsePrefix(c.trusted)}})})
		srv := httptest.NewServer(router)
		client, _, err := gatewaytest.Dial(w.tctx(), srv.URL, n.token(w.device), http.Header{"X-Forwarded-Proto": {"https"}})
		require.NoError(t, err)
		n.online(client)
		require.Equal(t, c.want, w.reload().LinkEncrypted, c.trusted)
		got := n.answering(client)
		r, err := w.client().Call(w.tctx(), w.device.ID, core.ServiceCall{Service: "open", Arguments: json.RawMessage(`1`)})
		if c.want {
			require.NoError(t, err)
			require.Nil(t, r.Error)
			require.Equal(t, "open", next(t, got).(core.ServiceCall).Service)
		} else {
			refused(t, r, err)
		}
		// Only a header that was not believed is worth a hint.
		require.Equal(t, !c.want, strings.Contains(n.logs.String(), "xiaozhi.trusted_proxies"), c.trusted)
		require.NoError(t, client.WS.Close(websocket.StatusNormalClosure, ""))
		n.eventually("offline", func() bool { return !w.reload().Online })
		require.False(t, w.reload().LinkEncrypted)
		srv.Close()
	}
}

// onlyMeters is what the registry asks about plugins when "meter" is the only
// capability that serves devices behind a gateway.
type onlyMeters struct{ devicetest.Permissive }

func (onlyMeters) ServesSubDevices(name string) (bool, error) { return name == "meter", nil }

// A capability that does not declare that it serves devices behind a gateway is
// not attached for one and sees nothing about it, and such a device cannot be
// registered.
func TestCapabilityThatDoesNotServeSubDevices(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	w.product.Update().SetCapabilities([]string{"gateway", "direct"}).ExecX(w.ctx)
	meter := w.childWith("1", "lonely", "direct", "meter")
	var j journal
	lonely, direct := j.capability("lonely"), j.capability("direct")
	lonely.SubDevices, direct.SubDevices = false, false
	var taken atomic.Int32
	direct.OnCall = func(context.Context, core.ServiceCall) (core.ServiceReply, bool, error) {
		taken.Add(1)
		return core.ServiceReply{}, true, nil
	}
	n := w.node(limits(), j.capability("gateway"), lonely, direct, j.capability("meter"))
	c := n.dial()
	n.online(c)
	require.NoError(t, c.Send(w.tctx(), core.Event{Sub: "1", ID: "a"}))
	require.NoError(t, c.Send(w.tctx(), core.Event{ID: "mark"}))
	var got []string
	w.eventually("handled", func() bool {
		got = append(got, j.take()...)
		return len(got) > 0 && got[len(got)-1] == "direct :mark"
	})
	require.Equal(t, []string{"attach gateway", "attach direct", "attach meter", "meter 1:a", "gateway :mark", "direct :mark"}, got)

	answers := n.answering(c)
	_, err := w.client().Call(w.tctx(), meter.ID, core.ServiceCall{Service: "read"})
	require.NoError(t, err)
	require.Equal(t, "1", core.SubOf(next(t, answers)), "it goes to the device")
	require.Zero(t, taken.Load())

	product := w.store.Client(w.ctx).Product.Create().SetKey("p-" + uuid.NewString()).SetName("Toy").SetCategory("generic").
		SetProtocol(gatewaytest.Protocol).SetProvisioning(category.ProvisioningPreregistered).
		SetCapabilities([]string{"direct"}).SaveX(w.ctx)
	registry := devices.New(w.store, nil, devices.Options{Plugins: onlyMeters{}})
	_, err = registry.Register(w.ctx, devices.Registration{ProductID: product.ID, Key: "k", ParentID: &w.device.ID, Address: "2"})
	require.ErrorIs(t, err, devices.ErrNotBehindGateway)
}
