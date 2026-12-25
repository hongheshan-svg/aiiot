package session_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	devices "github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/device/devicetest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// child registers a device behind gw, of a preregistered product.
func (w *world) child(gw *ent.Device, address string) *ent.Device {
	w.t.Helper()
	c := w.store.Client(w.ctx)
	p := c.Product.Create().SetKey("m-" + uuid.NewString()).SetName("Meter").SetCategory("generic").
		SetProtocol(gatewaytest.Protocol).SetProvisioning(category.ProvisioningPreregistered).
		SetCapabilities([]string{"first", "second"}).SaveX(w.ctx)
	d, err := w.registry().Register(w.ctx, devices.Registration{ProductID: p.ID, Key: "meter-" + address, ParentID: &gw.ID, Address: address})
	require.NoError(w.t, err)
	return w.get(d.ID) // d belongs to the transaction
}

func (w *world) registry() *devices.Registry { return devices.New(w.store, nil, devicetest.Options()) }

func (w *world) get(id uuid.UUID) *ent.Device { return w.store.Client(w.ctx).Device.GetX(w.ctx, id) }

func (w *world) client() *downlink.Client {
	return downlink.NewClient(w.bus, downlink.WithStore(w.store))
}

// seen is a message with the device the session says it is about.
type seen struct {
	core.Message
	sub core.DeviceRef
	ok  bool
}

// watcher is a capability that passes on all it sees.
func watcher(name string) (*gatewaytest.Capability, chan seen) {
	got := make(chan seen, 256)
	return &gatewaytest.Capability{Called: name, SubDevices: true, OnHandle: func(_ context.Context, s capability.Session, m core.Message) {
		ref, ok := s.Sub(core.SubOf(m))
		got <- seen{m, ref, ok}
	}}, got
}

func next[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(wait):
		t.Fatal("nothing came")
		panic("unreachable")
	}
}

func values(n int) map[string]json.RawMessage {
	return map[string]json.RawMessage{"v": json.RawMessage(strconv.Itoa(n))}
}

func TestChildCannotConnect(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		n := w.node(limits())
		gw := w.newDevice()
		require.NoError(t, w.registry().SetParent(w.ctx, w.device.ID, &gw.ID, "1"))
		_, status, err := gatewaytest.Dial(w.tctx(), n.url, n.token(w.device))
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, status)
	})
}

// A device that is put behind a gateway while it is connected loses its
// connection when the presence is renewed.
func TestConnectedDeviceBecomesChild(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	l := limits()
	l.PresenceInterval = 20 * time.Millisecond
	n := w.node(l)
	c := n.dial()
	n.online(c)
	gw := w.newDevice()
	require.NoError(t, w.registry().SetParent(w.ctx, w.device.ID, &gw.ID, "1"))
	n.closed(c.WS)
	require.False(t, w.reload().Online)
}

func TestUplinkFromChildren(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		meter, off := w.child(w.device, "3"), w.child(w.device, "4")
		off.Update().SetStatus("disabled").ExecX(w.ctx)
		stranger := w.child(w.newDevice(), "5") // behind another gateway
		capture, got := watcher("first")
		n := w.node(limits(), capture)
		c := n.dial()

		report := core.PropertyReport{Sub: "3", Values: values(1)}
		require.NoError(t, c.Send(w.tctx(), report))
		m := next(t, got)
		require.Equal(t, report, m.Message)
		require.True(t, m.ok)
		require.Equal(t, core.DeviceRef{TenantID: meter.TenantID, ProductID: meter.ProductID, DeviceID: meter.ID,
			ProductKey: m.sub.ProductKey, DeviceKey: "meter-3", Via: *meter.ParentID}, m.sub)
		require.NotEmpty(t, m.sub.ProductKey)

		// The first report has activated it.
		row := w.get(meter.ID)
		require.EqualValues(t, "active", row.Status)
		require.NotNil(t, row.ActivatedAt)
		require.False(t, row.Online, "data is not a statement about reachability")

		// What belongs to nobody does not reach the handlers.
		for _, sub := range []string{"4", "5", "nobody", "nobody", "3 "} {
			require.NoError(t, c.Send(w.tctx(), core.Event{Sub: sub, ID: "alarm"}))
		}
		require.NoError(t, c.Send(w.tctx(), core.Event{ID: "own"}))
		m = next(t, got)
		require.Equal(t, core.Event{ID: "own"}, m.Message)
		require.False(t, m.ok)
		require.EqualValues(t, 4, n.metric("sub_device_messages_dropped_total", "unknown"))
		require.EqualValues(t, 1, n.metric("sub_device_messages_dropped_total", "disabled"))
		require.EqualValues(t, "inactive", w.get(stranger.ID).Status)
	})
}

func TestChildPresence(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		one, two, silent := w.child(w.device, "1"), w.child(w.device, "2"), w.child(w.device, "3")
		capture, got := watcher("first")
		sessions := make(chan capability.Session, 4)
		capture.OnAttach = func(_ context.Context, s capability.Session) error { sessions <- s; return nil }
		l := limits()
		l.PresenceInterval = 50 * time.Millisecond
		n := w.node(l, capture)
		c := n.dial()
		n.online(c)

		say := func(sub string, online bool) {
			t.Helper()
			require.NoError(t, c.Send(w.tctx(), core.Presence{Sub: sub, Online: online}))
			require.Equal(t, sub, core.SubOf(next(t, got).Message))
		}
		say("3", false)
		require.EqualValues(t, "inactive", w.get(silent.ID).Status, "a meter that does not answer has not been reached")
		say("1", true)
		// A capability that finds out by itself reports in the same way.
		sess := next(t, sessions)
		require.ErrorIs(t, sess.Report(core.Presence{Online: true}), core.ErrUnsupported)
		require.ErrorIs(t, sess.Report(core.Event{Sub: "2"}), core.ErrUnsupported)
		require.NoError(t, sess.Report(core.Presence{Sub: "2", Online: true}))
		next(t, got)
		for _, d := range []*ent.Device{one, two} {
			row := w.get(d.ID)
			require.True(t, row.Online)
			require.Equal(t, c.Hello.SessionID, *row.ConnectionID)
			require.EqualValues(t, "active", row.Status)
		}
		first := *w.get(one.ID).LastSeenAt
		w.eventually("kept fresh", func() bool { return w.get(one.ID).LastSeenAt.After(first) })

		say("1", false)
		require.False(t, w.get(one.ID).Online)
		require.True(t, w.reload().Online, "the gateway itself is not concerned")
		require.True(t, w.get(two.ID).Online)
		say("1", true)

		// What a sweep gets wrong is put right, for the devices that are still there.
		w.get(two.ID).Update().SetOnline(false).ClearConnectionID().ExecX(w.ctx)
		require.NoError(t, w.registry().SetParent(w.ctx, one.ID, &w.device.ID, "9"))
		w.eventually("back online", func() bool { return w.get(two.ID).Online })
		require.False(t, w.get(one.ID).Online, "nobody has reached it at the new address")

		require.NoError(t, c.WS.Close(websocket.StatusNormalClosure, ""))
		w.eventually("offline with the gateway", func() bool { return !w.get(two.ID).Online && !w.reload().Online })
		require.Nil(t, w.get(two.ID).ConnectionID)
	})
}

// The end of an old connection does not touch what a newer one has said.
func TestOldGatewaySessionKeepsChildrenOfNewer(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	meter := w.child(w.device, "1")
	capture, got := watcher("first")
	n := w.node(limits(), capture)
	c := n.dial()
	n.online(c)
	require.NoError(t, c.Send(w.tctx(), core.Presence{Sub: "1", Online: true}))
	next(t, got)
	db := w.store.Client(w.ctx)
	db.Device.UpdateOneID(w.device.ID).SetConnectionID("newer").ExecX(w.ctx)
	db.Device.UpdateOneID(meter.ID).SetConnectionID("newer").ExecX(w.ctx)
	require.NoError(t, c.WS.Close(websocket.StatusNormalClosure, ""))
	w.eventually("teardown", func() bool { return n.metric("connections_closed_total") == 1 })
	require.True(t, w.get(meter.ID).Online)
}

// answering plays a gateway that records requests and answers them.
func (n *node) answering(c *gatewaytest.Client) chan core.Message {
	got := make(chan core.Message, 256)
	go func() {
		for {
			m, err := c.Recv(n.ctx)
			if err != nil {
				return
			}
			got <- m
			switch m := m.(type) {
			case core.ServiceCall:
				if m.Service != "ignore" {
					_ = c.Send(n.ctx, core.ServiceReply{ID: m.ID, Result: m.Arguments})
				}
			case core.PropertySet:
				_ = c.Send(n.ctx, core.ServiceReply{ID: m.ID, Result: m.Values["v"]})
			}
		}
	}()
	return got
}

func TestReachChildFromAnotherNode(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		one, two := w.child(w.device, "1"), w.child(w.device, "2")
		holder := w.node(limits())
		w.node(limits())     // a node without the gateway
		client := w.client() // knows only the store and the bus
		_, err := client.Call(w.tctx(), one.ID, core.ServiceCall{Service: "read"})
		require.ErrorIs(t, err, downlink.ErrOffline)

		c := holder.dial()
		holder.online(c)
		got := holder.answering(c)
		r, err := client.Call(w.tctx(), one.ID, core.ServiceCall{ID: "mine", Service: "read", Arguments: json.RawMessage(`1`)})
		require.NoError(t, err)
		require.Equal(t, core.ServiceReply{ID: "mine", Sub: "1", Result: json.RawMessage(`1`)}, r, "the device left Sub empty")
		require.Equal(t, "1", core.SubOf(next(t, got)))

		// Writing a property takes the same way, for a child and for the gateway.
		r, err = client.SetProperties(w.tctx(), two.ID, core.PropertySet{Values: values(7)})
		require.NoError(t, err)
		require.Equal(t, core.ServiceReply{Sub: "2", Result: json.RawMessage(`7`)}, r)
		set := next(t, got).(core.PropertySet)
		require.Equal(t, values(7), set.Values)
		require.Equal(t, "2", set.Sub)
		r, err = client.SetProperties(w.tctx(), w.device.ID, core.PropertySet{ID: "x", Values: values(8)})
		require.NoError(t, err)
		require.Equal(t, core.ServiceReply{ID: "x", Result: json.RawMessage(`8`)}, r)
		require.Empty(t, next(t, got).(core.PropertySet).Sub)

		require.NoError(t, client.Send(w.tctx(), one.ID, core.ServiceCall{Service: "fire"}))
		require.Equal(t, "1", core.SubOf(next(t, got)))
		require.ErrorIs(t, client.Send(w.tctx(), one.ID, core.Emotion{Name: "x"}), core.ErrUnsupported,
			"it would reach the gateway")
		_, err = client.Call(w.tctx(), one.ID, core.ServiceCall{Sub: "2", Service: "read"})
		require.ErrorIs(t, err, core.ErrUnsupported)

		// The two change places. The client's route is old, and still the right
		// device gets the message.
		reg := w.registry()
		require.NoError(t, reg.SetParent(w.ctx, one.ID, &w.device.ID, "x"))
		require.NoError(t, reg.SetParent(w.ctx, two.ID, &w.device.ID, "1"))
		require.NoError(t, reg.SetParent(w.ctx, one.ID, &w.device.ID, "2"))
		r, err = client.Call(w.tctx(), one.ID, core.ServiceCall{Service: "read"})
		require.NoError(t, err)
		require.Equal(t, "2", r.Sub)
		require.Equal(t, "2", core.SubOf(next(t, got)))

		// A child taken out of the gateway is offline, a disabled one as well.
		require.NoError(t, reg.SetParent(w.ctx, one.ID, nil, ""))
		_, err = client.Call(w.tctx(), one.ID, core.ServiceCall{Service: "read"})
		require.ErrorIs(t, err, downlink.ErrOffline)
		w.get(two.ID).Update().SetStatus("disabled").ExecX(w.ctx)
		_, err = client.Call(w.tctx(), two.ID, core.ServiceCall{Service: "read"})
		require.ErrorIs(t, err, downlink.ErrOffline)
		require.Empty(t, got)
	})
}

func TestOnlyWillingHandlersSeeCallsForChildren(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	meter := w.child(w.device, "1")
	calls := make(chan string, 8)
	take := func(name string, sub bool) *gatewaytest.Capability {
		return &gatewaytest.Capability{Called: name, SubDevices: sub, OnCall: func(_ context.Context, call core.ServiceCall) (core.ServiceReply, bool, error) {
			calls <- name + ":" + call.Sub
			return core.ServiceReply{}, call.Service == name, nil
		}}
	}
	n := w.node(limits(), take("first", false), take("second", true))
	c := n.dial()
	n.online(c)
	got := n.answering(c)
	client := w.client()

	r, err := client.Call(w.tctx(), meter.ID, core.ServiceCall{Service: "first"})
	require.NoError(t, err)
	require.Equal(t, "1", r.Sub)
	require.Equal(t, "second:1", next(t, calls), "the first would have taken it")
	require.Equal(t, "1", core.SubOf(next(t, got)), "so it goes to the device")
	r, err = client.Call(w.tctx(), meter.ID, core.ServiceCall{Service: "second"})
	require.NoError(t, err)
	require.Equal(t, "1", r.Sub, "filled in for a handler too")
	require.Equal(t, "second:1", next(t, calls))

	_, err = client.Call(w.tctx(), w.device.ID, core.ServiceCall{Service: "first"})
	require.NoError(t, err)
	require.Equal(t, "first:", next(t, calls))
	require.Empty(t, got)
	require.Empty(t, calls)
}

func TestDeliverBesideTheConnection(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	capture, got := watcher("first")
	running := make(chan struct{}, 1)
	handle := capture.OnHandle
	capture.OnHandle = func(ctx context.Context, s capability.Session, m core.Message) {
		select {
		case running <- struct{}{}:
		default:
			t.Error("two messages are handled at once")
		}
		time.Sleep(100 * time.Microsecond)
		handle(ctx, s, m)
		<-running
	}
	n := w.node(limits(), capture)
	client := w.client()
	photo := func(i int) core.Attachment {
		return core.Attachment{ID: fmt.Sprint(i), Kind: core.AttachmentImage, MIMEType: "image/jpeg", BlobKey: "k", Size: 1}
	}
	require.ErrorIs(t, client.Deliver(w.tctx(), w.device.ID, photo(0)), downlink.ErrOffline)

	c := n.dial()
	n.online(c)
	sent := make(chan error, 1)
	go func() { // the device goes on talking
		var err error
		for i := 0; i < 50 && err == nil; i++ {
			err = c.Send(w.ctx, core.Event{ID: fmt.Sprint(i)})
		}
		sent <- err
	}()
	for i := range 20 {
		require.NoError(t, client.Deliver(w.tctx(), w.device.ID, photo(i)))
	}
	require.NoError(t, <-sent)
	events, photos := 0, 0
	for range 70 {
		switch m := next(t, got).Message.(type) {
		case core.Event:
			require.Equal(t, fmt.Sprint(events), m.ID)
			events++
		case core.Attachment:
			require.Equal(t, photo(photos), m)
			photos++
		}
	}
	require.Equal(t, []int{50, 20}, []int{events, photos})

	for _, m := range []core.Message{core.Event{ID: "x"}, core.ServiceReply{ID: "x"}, core.MediaFrame{}, nil} {
		require.ErrorIs(t, client.Deliver(w.tctx(), w.device.ID, m), core.ErrUnsupported)
	}
	meter := w.child(w.device, "1")
	require.ErrorIs(t, client.Deliver(w.tctx(), meter.ID, photo(1)), core.ErrUnsupported)

	require.NoError(t, c.WS.Close(websocket.StatusNormalClosure, ""))
	w.eventually("offline", func() bool { return !w.reload().Online })
	require.ErrorIs(t, client.Deliver(w.tctx(), w.device.ID, photo(1)), downlink.ErrOffline)
}

func TestProtocolConfigReachesTheAdapter(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		w.product.Update().SetProtocolConfig(json.RawMessage(`{"registers":[1]}`)).ExecX(w.ctx)
		w.device.Update().SetProtocolConfig(json.RawMessage(`{"slave":2}`)).ExecX(w.ctx)
		products := make(chan *core.Product, 1)
		n := w.node(limits(), &gatewaytest.Capability{Called: "first", OnAttach: func(_ context.Context, s capability.Session) error {
			products <- s.Product()
			return nil
		}})
		n.dial()
		require.JSONEq(t, `{"registers":[1]}`, string(next(t, products).ProtocolConfig))
		require.JSONEq(t, `{"slave":2}`, string(n.adapter.LastPeer().ProtocolConfig))
	})
}
