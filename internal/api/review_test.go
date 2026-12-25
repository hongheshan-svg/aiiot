package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/auditlog"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// A subtree that is moved counts with all its levels against the depth.
func TestGroupDepthOfAMovedSubtree(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newConsole(t, s)
		chain := func(n int) []string {
			t.Helper()
			var out []string
			for range n {
				in := body{"name": "g"}
				if len(out) > 0 {
					in["parent_id"] = out[len(out)-1]
				}
				out = append(out, expect(t, w.boss.do("POST", "/groups", in), 201, "").String("id"))
			}
			return out
		}
		above, moved := chain(20), chain(13)
		expect(t, w.boss.do("PATCH", "/groups/"+moved[0], body{"parent_id": above[19]}), 409, "group.too_deep")
		w.get("/groups/" + moved[12])
		expect(t, w.boss.do("PATCH", "/groups/"+moved[0], body{"parent_id": above[18]}), 200, "")
		w.get("/groups/" + moved[12])

		// What is deeper than allowed, however it got there, can still be read.
		c := s.Client(w.f.ctx)
		deep := c.DeviceGroup.Create().SetName("d").SaveX(w.f.ctx)
		for range 40 {
			deep = c.DeviceGroup.Create().SetName("d").SetParentID(deep.ID).SaveX(w.f.ctx)
		}
		require.Len(t, w.get("/groups/" + deep.ID.String()).JSON["path"], 40)
	})
}

// What a device sends never breaks an answer: of a name that is there twice,
// the last counts.
func TestDuplicateNamesFromDevices(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newConsole(t, s)
		n := w.node()
		product, d := w.thing("thing")
		expect(t, w.boss.do("PATCH", "/products/"+product, body{"presentation": body{"extra": body{"list": true}}}), 200, "")
		w.report(d, time.Now(), `{"extra":{"a":1,"a":2}}`)
		n.connect(d, func(m core.Message) *core.ServiceReply {
			if _, ok := m.(core.PropertySet); ok {
				return &core.ServiceReply{Result: json.RawMessage(`{"a":1,"a":{"b":1,"b":3}}`)}
			}
			return nil
		})
		header := []string{"Idempotency-Key", "duplicates-1"}
		for range 2 {
			r := expect(t, w.ops.do("POST", "/devices/"+d+"/properties", body{"values": body{"limit": 1}}, header...), 200, "")
			require.Equal(t, "applied", r.String("outcome"))
			require.Equal(t, map[string]any{"a": map[string]any{"b": float64(3)}}, r.Object("result"))
		}
		require.Len(t, entries(w.get("/devices/"+d+"/commands")), 1)
		last := map[string]any{"a": float64(2)}
		require.Equal(t, last, entries(w.get("/devices/" + d + "/data"))[0]["value"])
		require.Equal(t, last, entries(w.get("/devices"))[0]["values"].([]any)[0].(map[string]any)["value"])
	})
}

// Names are counted in characters, the same by the API and the domain.
func TestNameLimits(t *testing.T) {
	parallel(t)
	w := newConsole(t, storetest.New(t))
	long, longer := strings.Repeat("表", 100), strings.Repeat("表", 101)
	product := w.product(body{"name": long, "category": "modbus_meter"})
	d := w.register(body{"product_id": product, "device_key": "a", "name": long})
	group := expect(t, w.boss.do("POST", "/groups", body{"name": long, "kind": long}), 201, "").String("id")
	expect(t, w.boss.do("PATCH", "/devices/"+d, body{"name": long}), 200, "")
	for _, q := range []struct {
		method, path string
		in           body
	}{
		{"POST", "/products", body{"name": longer, "category": "modbus_meter"}},
		{"POST", "/devices", body{"product_id": product, "device_key": "b", "name": longer}},
		{"PATCH", "/devices/" + d, body{"name": longer}},
		{"PATCH", "/groups/" + group, body{"name": longer}},
	} {
		r := expect(t, w.boss.do(q.method, q.path, q.in), 422, "request.validation_failed")
		require.Equal(t, "too_long", refusedFields(r)["name"], "%s", r.Raw)
	}
	r := expect(t, w.boss.do("PATCH", "/devices/"+d, body{"name": " x "}), 422, "request.validation_failed")
	require.Equal(t, "invalid_format", refusedFields(r)["name"])
}

// An alarm that is raised while its rule is deleted makes the deletion start
// over, as a whole.
func TestDeleteRuleRepeats(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newConsole(t, s)
		product := w.product(body{"name": "M", "category": "modbus_meter", "thing_model": json.RawMessage(meterModel)})
		rule := expect(t, w.boss.do("POST", "/alarm-rules", body{"product_id": product, "property": "volts",
			"comparison": ">", "threshold": 1}), 201, "").String("id")
		failed := false
		s.Client(w.f.ctx).AlarmRule.Use(func(next ent.Mutator) ent.Mutator {
			return ent.MutateFunc(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
				if m.Op().Is(ent.OpDeleteOne|ent.OpDelete) && !failed {
					failed = true
					// As both databases report it.
					return nil, errors.New("FOREIGN KEY constraint failed")
				}
				return next.Mutate(ctx, m)
			})
		})
		expect(t, w.boss.do("DELETE", "/alarm-rules/"+rule, nil), 204, "")
		require.True(t, failed)
		require.Equal(t, 1, s.Client(w.f.ctx).AuditLog.Query().Where(auditlog.Action("alarm_rule.delete")).CountX(w.f.ctx))
	})
}

func TestOversizedProductConfiguration(t *testing.T) {
	parallel(t)
	w := newConsole(t, storetest.New(t))
	large := body{"x": strings.Repeat("a", 300<<10)}
	id := w.product(body{"name": "M", "category": "modbus_meter"})
	for _, q := range []struct {
		method, path string
		in           body
	}{
		{"POST", "/products", body{"name": "L", "category": "modbus_meter", "protocol_config": large}},
		{"PATCH", "/products/" + id, body{"protocol_config": large}},
	} {
		r := expect(t, w.boss.do(q.method, q.path, q.in), 422, "request.validation_failed")
		require.Equal(t, "too_long", refusedFields(r)["protocol_config"])
	}
	r := expect(t, w.boss.do("PATCH", "/products/"+id, body{"thing_model": body{"events": []any{
		body{"id": "e", "name": large["x"]}}}}), 422, "request.validation_failed")
	require.Equal(t, "too_long", refusedFields(r)["thing_model"])
}

// Changes of the same thing at the same time are answered as one after the
// other.
func TestConcurrentChanges(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newConsole(t, s)
		at := func(n int, do func(int) int) []int {
			out := make([]int, n)
			var wg sync.WaitGroup
			for i := range n {
				wg.Go(func() { out[i] = do(i) })
			}
			wg.Wait()
			return out
		}
		meter := w.product(body{"name": "M", "category": "modbus_meter"})
		for round := range 3 {
			key := uuid.NewString()
			got := at(6, func(int) int {
				return w.boss.do("POST", "/devices", body{"product_id": meter, "device_key": key}).Status
			})
			require.ElementsMatch(t, []int{201, 409, 409, 409, 409, 409}, got, "round %d", round)
			got = at(6, func(int) int {
				return w.boss.do("POST", "/products", body{"name": "D", "category": "modbus_meter", "is_default": true}).Status
			})
			require.Equal(t, []int{201, 201, 201, 201, 201, 201}, got, "round %d", round)
			require.Equal(t, 1, s.Client(w.f.ctx).Product.Query().Where(entproduct.IsDefault(true)).CountX(w.f.ctx))
		}
		// One changes the model, one the configuration that refers to it: each
		// is fine alone, together they are not.
		model := body{"properties": []any{body{"id": "volts", "type": "float", "access": "r"}}}
		table := body{"points": []any{body{"id": "volts", "function": 3, "address": 0, "type": "uint16"}}}
		for round := range 8 {
			id := w.product(body{"name": "P", "category": "modbus_meter", "thing_model": model})
			changes := []body{{"thing_model": body{}}, {"protocol_config": table}}
			got := at(2, func(i int) int { return w.boss.do("PATCH", "/products/"+id, changes[i]).Status })
			require.ElementsMatch(t, []int{200, 422}, got, "round %d", round)
		}
	})
}

// The values of the arguments of a call may be secrets: they reach the device
// and nothing that can be read.
func TestServiceArgumentsAreNotRecorded(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newConsole(t, s)
		n := w.node()
		product, d := w.thing("thing")
		s.Client(w.f.ctx).Product.UpdateOneID(uuid.MustParse(product)).SetThingModel(json.RawMessage(
			`{"services":[{"id":"join","input_schema":{"type":"object"}}]}`)).ExecX(w.f.ctx)
		const secret = "the-wifi-passphrase"
		w.e.Secret(secret)
		received := make(chan string, 1)
		n.connect(d, func(m core.Message) *core.ServiceReply {
			if call, ok := m.(core.ServiceCall); ok {
				received <- string(call.Arguments)
				return &core.ServiceReply{}
			}
			return nil
		})
		join := "/devices/" + d + "/services/join"
		in := body{"arguments": body{"ssid": "plant", "password": secret}}
		r := expect(t, w.ops.do("POST", join, in, "Idempotency-Key", "join-call-1"), 200, "")
		require.Contains(t, <-received, secret)
		hidden := map[string]any{"ssid": "[redacted]", "password": "[redacted]"}
		require.Equal(t, hidden, r.Object("arguments"))
		history := expect(t, w.eye.do("GET", "/devices/"+d+"/commands", nil), 200, "")
		require.Equal(t, hidden, entries(history)[0]["arguments"])
		require.NotContains(t, string(history.Raw), secret)

		logged := func(action string) []*ent.AuditLog {
			return s.Client(w.f.ctx).AuditLog.Query().Where(auditlog.Action(action)).Order(auditlog.ByID()).AllX(w.f.ctx)
		}
		call, queued := logged("device.call")[0], logged("device.call.queued")[0]
		require.Equal(t, []any{"password", "ssid"}, call.Detail["arguments"])
		require.Equal(t, r.String("id"), queued.Detail["command_id"])
		require.Equal(t, call.Detail["attempt"], queued.Detail["attempt"])
		require.Equal(t, auditlog.OutcomeSuccess, queued.Outcome)

		// A command that could not be stored is recorded as such.
		s.Client(w.f.ctx).PendingCommand.Use(func(next ent.Mutator) ent.Mutator {
			return ent.MutateFunc(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
				if m.Op().Is(ent.OpCreate) {
					return nil, errors.New("no room")
				}
				return next.Mutate(ctx, m)
			})
		})
		expect(t, w.ops.do("POST", join, in, "Idempotency-Key", "join-call-2"), 500, "server.internal")
		failure := logged("device.call.queued")[1]
		require.Equal(t, auditlog.OutcomeFailure, failure.Outcome)
		require.Nil(t, failure.Detail["command_id"])
	})
}

// A stored thing model can always be validated against.
func TestInputSchemasOfAProduct(t *testing.T) {
	parallel(t)
	w := newConsole(t, storetest.New(t))
	model := func(schema body) body {
		return body{"services": []any{body{"id": "s", "input_schema": schema}}}
	}
	good := model(body{"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$defs": body{"n": body{"type": "integer"}}, "properties": body{"n": body{"$ref": "#/$defs/n"}}})
	id := w.product(body{"name": "M", "category": "modbus_meter", "thing_model": good})
	for _, schema := range []body{
		{"$ref": "https://example.com/schema.json"},
		{"$ref": "file:///etc/hosts"},
		{"$schema": "https://example.com/my-dialect"},
		{"type": "nothing"},
	} {
		for _, r := range []struct {
			method, path string
			in           body
		}{
			{"POST", "/products", body{"name": "B", "category": "modbus_meter", "thing_model": model(schema)}},
			{"PATCH", "/products/" + id, body{"thing_model": model(schema)}},
		} {
			got := expect(t, w.boss.do(r.method, r.path, r.in), 422, "request.validation_failed")
			require.Equal(t, "invalid_format", refusedFields(got)["thing_model"], "%v %s", schema, got.Raw)
		}
	}

	// A model stored before this check takes no call that cannot be checked.
	product, d := w.thing("old")
	w.e.Store.Client(w.f.ctx).Product.UpdateOneID(uuid.MustParse(product)).SetThingModel(json.RawMessage(
		`{"services":[{"id":"remote","input_schema":{"$ref":"file:///etc/hosts"}}]}`)).ExecX(w.f.ctx)
	r := expect(t, w.boss.do("POST", "/devices/"+d+"/services/remote", body{}, "Idempotency-Key", "remote-ref-1"),
		422, "request.validation_failed")
	require.Contains(t, refusedFields(r), "arguments")
}
