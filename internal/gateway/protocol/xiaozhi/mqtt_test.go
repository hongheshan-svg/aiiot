package xiaozhi_test

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/gateway/session"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/sim"
	"github.com/hongheshan-svg/aiiot/internal/sim/mqttclient"
)

const toolsList = `{"jsonrpc":"2.0","id":7,"method":"tools/list"}`

var mqttEnv = []string{"AIIOT_MQTT__LISTEN=127.0.0.1:0", "AIIOT_MQTT__UDP__LISTEN=127.0.0.1:0"}

func newMQTTServer(t *testing.T, o options) *server {
	t.Helper()
	s := o.peer
	if s == nil {
		o.env = append(o.env, mqttEnv...)
		srv := newServer(t, storetest.New(t), o)
		srv.store.Client(srv.ctx).Product.UpdateOne(srv.product).
			SetProtocolConfig(json.RawMessage(`{"transport":"mqtt"}`)).ExecX(srv.ctx)
		return srv
	}
	o.env = append(o.env, mqttEnv...)
	return newServer(t, s.store, o)
}

// toy boots a device over the check-in and returns what it was told.
func (s *server) toy(o simOptions) (*simulator, sim.Settings) {
	s.t.Helper()
	o.transport = sim.TransportMQTT
	if o.identity.MAC == "" {
		o.identity = identity(s.t, 1)
	}
	d := s.simulator(o)
	r, err := d.Boot(ctxFor(s.t))
	require.NoError(s.t, err)
	require.Nil(s.t, r.WebSocket, "a device that is to use MQTT gets no websocket")
	require.NotEmpty(s.t, r.MQTT)
	s.secret(r.MQTT.String("password"))
	s.t.Cleanup(d.Disconnect)
	return d, r.MQTT
}

// idling keeps the toy connected and returns why it stopped.
func idling(t *testing.T, d *simulator) <-chan error {
	require.NoError(t, d.ConnectBroker(ctxFor(t)))
	done := make(chan error, 1)
	ctx := ctxFor(t)
	go func() { done <- d.Idle(ctx, -1) }()
	return done
}

func receive[T any](t *testing.T, c <-chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(wait):
		t.Fatal("nothing arrived")
		panic("unreachable")
	}
}

func messageOf[T core.Message](t *testing.T, s *server) T {
	t.Helper()
	for {
		if m, ok := receive(t, s.stub.messages).(T); ok {
			return m
		}
	}
}

func TestMQTTConversations(t *testing.T) {
	s := newMQTTServer(t, options{})
	// Audio travels apart from the messages that frame it, so a busy machine
	// may let a packet miss its reply.
	s.stub.set(func(s *stub) { s.frames = 20 })
	d, _ := s.toy(simOptions{scenario: sim.Scenario{Turns: 2}})
	require.NoError(t, d.ConnectBroker(ctxFor(t)))
	for range 2 {
		c, err := d.Connect(ctxFor(t))
		require.NoError(t, err)
		require.Len(t, c.ServerHello().SessionID, 36)
		result, err := c.Turn(ctxFor(t), make([]int16, 16000*3/10))
		require.NoError(t, err)
		require.Greater(t, result.RecvFrames, 10, "%+v", result)
		require.NoError(t, c.Close())
		require.True(t, messageOf[core.MediaClose](t, s).Direction == core.Up)
		for m := messageOf[core.MediaClose](t, s); !m.End; m = messageOf[core.MediaClose](t, s) {
		}
	}
	require.Len(t, s.stub.sessions, 1, "one session for both conversations")
	require.Positive(t, d.UDPStats().ProbesAnswered)
}

// A network that loses, repeats and reorders datagrams, and a NAT that moves
// the device in the middle of a conversation.
func TestMQTTBadNetwork(t *testing.T) {
	s := newMQTTServer(t, options{})
	s.stub.set(func(s *stub) { s.frames = 20 })
	d, _ := s.toy(simOptions{udp: sim.Impairment{Loss: 0.05, Duplicate: 0.15, Reorder: 0.15, RebindAfter: 3,
		ProbeEvery: 100 * time.Millisecond, Seed: 1}})
	require.NoError(t, d.ConnectBroker(ctxFor(t)))
	c, err := d.Connect(ctxFor(t))
	require.NoError(t, err)
	defer c.Close()
	for turn := range 3 {
		result, err := c.Turn(ctxFor(t), make([]int16, 16000))
		require.NoError(t, err)
		require.Greater(t, result.RecvFrames, 8, "turn %d: %+v", turn, result)
	}
	stats := d.UDPStats()
	require.Equal(t, uint64(1), stats.Rebinds)
	require.Positive(t, stats.Dropped)
	require.Positive(t, stats.Duplicated)
	require.Positive(t, stats.Reordered)
	s.stub.mu.Lock()
	defer s.stub.mu.Unlock()
	// Each packet is heard at most once.
	require.LessOrEqual(t, len(s.stub.uplink), 3*17)
	require.Greater(t, len(s.stub.uplink), 3*17*7/10)
}

// What the network loses is reported where it was, and what it reorders is put
// right, so that the audio keeps its length.
func TestMQTTUplinkKeepsItsLength(t *testing.T) {
	s := newMQTTServer(t, options{})
	s.stub.set(func(s *stub) { s.frames = 20 })
	d, _ := s.toy(simOptions{udp: sim.Impairment{Loss: 0.05, Reorder: 0.1, Seed: 3}})
	require.NoError(t, d.ConnectBroker(ctxFor(t)))
	c, err := d.Connect(ctxFor(t))
	require.NoError(t, err)
	defer c.Close()
	sent := 0
	for range 4 {
		result, err := c.Turn(ctxFor(t), make([]int16, 16000))
		require.NoError(t, err)
		sent += result.SentFrames
	}
	length := func() (frames, lost int) {
		s.stub.mu.Lock()
		defer s.stub.mu.Unlock()
		for _, f := range s.stub.uplink {
			lost += f.Lost
		}
		return len(s.stub.uplink), lost
	}
	// Only what was lost at the very end is not known to be missing.
	require.Eventually(t, func() bool { n, lost := length(); return n+lost >= sent-2 }, wait, 10*time.Millisecond)
	n, lost := length()
	require.LessOrEqual(t, n+lost, sent)
	require.Positive(t, lost)
	require.Positive(t, d.UDPStats().Reordered)
}

func TestMQTTIdleToy(t *testing.T) {
	s := newMQTTServer(t, options{})
	d, _ := s.toy(simOptions{})
	done := idling(t, d)
	cs := receive(t, s.stub.sessions)
	require.Eventually(t, func() bool { return s.device(identity(t, 1).MAC).Online }, wait, 10*time.Millisecond)
	_, ok := cs.Media()
	require.False(t, ok)
	// Nothing that would disturb it is sent.
	require.ErrorIs(t, cs.Send(core.MediaOpen{Direction: core.Down}), core.ErrUnsupported)
	require.ErrorIs(t, cs.Send(core.Transcript{Role: core.RoleAssistant, Text: "hi"}), core.ErrUnsupported)

	require.NoError(t, cs.Send(core.MCP{Payload: json.RawMessage(toolsList)}))
	require.Contains(t, string(receive(t, s.stub.replies).Payload), "self.get_device_status")
	require.NoError(t, cs.Send(core.FirmwareCheck{}))
	require.ErrorIs(t, receive(t, done), sim.ErrRebootRequested)
	d.Disconnect()
	require.Eventually(t, func() bool { return !s.device(identity(t, 1).MAC).Online }, wait, 10*time.Millisecond)
}

func TestMQTTHangUpKeepsTheConnection(t *testing.T) {
	// The idle timeout is for conversations only.
	s := newMQTTServer(t, options{limits: func(l *session.Limits) { l.IdleTimeout = 500 * time.Millisecond }})
	d, _ := s.toy(simOptions{})
	require.NoError(t, d.ConnectBroker(ctxFor(t)))
	cs := receive(t, s.stub.sessions)
	for _, hangUp := range []func(){
		func() { cs.Close(core.ReasonFinished) },
		func() {}, // silence
	} {
		c, err := d.Connect(ctxFor(t))
		require.NoError(t, err)
		hangUp()
		require.ErrorIs(t, c.Wait(ctxFor(t), wait), sim.ErrConnectionClosed)
		require.NoError(t, c.Close())
		for m := messageOf[core.MediaClose](t, s); !m.End; m = messageOf[core.MediaClose](t, s) {
		}
	}
	require.NoError(t, d.Idle(ctxFor(t), 1200*time.Millisecond), "an idle connection stays")
	require.NoError(t, cs.Send(core.MCP{Payload: json.RawMessage(toolsList)}))
	receive(t, s.stub.replies)
}

func TestMQTTResetWhileConnected(t *testing.T) {
	s := newMQTTServer(t, options{limits: func(l *session.Limits) { l.PresenceInterval = 200 * time.Millisecond }})
	d, settings := s.toy(simOptions{})
	done := idling(t, d)
	receive(t, s.stub.sessions)
	row := s.device(identity(t, 1).MAC)
	seen := *row.LastSeenAt
	require.Eventually(t, func() bool { return s.device(identity(t, 1).MAC).LastSeenAt.After(seen) },
		wait, 20*time.Millisecond, "idle connections are renewed")

	_, err := s.devices.Reset(s.ctx, row.ID, iam.System, true)
	require.NoError(t, err)
	require.ErrorIs(t, receive(t, done), sim.ErrConnectionClosed)
	// The credential is of no use any more.
	_, err = dialBroker(t, settings, nil)
	require.ErrorIs(t, err, mqttclient.ErrRefused)
}

func dialBroker(t *testing.T, m sim.Settings, change func(*mqttclient.Options)) (*mqttclient.Client, error) {
	t.Helper()
	o := mqttclient.Options{ClientID: m.String("client_id"), Username: m.String("username"), Password: m.String("password")}
	if change != nil {
		change(&o)
	}
	c, err := mqttclient.Dial(ctxFor(t), m.String("endpoint"), o)
	if err == nil {
		t.Cleanup(c.Abort)
	}
	return c, err
}

func TestMQTTRefusesWhatIsNotTheDevices(t *testing.T) {
	s := newMQTTServer(t, options{})
	_, first := s.toy(simOptions{identity: identity(t, 1)})
	_, second := s.toy(simOptions{identity: identity(t, 2)})
	for name, change := range map[string]func(*mqttclient.Options){
		"another's client id": func(o *mqttclient.Options) { o.ClientID = second.String("client_id") },
		"another's user name": func(o *mqttclient.Options) { o.Username = second.String("username") },
		"another's password":  func(o *mqttclient.Options) { o.Password = second.String("password") },
		"a changed password":  func(o *mqttclient.Options) { o.Password = "A" + o.Password[1:] + "A" },
		"no password":         func(o *mqttclient.Options) { o.Password = "" },
	} {
		_, err := dialBroker(t, first, change)
		require.Error(t, err, name)
	}
	c, err := dialBroker(t, first, nil)
	require.NoError(t, err)
	require.NoError(t, c.Close())
}

// Whatever a device publishes, its session goes on and answers the next hello.
func FuzzMQTTPayload(f *testing.F) {
	f.Add([]byte(`{"type":"hello","transport":"udp","audio_params":{"sample_rate":-1}}`))
	f.Add([]byte(`{"type":"goodbye","session_id":"x"}`))
	f.Add([]byte(`{"type":"listen","state":"start","mode":"manual"}`))
	f.Add([]byte(`{"type":"mcp","payload":[1]}`))
	f.Add([]byte(`{"type":`))
	f.Add([]byte{0xff, 0})
	f.Fuzz(func(t *testing.T, payload []byte) {
		if len(payload) == 0 || len(payload) > 4096 {
			return
		}
		s := newMQTTServer(t, options{})
		_, m := s.toy(simOptions{})
		answers := make(chan []byte, 8)
		c, err := dialBroker(t, m, func(o *mqttclient.Options) {
			o.OnMessage = func(_ string, p []byte) {
				select {
				case answers <- p:
				default:
				}
			}
		})
		require.NoError(t, err)
		require.NoError(t, c.Publish(m.String("publish_topic"), payload))
		require.NoError(t, c.Publish(m.String("publish_topic"), []byte(`{"type":"hello","transport":"udp"}`)))
		for {
			var in struct{ Type string }
			require.NoError(t, json.Unmarshal(receive(t, answers), &in))
			if in.Type == "hello" {
				return
			}
		}
	})
}

// Two nodes on one bus: a device that connects to the other node is reached
// there, and the first lets it go.
func TestMQTTTwoNodes(t *testing.T) {
	a := newMQTTServer(t, options{})
	b := newMQTTServer(t, options{peer: a})
	d, settings := a.toy(simOptions{})
	done := idling(t, d)
	receive(t, a.stub.sessions)

	// The same credential at the other node, as behind a balancer.
	onB := sim.Settings{}
	for k, v := range settings {
		onB[k] = v
	}
	_, res := b.post(request{headers: map[string]string{"Device-Id": identity(t, 1).MAC, "Client-Id": identity(t, 1).ClientID}, body: "{}"})
	onB["endpoint"] = section(res, "mqtt")["endpoint"]
	require.NotEqual(t, settings.String("endpoint"), onB.String("endpoint"))
	got := make(chan []byte, 8)
	c, err := dialBroker(t, onB, func(o *mqttclient.Options) {
		o.OnMessage = func(_ string, p []byte) { got <- p }
	})
	require.NoError(t, err)
	receive(t, b.stub.sessions)
	require.ErrorIs(t, receive(t, done), sim.ErrConnectionClosed, "one connection for a device")

	// Anyone on the bus reaches it where it is now.
	row := a.device(identity(t, 1).MAC)
	client := downlink.NewClient(a.bus, downlink.WithStore(a.store))
	require.Eventually(t, func() bool {
		return client.Send(a.ctx, row.ID, core.MCP{Payload: json.RawMessage(toolsList)}) == nil
	}, wait, 50*time.Millisecond)
	require.Contains(t, string(receive(t, got)), `"type":"mcp"`)

	// A node that shuts down closes its connections.
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	require.NoError(t, b.stop(ctx))
	receive(t, c.Done())
	require.False(t, a.device(identity(t, 1).MAC).Online)
}

func TestMQTTShutdownSaysGoodbye(t *testing.T) {
	s := newMQTTServer(t, options{})
	d, _ := s.toy(simOptions{})
	c, err := d.Connect(ctxFor(t))
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	require.NoError(t, s.stop(ctx))
	err = c.Wait(ctxFor(t), wait)
	require.ErrorIs(t, err, sim.ErrConnectionClosed)
	require.ErrorContains(t, err, "goodbye")
}

// Connections and conversations leave nothing behind.
func TestMQTTLeaksNothing(t *testing.T) {
	s := newMQTTServer(t, options{})
	s.stub.set(func(s *stub) { s.frames = 20 })
	round := func() {
		var toys []*simulator
		for n := 1; n <= 10; n++ {
			d, _ := s.toy(simOptions{identity: identity(t, n)})
			c, err := d.Connect(ctxFor(t))
			require.NoError(t, err)
			_, err = c.Turn(ctxFor(t), make([]int16, 16000*3/10))
			require.NoError(t, err)
			require.NoError(t, c.Close())
			toys = append(toys, d)
		}
		for _, d := range toys {
			d.Disconnect()
		}
		require.Eventually(t, func() bool {
			return s.store.Client(s.ctx).Device.Query().Where(entdevice.Online(true)).CountX(s.ctx) == 0
		}, wait, 20*time.Millisecond)
		for len(s.stub.sessions) > 0 {
			<-s.stub.sessions
		}
		for len(s.stub.messages) > 0 {
			<-s.stub.messages
		}
	}
	round()
	time.Sleep(200 * time.Millisecond)
	before := runtime.NumGoroutine()
	round()
	round()
	assert.Eventually(t, func() bool { return runtime.NumGoroutine() <= before+8 }, wait, 50*time.Millisecond,
		"goroutines: %d before, %d after", before, runtime.NumGoroutine())
}
