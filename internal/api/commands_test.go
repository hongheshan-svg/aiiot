package api_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/auditlog"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func TestCommands(t *testing.T) {
	parallel(t)
	storetest.Each(t, commandScenario)
}

func commandScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	n := w.node()
	_, d := w.thing("thing")
	send := func(a admin, path string, in body, header ...string) body {
		t.Helper()
		r := expect(t, a.do("POST", path, in, append([]string{"Idempotency-Key", "key-" + uuid.NewString()}, header...)...), 200, "")
		return r.JSON
	}
	write := "/devices/" + d + "/properties"

	// Offline: it waits.
	out := send(w.ops, write, body{"values": body{"limit": 7}})
	require.Equal(t, "queued", out["outcome"])
	require.Equal(t, "admin:ops", out["created_by"])
	require.Nil(t, out["sent_at"])
	queued := out["id"].(string)
	waiting := entries(w.get("/devices/" + d + "/commands?waiting=true"))
	require.Equal(t, []any{queued}, field(waiting, "id"))
	expect(t, w.ops.do("DELETE", "/devices/"+d+"/commands/"+queued, nil), 204, "")
	expect(t, w.ops.do("DELETE", "/devices/"+d+"/commands/"+queued, nil), 409, "command.not_cancellable")
	expect(t, w.ops.do("DELETE", "/devices/"+d+"/commands/"+uuid.NewString(), nil), 404, "command.not_found")
	require.Empty(t, entries(w.get("/devices/"+d+"/commands?waiting=true")))
	require.Equal(t, []any{"cancelled"}, field(entries(w.get("/devices/"+d+"/commands")), "outcome"))

	// Checks against the thing model; nothing is sent.
	for name, c := range map[string]struct {
		value any
		code  string
	}{
		"volts":   {1, "read_only"},
		"nothing": {1, "unknown"},
		"limit":   {101, "out_of_range"},
		"relay":   {"yes", "invalid_format"},
		"mode":    {"off", "not_allowed"},
		"label":   {nil, "invalid_format"},
	} {
		r := expect(t, w.ops.do("POST", write, body{"values": body{name: c.value}}, "Idempotency-Key", "bad-"+name+"-000"), 422, "request.validation_failed")
		require.Equal(t, c.code, refusedFields(r)["values."+name], "%s", r.Raw)
	}
	r := expect(t, w.ops.do("POST", write, body{"values": body{"limit": 1.5}}, "Idempotency-Key", "bad-fraction"), 422, "request.validation_failed")
	require.Equal(t, "invalid_format", refusedFields(r)["values.limit"])
	r = expect(t, w.ops.do("POST", write, body{"values": body{"limit": 1}}), 422, "request.validation_failed")
	require.Equal(t, "required", refusedFields(r)["Idempotency-Key"])
	reboot := "/devices/" + d + "/services/reboot"
	r = expect(t, w.ops.do("POST", reboot, body{"arguments": body{"delay": -1}}, "Idempotency-Key", "bad-delay-0"), 422, "request.validation_failed")
	require.Contains(t, refusedFields(r), "arguments")
	expect(t, w.ops.do("POST", "/devices/"+d+"/services/nothing", body{}, "Idempotency-Key", "no-service-0"), 404, "device.service_not_found")
	require.Len(t, entries(w.get("/devices/"+d+"/commands")), 1)

	// A device that answers each way.
	answers := make(chan *core.ServiceReply, 16)
	received := make(chan core.Message, 16)
	n.connect(d, func(m core.Message) *core.ServiceReply {
		switch m.(type) {
		case core.PropertySet, core.ServiceCall:
			received <- m
			return <-answers
		}
		return nil
	})
	failure := func(code, message string) *core.ServiceReply {
		return &core.ServiceReply{Error: &core.ServiceError{Code: code, Message: message}}
	}
	for _, c := range []struct {
		reply         *core.ServiceReply
		outcome, code string
	}{
		{&core.ServiceReply{Result: json.RawMessage(`{"values":{"limit":8}}`)}, "applied", ""},
		{failure("mismatch", "read back 9"), "mismatch", "mismatch"},
		{failure("exception", "illegal data address"), "refused", "exception"},
		// A code that this server has never heard of passes through.
		{failure("insecure_link", "control needs an encrypted link"), "refused", "insecure_link"},
		{failure("no_answer", "it may or may not have been carried out"), "unknown", "no_answer"},
	} {
		answers <- c.reply
		out := send(w.boss, write, body{"values": body{"limit": 8, "relay": true, "mode": "auto", "label": "a"}})
		require.Equal(t, c.outcome, out["outcome"], "%v", out)
		if c.code != "" {
			require.Equal(t, c.code, out["error_code"], "%v", out)
		}
		<-received
	}

	// No answer in time: unknown, and it is not sent again.
	out = send(w.ops, reboot, body{"arguments": body{"delay": 3}, "wait_seconds": 0})
	require.Contains(t, []any{"unknown", "queued"}, out["outcome"])
	m := <-received
	require.Equal(t, "reboot", m.(core.ServiceCall).Service)
	require.Equal(t, []any{out["id"]}, field(entries(w.get("/devices/"+d+"/commands?waiting=true")), "id"))
	expect(t, w.ops.do("DELETE", "/devices/"+d+"/commands/"+out["id"].(string), nil), 409, "command.not_cancellable")
	answers <- &core.ServiceReply{}

	// The same request again acts once.
	answers <- &core.ServiceReply{}
	header := []string{"Idempotency-Key", "once-only-1"}
	first := expect(t, w.ops.do("POST", write, body{"values": body{"limit": 2}}, header...), 200, "")
	<-received
	again := expect(t, w.ops.do("POST", write, body{"values": body{"limit": 2}}, header...), 200, "")
	require.Equal(t, first.String("id"), again.String("id"))
	expect(t, w.ops.do("POST", write, body{"values": body{"limit": 3}}, header...), 409, "request.idempotency_conflict")
	require.Empty(t, received)
	// The key belongs to one device.
	_, second := w.thing("second")
	out = expect(t, w.ops.do("POST", "/devices/"+second+"/properties", body{"values": body{"limit": 2}}, header...), 200, "").JSON
	require.Equal(t, "queued", out["outcome"])
	require.NotEqual(t, first.String("id"), out["id"])

	// A command that nobody takes in time.
	out = send(w.ops, "/devices/"+second+"/properties", body{"values": body{"limit": 2}, "ttl_seconds": 1})
	require.Equal(t, "queued", out["outcome"])
	require.Eventually(t, func() bool {
		return entries(w.get("/devices/" + second + "/commands"))[0]["outcome"] == "expired"
	}, 5*time.Second, 100*time.Millisecond)

	// Disabled devices get nothing.
	expect(t, w.ops.do("PATCH", "/devices/"+second, body{"status": "disabled"}), 200, "")
	expect(t, w.ops.do("POST", "/devices/"+second+"/properties", body{"values": body{"limit": 2}}, "Idempotency-Key", "disabled-01"), 409, "device.disabled")

	// Who may, and what is recorded.
	expect(t, w.eye.do("POST", write, body{"values": body{"limit": 1}}, "Idempotency-Key", "viewer-key-1"), 403, "admin.permission_denied")
	expect(t, w.eye.do("POST", reboot, body{}, "Idempotency-Key", "viewer-key-2"), 403, "admin.permission_denied")
	expect(t, w.eye.do("DELETE", "/devices/"+d+"/commands/"+queued, nil), 403, "admin.permission_denied")
	expect(t, w.eye.do("GET", "/devices/"+d+"/commands", nil), 200, "")
	expect(t, w.stranger.do("POST", write, body{"values": body{"limit": 1}}, "Idempotency-Key", "stranger-01"), 404, "device.not_found")
	expect(t, w.stranger.do("POST", reboot, body{}, "Idempotency-Key", "stranger-02"), 404, "device.not_found")
	expect(t, w.stranger.do("GET", "/devices/"+d+"/commands", nil), 404, "device.not_found")
	expect(t, w.stranger.do("DELETE", "/devices/"+d+"/commands/"+queued, nil), 404, "device.not_found")

	entry := s.Client(w.f.ctx).AuditLog.Query().Where(auditlog.Action("device.write"), auditlog.TargetID(d)).
		Order(auditlog.ByID()).FirstX(w.f.ctx)
	require.Equal(t, map[string]any{"limit": float64(7)}, entry.Detail["values"])
}

// A meter behind a gateway is written through the gateway's connection.
func TestCommandsBehindAGateway(t *testing.T) {
	parallel(t)
	w := newConsole(t, storetest.New(t))
	n := w.node()
	_, gateway := w.thing("gateway")
	_, meter := w.thing("meter")
	expect(t, w.ops.do("PUT", "/devices/"+meter+"/parent", body{"parent_id": gateway, "address": "3"}), 200, "")
	subs := make(chan string, 1)
	n.connect(gateway, func(m core.Message) *core.ServiceReply {
		if set, ok := m.(core.PropertySet); ok {
			subs <- set.Sub
			return &core.ServiceReply{}
		}
		return nil
	})
	out := expect(t, w.ops.do("POST", "/devices/"+meter+"/properties", body{"values": body{"relay": true}},
		"Idempotency-Key", "behind-gateway"), 200, "")
	require.Equal(t, "applied", out.String("outcome"), "%s", out.Raw)
	require.Equal(t, "3", <-subs)
}
