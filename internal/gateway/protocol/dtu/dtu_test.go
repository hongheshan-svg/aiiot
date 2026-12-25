package dtu_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

func TestOpening(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, defaults())
		gw := w.register(w.gateway, "SN1", nil, "")
		w.register(w.meters, "M1", gw, "1")
		other := w.product("other", "{}")
		w.register(other, "SN-OTHER", nil, "")
		disabled := w.register(w.gateway, "SN-OFF", nil, "")
		w.store.Client(w.ctx).Device.UpdateOne(disabled).SetStatus(entdevice.StatusDisabled).ExecX(w.ctx)

		refused := func(line []byte, why string) {
			t.Helper()
			a, c := w.opening(line)
			require.False(t, a.OK)
			require.Equal(t, why, a.Error)
			require.NotZero(t, a.Time)
			require.Empty(t, a.Proof)
			_, err := c.Read(make([]byte, 1))
			require.ErrorIs(t, err, io.EOF, "closed")
		}
		now := time.Now()
		key := w.key(w.gateway, "SN1")
		open := func(product, serial string, k []byte, at time.Time) []byte {
			return sim.Opening(product, serial, k, at, nonce())
		}
		refused(open(w.gateway.Key, "SN1", make([]byte, 32), now), "unauthorized") // wrong key
		refused(open(w.gateway.Key, "SN2", w.key(w.gateway, "SN2"), now), "unauthorized")
		refused(open("no-such-product", "SN1", key, now), "unauthorized")
		// A device of another product, with that product's right key, and with
		// this product's name.
		refused(open(w.gateway.Key, "SN-OTHER", w.key(other, "SN-OTHER"), now), "unauthorized")
		refused(open(other.Key, "SN1", w.key(other, "SN1"), now), "unauthorized")
		refused(open(w.gateway.Key, "SN1", key, now.Add(-2*time.Minute)), "clock")
		refused(open(w.gateway.Key, "SN1", key, now.Add(2*time.Minute)), "clock")
		refused(open(w.gateway.Key, "SN-OFF", w.key(w.gateway, "SN-OFF"), now), "forbidden")
		refused(open(w.meters.Key, "M1", w.key(w.meters, "M1"), now), "forbidden") // behind a gateway
		refused([]byte("hello\n"), "bad_request")
		refused([]byte(`{"dtu":2}`+"\n"), "bad_request")
		refused(append(bytes.Repeat([]byte{'x'}, 600), '\n'), "bad_request")
		require.Equal(t, entdevice.StatusInactive, w.get(gw.ID).Status, "nothing activated it")

		line := open(w.gateway.Key, "SN1", key, now)
		a, c := w.opening(line)
		require.True(t, a.OK, a.Error)
		require.Equal(t, 1, a.HeartbeatS)
		require.Len(t, a.Proof, 64)
		w.eventually("activated and online", func() bool {
			d := w.get(gw.ID)
			return d.Status == entdevice.StatusActive && d.Online
		})
		refused(line, "replay")
		require.NoError(t, c.Close())
		w.eventually("offline", func() bool { return !w.get(gw.ID).Online })
		refused(line, "replay") // also after the connection has ended
	})
}

func TestSlowAndSilentClients(t *testing.T) {
	o := defaults()
	o.dtu.HelloTimeout = time.Second
	o.dtu.Heartbeat = time.Second
	w := newWorld(t, storetest.New(t), o)
	gw := w.register(w.gateway, "SN1", nil, "")

	// A byte now and then does not extend the time for the opening.
	c, err := net.Dial("tcp", w.address)
	require.NoError(t, err)
	defer c.Close()
	start := time.Now()
	go func() {
		for {
			if _, err := c.Write([]byte("{")); err != nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
	require.NoError(t, c.SetReadDeadline(time.Now().Add(wait)))
	_, _ = io.ReadAll(c)
	require.Less(t, time.Since(start), 3*time.Second)
	require.GreaterOrEqual(t, time.Since(start), 900*time.Millisecond)

	// A DTU that stops sending its keep-alive is dropped.
	a, silent := w.opening(sim.Opening(w.gateway.Key, "SN1", w.key(w.gateway, "SN1"), time.Now(), nonce()))
	require.True(t, a.OK)
	w.eventually("online", func() bool { return w.get(gw.ID).Online })
	start = time.Now()
	_, err = io.ReadAll(silent)
	require.NoError(t, err)
	require.Less(t, time.Since(start), 6*time.Second)
	require.GreaterOrEqual(t, time.Since(start), 2*time.Second)
}

func TestKeepAliveHoldsAnIdleGateway(t *testing.T) {
	o := defaults()
	o.idle = 2500 * time.Millisecond // nothing to poll: only keep-alives flow
	w := newWorld(t, storetest.New(t), o)
	gw := w.register(w.gateway, "SN1", nil, "")
	d := w.dtu("SN1")
	w.eventually("online", func() bool { return w.get(gw.ID).Online })
	time.Sleep(5 * time.Second)
	require.True(t, w.get(gw.ID).Online)
	require.Equal(t, 1, d.Sessions())
}

func TestSourceLimit(t *testing.T) {
	o := defaults()
	o.dtu.ConnectionsPerSource = 2
	w := newWorld(t, storetest.New(t), o)
	for range 2 {
		c, err := net.Dial("tcp", w.address)
		require.NoError(t, err)
		defer c.Close()
	}
	c, err := net.Dial("tcp", w.address)
	require.NoError(t, err)
	defer c.Close()
	require.NoError(t, c.SetReadDeadline(time.Now().Add(time.Second)))
	_, err = c.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF)
}

func TestPolling(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, defaults())
		gw := w.register(w.gateway, "SN1", nil, "")
		one := w.register(w.meters, "M1", gw, "1")
		two := w.register(w.meters, "M2", gw, "2")
		first, second := sim.DefaultMeter(1, 7), sim.DefaultMeter(2, 7)
		first.SetHolding(10, 500)
		w.dtu("SN1", first, second)

		w.eventually("both report", func() bool {
			_, _, a := w.report(0, "1", "voltage")
			_, _, b := w.report(0, "2", "temperature")
			return a && b
		})
		v, q, _ := w.report(0, "1", "voltage")
		require.Empty(t, q)
		volts, err := strconv.ParseFloat(v, 64)
		require.NoError(t, err)
		require.InDelta(t, 230, volts, 10)
		v, _, _ = w.report(0, "1", "setpoint")
		require.Equal(t, "50", v)
		v, _, _ = w.report(0, "1", "relay")
		require.Equal(t, "false", v)
		v, _, _ = w.report(0, "1", "energy")
		require.True(t, strings.HasPrefix(v, "100"), v)
		w.eventually("online and active", func() bool {
			d := w.get(one.ID)
			return d.Online && d.Status == entdevice.StatusActive && w.get(two.ID).Online
		})
		// Registers 0 to 5 and 10 are two requests: the gap is not bridged.
		var holding []string
		for _, r := range first.Requests()[:4] {
			holding = append(holding, strconv.Itoa(int(r.Function))+":"+strconv.Itoa(int(r.Address))+"+"+strconv.Itoa(int(r.Quantity)))
		}
		require.Equal(t, []string{"1:0+1", "3:0+6", "3:10+1", "4:0+1"}, holding)

		// One stops answering: reported, backed off, and the other keeps its pace.
		mark, asked := w.mark(), time.Now()
		second.SetSilent(true)
		w.eventually("reported silent", func() bool {
			online, ok := w.presence(mark, "2")
			_, q, _ := w.report(mark, "2", "voltage")
			return ok && !online && q == core.QualityBad
		})
		w.eventually("offline", func() bool { return !w.get(two.ID).Online })
		time.Sleep(3 * time.Second)
		reads := func(m *sim.Meter, since time.Time) (n int) {
			for _, r := range m.Requests() {
				if r.At.After(since) {
					n++
				}
			}
			return n
		}
		require.GreaterOrEqual(t, reads(first, asked), 4*4, "the other meter is still polled about every 500ms")
		quiet := time.Now()
		time.Sleep(3 * time.Second)
		require.LessOrEqual(t, reads(second, quiet), 4, "only probes, at most every 1.2s")
		require.True(t, w.get(one.ID).Online)

		mark = w.mark()
		second.SetSilent(false)
		w.eventually("answers again", func() bool {
			online, ok := w.presence(mark, "2")
			_, q, found := w.report(mark, "2", "temperature")
			return ok && online && found && q == ""
		})
		w.eventually("online again", func() bool { return w.get(two.ID).Online })

		// A spoiled checksum is repeated; a refusal makes the points bad.
		crc := w.counter("aiiot_dtu_crc_errors_total")
		first.CorruptNext(1)
		w.eventually("counted", func() bool { return w.counter("aiiot_dtu_crc_errors_total") == crc+1 })
		mark = w.mark()
		first.ExceptionNext(1, 2)
		w.eventually("bad", func() bool {
			for _, m := range w.messages(mark) {
				if r, ok := m.(core.PropertyReport); ok && r.Sub == "1" && len(r.Quality) > 0 {
					return true
				}
			}
			return false
		})
		require.Equal(t, 1.0, w.counter("aiiot_dtu_exceptions_total"))
		online, ok := w.presence(mark, "1")
		require.False(t, ok && !online, "a meter that refuses does answer")

		// A reply later than the timeout is dropped, not taken for the next.
		drained := w.counter("aiiot_dtu_drained_bytes_total")
		first.DelayNext(350 * time.Millisecond)
		w.eventually("drained", func() bool { return w.counter("aiiot_dtu_drained_bytes_total") > drained })

		// A meter added while the gateway is connected.
		mark = w.mark()
		w.register(w.meters, "M3", gw, "3")
		w.eventually("no answer from an empty address", func() bool {
			online, ok := w.presence(mark, "3")
			return ok && !online
		})
	})
}

func TestCycleOverrun(t *testing.T) {
	w := newWorld(t, storetest.New(t), defaults())
	gw := w.register(w.gateway, "SN1", nil, "")
	w.register(w.meters, "M1", gw, "1")
	m := sim.DefaultMeter(1, 1)
	w.dtu("SN1", m)
	w.eventually("polled", func() bool { return len(m.Requests()) > 4 })
	for range 20 {
		m.DelayNext(250 * time.Millisecond)
		time.Sleep(100 * time.Millisecond)
	}
	w.eventually("counted", func() bool { return w.counter("aiiot_dtu_cycle_overruns_total") > 0 })
}

func TestWrites(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, defaults())
		gw := w.register(w.gateway, "SN1", nil, "")
		one := w.register(w.meters, "M1", gw, "1")
		m := sim.DefaultMeter(1, 3)
		w.dtu("SN1", m)
		w.eventually("polled", func() bool { return w.get(one.ID).Online })

		set := func(values map[string]string) core.ServiceReply {
			t.Helper()
			in := core.PropertySet{Values: map[string]json.RawMessage{}}
			for k, v := range values {
				in.Values[k] = json.RawMessage(v)
			}
			ctx, cancel := context.WithTimeout(w.ctx, wait)
			defer cancel()
			reply, err := w.client.SetProperties(ctx, one.ID, in)
			require.NoError(t, err)
			return reply
		}
		writes := func() (n int) {
			for _, r := range m.Requests() {
				if r.Function >= 5 {
					n++
				}
			}
			return n
		}

		mark := w.mark()
		reply := set(map[string]string{"setpoint": "23.5", "relay": "true"})
		require.Nil(t, reply.Error)
		require.JSONEq(t, `{"values":{"setpoint":23.5,"relay":true}}`, string(reply.Result))
		require.Equal(t, uint16(235), m.Holding(10))
		require.True(t, m.Coil(0))
		w.eventually("the read-back is reported", func() bool {
			v, _, _ := w.report(mark, "1", "setpoint")
			return v == "23.5"
		})

		// A bit of a register leaves the others.
		require.Nil(t, set(map[string]string{"flag": "true"}).Error)
		require.Equal(t, uint16(0x8000|235), m.Holding(10))
		require.Nil(t, set(map[string]string{"flag": "false"}).Error)
		require.Equal(t, uint16(235), m.Holding(10))

		before := writes()
		for values, code := range map[*map[string]string]string{
			{"nothing": "1"}:                  "unknown_property",
			{"voltage": "230"}:                "read_only",
			{"setpoint": "101"}:               "out_of_range",
			{"setpoint": "-1"}:                "out_of_range",
			{"setpoint": "1.05"}:              "invalid_value",
			{"setpoint": `"warm"`}:            "invalid_value",
			{"relay": "2"}:                    "invalid_value",
			{"setpoint": "1", "voltage": "1"}: "read_only", // all or nothing
		} {
			reply := set(*values)
			require.NotNil(t, reply.Error, "%v", values)
			require.Equal(t, code, reply.Error.Code, "%v", values)
		}
		require.Equal(t, before, writes(), "nothing reached the bus")

		m.IgnoreWrites(true)
		reply = set(map[string]string{"setpoint": "10"})
		require.NotNil(t, reply.Error)
		require.Equal(t, "mismatch", reply.Error.Code)
		require.Contains(t, reply.Error.Message, "read back 23.5")
		reply = set(map[string]string{"relay": "false"})
		require.Equal(t, "mismatch", reply.Error.Code)
		m.IgnoreWrites(false)

		// A register the meter does not have.
		reply = set(map[string]string{"unmapped": "1"})
		require.NotNil(t, reply.Error)
		require.Equal(t, "exception", reply.Error.Code)

		// A lost acknowledgement: the read-back tells, and nothing is sent twice.
		before = writes()
		m.CorruptNext(1)
		reply = set(map[string]string{"setpoint": "11"})
		require.Nil(t, reply.Error)
		require.Equal(t, uint16(110), m.Holding(10))
		require.LessOrEqual(t, writes(), before+1)

		m.SetSilent(true)
		reply = set(map[string]string{"setpoint": "12"})
		require.NotNil(t, reply.Error)
		require.Equal(t, "no_answer", reply.Error.Code)
	})
}

func TestReconnect(t *testing.T) {
	w := newWorld(t, storetest.New(t), defaults())
	gw := w.register(w.gateway, "SN1", nil, "")
	one := w.register(w.meters, "M1", gw, "1")
	m := sim.DefaultMeter(1, 3)
	d := w.dtu("SN1", m)
	w.eventually("polled", func() bool { return w.get(one.ID).Online })
	d.Drop()
	w.eventually("offline", func() bool { return !w.get(gw.ID).Online && !w.get(one.ID).Online })
	d.Resume()
	w.eventually("back", func() bool { return w.get(gw.ID).Online && w.get(one.ID).Online })
	require.Equal(t, 2, d.Sessions())
}
