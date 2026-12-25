package session_test

// Which capabilities see what concerns a device behind the gateway.

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/session"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// childWith registers a device behind the gateway whose product lists exactly
// these capabilities.
func (w *world) childWith(address string, capabilities ...string) *ent.Device {
	w.t.Helper()
	d := w.child(w.device, address)
	w.store.Client(w.ctx).Product.UpdateOneID(d.ProductID).SetCapabilities(capabilities).ExecX(w.ctx)
	return d
}

// journal records, by capability, what is attached, seen and closed.
type journal struct {
	mu      sync.Mutex
	entries []string
}

func (j *journal) add(s string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.entries = append(j.entries, s)
}

func (j *journal) take() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := j.entries
	j.entries = nil
	return out
}

func (j *journal) capability(name string) *gatewaytest.Capability {
	return &gatewaytest.Capability{Called: name, SubDevices: true,
		OnAttach: func(context.Context, capability.Session) error { j.add("attach " + name); return nil },
		OnHandle: func(_ context.Context, s capability.Session, m core.Message) {
			if e, ok := m.(core.Event); ok {
				j.add(name + " " + e.Sub + ":" + e.ID)
			}
		},
		OnClose: func(capability.Session) { j.add("close " + name) },
	}
}

// The capabilities of a device's own product see what concerns it. One that
// only devices behind the gateway have is attached when the first of them is
// seen, once, and sees nothing from before.
func TestCapabilitiesOfTheOwnProduct(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		w.product.Update().SetCapabilities([]string{"gateway", "both"}).ExecX(w.ctx)
		w.childWith("1", "meter", "both")
		w.childWith("2", "other", "absent")
		w.childWith("3")
		var j journal
		n := w.node(limits(), j.capability("gateway"), j.capability("both"), j.capability("meter"), j.capability("other"))
		c := n.dial()
		n.online(c)
		send := func(sub, id string, want ...string) {
			t.Helper()
			require.NoError(t, c.Send(w.tctx(), core.Event{Sub: sub, ID: id}))
			// A message of the gateway's own marks the end of those before it.
			require.NoError(t, c.Send(w.tctx(), core.Event{ID: "mark"}))
			var got []string
			w.eventually("handled", func() bool {
				got = append(got, j.take()...)
				return len(got) > 0 && got[len(got)-1] == "both :mark"
			})
			require.Equal(t, append(want, "gateway :mark", "both :mark"), got)
		}
		require.Equal(t, []string{"attach gateway", "attach both"}, j.take())
		send("", "a", "gateway :a", "both :a")
		send("1", "b", "attach meter", "meter 1:b", "both 1:b")
		send("2", "c", "attach other", "other 2:c")
		send("3", "d")
		send("1", "e", "meter 1:e", "both 1:e")
		send("", "f", "gateway :f", "both :f")

		require.NoError(t, c.WS.Close(websocket.StatusNormalClosure, ""))
		n.eventually("closed", func() bool { return n.metric("connections_closed_total") == 1 })
		require.Equal(t, []string{"close other", "close meter", "close both", "close gateway"}, j.take())
	})
}

// A capability that cannot be attached for a device behind the gateway does not
// end the session, and is tried again when the list of devices is read again.
func TestLateAttachFails(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	w.product.Update().SetCapabilities([]string{"gateway"}).ExecX(w.ctx)
	w.childWith("1", "flaky", "meter")
	var j journal
	gateway, flaky, meter := j.capability("gateway"), j.capability("flaky"), j.capability("meter")
	var broken atomic.Bool
	broken.Store(true)
	var attempts atomic.Int32
	sessions := make(chan capability.Session, 1)
	gateway.OnAttach = func(_ context.Context, s capability.Session) error { sessions <- s; return nil }
	flaky.OnAttach = func(context.Context, capability.Session) error {
		attempts.Add(1)
		if broken.Load() {
			return errors.New("not now")
		}
		return nil
	}
	n := w.node(limits(), gateway, flaky, meter)
	c := n.dial()
	n.online(c)
	sess := next(t, sessions)
	var got []string
	send := func(id string) {
		t.Helper()
		require.NoError(t, c.Send(w.tctx(), core.Event{Sub: "1", ID: id}))
		require.NoError(t, c.Send(w.tctx(), core.Event{ID: "mark-" + id}))
		w.eventually("handled", func() bool {
			got = append(got, j.take()...)
			return len(got) > 0 && got[len(got)-1] == "gateway :mark-"+id
		})
	}
	send("a")
	send("b")
	require.EqualValues(t, 1, attempts.Load(), "not for every message")
	require.EqualValues(t, 1, n.metric("capability_attach_failures_total", "flaky"))
	require.Contains(t, n.logs.String(), "could not attach a capability")

	broken.Store(false)
	session.AdvanceRosterClock(sess, time.Hour)
	send("c")
	require.EqualValues(t, 2, attempts.Load())
	require.Equal(t, []string{
		"attach meter", "meter 1:a", "gateway :mark-a", "meter 1:b", "gateway :mark-b",
		"flaky 1:c", "meter 1:c", "gateway :mark-c",
	}, got)
	require.True(t, w.reload().Online)
}

// A call for a device behind the gateway is offered to the handlers of its
// product only, also before the device has said anything.
func TestCallAttachesForTheDevice(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	w.product.Update().SetCapabilities([]string{"gateway"}).ExecX(w.ctx)
	meter := w.childWith("1", "meter")
	bare := w.childWith("2")
	calls := make(chan string, 8)
	take := func(name string) *gatewaytest.Capability {
		return &gatewaytest.Capability{Called: name, SubDevices: true, OnCall: func(_ context.Context, call core.ServiceCall) (core.ServiceReply, bool, error) {
			calls <- name + ":" + call.Sub
			return core.ServiceReply{Result: json.RawMessage(`"` + name + `"`)}, true, nil
		}}
	}
	var attached atomic.Int32
	m := take("meter")
	m.OnAttach = func(context.Context, capability.Session) error { attached.Add(1); return nil }
	n := w.node(limits(), take("gateway"), m)
	c := n.dial()
	n.online(c)
	got := n.answering(c)
	client := w.client()

	require.Zero(t, attached.Load())
	for range 2 {
		r, err := client.Call(w.tctx(), meter.ID, core.ServiceCall{Service: "read"})
		require.NoError(t, err)
		require.JSONEq(t, `"meter"`, string(r.Result))
		require.Equal(t, "meter:1", next(t, calls))
	}
	require.EqualValues(t, 1, attached.Load())
	require.Empty(t, got)
	// The gateway's capability is not the other device's: the call goes to it.
	_, err := client.Call(w.tctx(), bare.ID, core.ServiceCall{Service: "read", Arguments: json.RawMessage(`1`)})
	require.NoError(t, err)
	require.Equal(t, "2", core.SubOf(next(t, got)))
	require.Empty(t, calls)
	r, err := client.Call(w.tctx(), w.device.ID, core.ServiceCall{Service: "read"})
	require.NoError(t, err)
	require.JSONEq(t, `"gateway"`, string(r.Result))
}

// SubDevice gives the device behind the gateway with its product.
func TestSubDeviceProduct(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	meter := w.childWith("1", "first")
	w.store.Client(w.ctx).Product.UpdateOneID(meter.ProductID).
		SetThingModel(json.RawMessage(`{"properties":[{"id":"v","type":"float","access":"r"}]}`)).ExecX(w.ctx)
	sessions := make(chan capability.Session, 1)
	n := w.node(limits(), &gatewaytest.Capability{Called: "first", OnAttach: func(_ context.Context, s capability.Session) error {
		sessions <- s
		return nil
	}})
	n.dial()
	sess := next(t, sessions)
	ref, p, ok := sess.SubDevice("1")
	require.True(t, ok)
	require.Equal(t, meter.ID, ref.DeviceID)
	require.Equal(t, ref.ProductID, p.ID)
	require.Equal(t, []string{"first"}, p.Capabilities)
	_, declared := p.Model.Property("v")
	require.True(t, declared)
	_, p, ok = sess.SubDevice("9")
	require.False(t, ok)
	require.Nil(t, p)
}

// Only a sign of life activates a registered device behind the gateway.
func TestActivationNeedsEvidence(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		read, answers, online := w.child(w.device, "1"), w.child(w.device, "2"), w.child(w.device, "3")
		capture, got := watcher("first")
		n := w.node(limits(), capture)
		c := n.dial()
		n.online(c)
		send := func(m core.Message) {
			t.Helper()
			require.NoError(t, c.Send(w.tctx(), m))
			next(t, got)
		}
		bad := map[string]core.Quality{"v": core.QualityBad}
		for _, m := range []core.Message{
			core.PropertyReport{Sub: "1", Quality: bad},
			core.PropertyReport{Sub: "1", Values: values(1), Quality: bad},
			core.PropertyReport{Sub: "1"},
			core.Presence{Sub: "1"},
			core.Event{Sub: "1", ID: "e"},
		} {
			send(m)
			require.EqualValues(t, "inactive", w.get(read.ID).Status, "%#v", m)
		}
		send(core.PropertyReport{Sub: "1", Values: map[string]json.RawMessage{"v": json.RawMessage("1"), "w": json.RawMessage("2")}, Quality: bad})
		require.EqualValues(t, "active", w.get(read.ID).Status)

		send(core.PropertyReport{Sub: "2", Values: values(1), Quality: map[string]core.Quality{"v": core.QualityUncertain}})
		require.EqualValues(t, "active", w.get(answers.ID).Status)
		send(core.Presence{Sub: "3", Online: true})
		require.EqualValues(t, "active", w.get(online.ID).Status)
	})
}
