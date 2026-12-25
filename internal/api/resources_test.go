package api_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/auditlog"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

func TestCatalog(t *testing.T) {
	parallel(t)
	w := newConsole(t, storetest.New(t))
	r := expect(t, w.eye.do("GET", "/catalog", nil, "Accept-Language", "en"), 200, "")
	var out struct {
		Categories []struct{ Key, Name, Protocol string }
		Protocols  []struct {
			Key              string
			ChecksThingModel bool `json:"checks_thing_model"`
		}
		Capabilities []struct{ Key string }
	}
	require.NoError(t, json.Unmarshal(r.Raw, &out))
	kinds := map[string]string{}
	for _, c := range out.Categories {
		kinds[c.Key] = c.Protocol
	}
	require.Equal(t, "dtu", kinds["modbus_meter"])
	require.Contains(t, kinds, "generic")
	var protocols []string
	for _, p := range out.Protocols {
		protocols = append(protocols, p.Key)
		require.Equal(t, p.Key == "dtu", p.ChecksThingModel, p.Key)
	}
	require.Equal(t, []string{"dtu", "xiaozhi"}, protocols)
}

func TestProducts(t *testing.T) {
	parallel(t)
	storetest.Each(t, productScenario)
}

func productScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	model := json.RawMessage(meterModel)
	made := expect(t, w.ops.do("POST", "/products", body{"name": "Meter", "category": "modbus_meter",
		"thing_model": model, "presentation": body{"volts": body{"list": true, "widget": "gauge"}}}), 201, "")
	id := made.String("id")
	require.Equal(t, "dtu", made.String("protocol"))
	require.Equal(t, "preregistered", made.String("provisioning"))
	require.Equal(t, []any{"telemetry"}, made.JSON["capabilities"])

	refused := func(field, code string, in body) {
		t.Helper()
		r := expect(t, w.boss.do("POST", "/products", in), 422, "request.validation_failed")
		require.Equal(t, code, refusedFields(r)[field], "%s", r.Raw)
	}
	base := func(more body) body {
		out := body{"name": "Bad", "category": "modbus_meter", "thing_model": model}
		for k, v := range more {
			out[k] = v
		}
		return out
	}
	refused("category", "not_allowed", base(body{"category": "nothing"}))
	refused("protocol", "required", body{"name": "Bad", "category": "generic"})
	refused("protocol", "not_allowed", base(body{"protocol": "carrier-pigeon"}))
	refused("capabilities", "not_allowed", base(body{"capabilities": []string{"flight"}}))
	refused("key", "invalid_format", base(body{"key": "a b"}))
	refused("thing_model", "invalid_format", base(body{"thing_model": body{"properties": []any{body{"id": "x", "type": "float", "access": "r", "mn": 1}}}}))
	// The adapter's own checks: the configuration, and it against the model.
	refused("protocol_config", "not_allowed", base(body{"protocol_config": body{"no_such": true}}))
	refused("protocol_config", "not_allowed", base(body{"protocol_config": body{"points": []any{
		body{"id": "missing", "function": 3, "address": 0, "type": "uint16"}}}}))
	refused("presentation.nothing", "unknown", base(body{"presentation": body{"nothing": body{}}}))
	refused("presentation.label.widget", "not_allowed", base(body{"presentation": body{"label": body{"widget": "gauge"}}}))

	expect(t, w.boss.do("POST", "/products", base(body{"key": "taken"})), 201, "")
	expect(t, w.boss.do("POST", "/products", base(body{"key": "taken"})), 409, "product.key_taken")
	expect(t, w.stranger.do("POST", "/products", base(body{"key": "taken"})), 409, "product.key_taken")

	// A new model drops the settings that no longer fit, and the table must
	// keep matching it.
	expect(t, w.boss.do("PATCH", "/products/"+id, body{"protocol_config": body{"points": []any{
		body{"id": "volts", "function": 3, "address": 0, "type": "uint16"}}}}), 200, "")
	r := expect(t, w.boss.do("PATCH", "/products/"+id, body{"thing_model": body{}}), 422, "request.validation_failed")
	require.Contains(t, string(r.Raw), "volts")
	r = expect(t, w.boss.do("PATCH", "/products/"+id, body{"thing_model": body{}, "protocol_config": body{},
		"name": "Renamed", "status": "disabled", "is_default": true}), 200, "")
	require.Equal(t, map[string]any{}, r.Object("presentation"))
	require.Equal(t, "disabled", r.String("status"))

	list := w.get("/products?status=disabled&q=NAM&category=modbus_meter")
	require.Equal(t, []any{"Renamed"}, field(entries(list), "name"))
	page := w.get("/products?limit=1")
	require.Len(t, entries(page), 1)
	next := w.get("/products?limit=1&cursor=" + page.String("next_cursor"))
	require.NotEqual(t, entries(page)[0]["id"], entries(next)[0]["id"])
	expect(t, w.boss.do("GET", "/products?limit=1&status=active&cursor="+page.String("next_cursor"), nil), 422, "request.validation_failed")

	// Other tenants see nothing of it.
	expect(t, w.stranger.do("GET", "/products/"+id, nil), 404, "product.not_found")
	expect(t, w.stranger.do("PATCH", "/products/"+id, body{"name": "Mine"}), 404, "product.not_found")
	require.Empty(t, entries(expect(t, w.stranger.do("GET", "/products", nil), 200, "")))
	expect(t, w.eye.do("POST", "/products", base(nil)), 403, "admin.permission_denied")
	expect(t, w.eye.do("PATCH", "/products/"+id, body{"name": "x"}), 403, "admin.permission_denied")
	expect(t, w.eye.do("GET", "/products/"+id, nil), 200, "")

	n := s.Client(w.f.ctx).AuditLog.Query().Where(auditlog.ActionIn("product.create", "product.update")).CountX(w.f.ctx)
	require.Equal(t, 4, n)
}

func TestDevicesAndGroups(t *testing.T) {
	parallel(t)
	storetest.Each(t, deviceScenario)
}

func deviceScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	gateway := w.product(body{"name": "Gateway", "category": "industrial_gateway", "key": "gw"})
	meter := w.product(body{"name": "Meter", "category": "modbus_meter", "thing_model": json.RawMessage(meterModel),
		"presentation": body{"volts": body{"list": true}, "limit": body{"key": true}}})
	toy := w.product(body{"name": "Toy", "category": "ai_toy", "protocol": "xiaozhi", "capabilities": []string{}})

	site := expect(t, w.ops.do("POST", "/groups", body{"name": "Site", "kind": "site"}), 201, "").String("id")
	room := expect(t, w.ops.do("POST", "/groups", body{"name": "Room", "parent_id": site}), 201, "").String("id")

	g := w.register(body{"product_id": gateway, "device_key": "GW-1", "name": "North gateway", "group_id": room, "serial_number": "SN-100"})
	m1 := w.register(body{"product_id": meter, "device_key": "M-1", "name": "Meter b", "parent_id": g, "address": "1"})
	m2 := w.register(body{"product_id": meter, "device_key": "M-2", "name": "Meter a", "parent_id": g, "address": "2"})

	expect(t, w.boss.do("POST", "/devices", body{"product_id": meter, "device_key": "M-1"}), 409, "device.already_exists")
	expect(t, w.boss.do("POST", "/devices", body{"product_id": meter, "device_key": "M-3", "parent_id": g, "address": "1"}), 409, "device.address_taken")
	expect(t, w.boss.do("POST", "/devices", body{"product_id": meter, "device_key": "M-3", "parent_id": m1, "address": "3"}), 409, "device.nested_parent")
	expect(t, w.boss.do("POST", "/devices", body{"product_id": toy, "device_key": "T-1"}), 409, "product.not_preregistered")
	for field, in := range map[string]body{
		"product_id": {"product_id": uuid.NewString(), "device_key": "x"},
		"group_id":   {"product_id": meter, "device_key": "x", "group_id": uuid.NewString()},
		"parent_id":  {"product_id": meter, "device_key": "x", "parent_id": uuid.NewString(), "address": "9"},
		"address":    {"product_id": meter, "device_key": "x", "parent_id": g},
	} {
		r := expect(t, w.boss.do("POST", "/devices", in), 422, "request.validation_failed")
		require.Contains(t, refusedFields(r), field, "%s", r.Raw)
	}

	w.report(m1, time.Now().Add(-time.Minute), `{"volts":230.5,"limit":5,"label":"x"}`)
	p := uuid.MustParse(meter)
	_, err := telemetry.CreateRule(w.f.ctx, s, telemetry.Rule{ProductID: p, Property: "volts", Comparison: ">", Threshold: 100, Severity: "critical"})
	require.NoError(t, err)
	w.report(m1, time.Now(), `{"volts":231}`)

	one := w.get("/devices/" + g)
	require.EqualValues(t, 2, one.JSON["child_count"])
	r := w.get("/devices/" + m1)
	require.Equal(t, "North gateway", r.Object("parent")["name"])
	require.EqualValues(t, 1, r.JSON["active_alarms"])
	require.Equal(t, "critical", r.String("alarm_severity"))
	require.Len(t, r.JSON["values"], 2)

	names := func(query string) []any {
		t.Helper()
		return field(entries(w.get("/devices?"+query)), "name")
	}
	require.Equal(t, []any{"Meter b", "Meter a"}, names("parent_id="+g+"&sort=address"))
	require.Equal(t, []any{"Meter a", "Meter b"}, names("behind_gateway=true&sort=name"))
	require.Equal(t, []any{"North gateway", "Meter b", "Meter a"}, names("sort=name&order=desc"))
	require.Equal(t, []any{"North gateway"}, names("category=industrial_gateway"))
	require.Len(t, names("category=industrial_gateway,modbus_meter&status=inactive&online=false"), 3)
	require.Equal(t, []any{"North gateway"}, names("q=sn-1"))
	require.Equal(t, []any{"North gateway"}, names("group_id="+room))
	require.Len(t, names("product_id="+meter), 2)
	require.Len(t, names("sort=last_seen&order=desc"), 3)

	first := w.get("/devices?sort=name&limit=2")
	require.EqualValues(t, 3, first.JSON["total"])
	require.Equal(t, []any{"Meter a", "Meter b"}, field(entries(first), "name"))
	second := w.get("/devices?sort=name&limit=2&cursor=" + first.String("next_cursor"))
	require.Equal(t, []any{"North gateway"}, field(entries(second), "name"))
	require.Empty(t, second.String("next_cursor"))
	expect(t, w.boss.do("GET", "/devices?sort=created&limit=2&cursor="+first.String("next_cursor"), nil), 422, "request.validation_failed")
	expect(t, w.boss.do("GET", "/devices?sort=colour", nil), 422, "request.validation_failed")

	// Changing and moving.
	r = expect(t, w.ops.do("PATCH", "/devices/"+m2, body{"name": "Meter c", "status": "disabled", "group_id": site}), 200, "")
	require.Equal(t, "disabled", r.String("status"))
	r = expect(t, w.ops.do("PATCH", "/devices/"+m2, body{"status": "active", "group_id": ""}), 200, "")
	require.Equal(t, "inactive", r.String("status"), "it was never activated")
	require.Nil(t, r.JSON["group_id"])
	expect(t, w.ops.do("PATCH", "/devices/"+m2, body{"group_id": uuid.NewString()}), 422, "request.validation_failed")
	expect(t, w.ops.do("PATCH", "/devices/"+m2, body{"protocol_config": body{"no_such": 1}}), 422, "request.validation_failed")

	expect(t, w.ops.do("PUT", "/devices/"+g+"/parent", body{"parent_id": m1, "address": "1"}), 409, "device.nested_parent")
	other := w.register(body{"product_id": gateway, "device_key": "GW-2"})
	expect(t, w.ops.do("PUT", "/devices/"+g+"/parent", body{"parent_id": other, "address": "1"}), 409, "device.has_children")
	r = expect(t, w.ops.do("PUT", "/devices/"+m2+"/parent", body{"parent_id": other, "address": "2"}), 200, "")
	require.Equal(t, other, r.String("parent_id"))
	r = expect(t, w.ops.do("PUT", "/devices/"+m2+"/parent", body{"parent_id": "", "address": ""}), 200, "")
	require.Nil(t, r.JSON["parent_id"])

	// Groups.
	top := entries(w.get("/groups"))
	require.Equal(t, []any{"Site"}, field(top, "name"))
	require.EqualValues(t, 1, top[0]["child_count"])
	below := entries(w.get("/groups?parent_id=" + site))
	require.EqualValues(t, 1, below[0]["device_count"])
	r = w.get("/groups/" + room)
	require.Equal(t, "Site", r.JSON["path"].([]any)[0].(map[string]any)["name"])

	expect(t, w.ops.do("PATCH", "/groups/"+site, body{"parent_id": room}), 409, "group.cycle")
	expect(t, w.ops.do("PATCH", "/groups/"+site, body{"parent_id": site}), 409, "group.cycle")
	expect(t, w.ops.do("PATCH", "/groups/"+site, body{"parent_id": uuid.NewString()}), 422, "request.validation_failed")
	expect(t, w.ops.do("DELETE", "/groups/"+site, nil), 409, "group.not_empty")
	expect(t, w.ops.do("DELETE", "/groups/"+room, nil), 409, "group.not_empty")
	r = expect(t, w.ops.do("PATCH", "/groups/"+room, body{"name": "Hall", "parent_id": ""}), 200, "")
	require.Nil(t, r.JSON["parent_id"])
	expect(t, w.ops.do("POST", "/groups/"+site+"/devices", body{"device_ids": []string{g, m1, g}}), 204, "")
	require.Len(t, names("group_id="+site), 2)
	expect(t, w.ops.do("POST", "/groups/"+site+"/devices", body{"device_ids": []string{m2, uuid.NewString()}}), 422, "request.validation_failed")
	require.Len(t, names("group_id="+site), 2, "all or none")
	expect(t, w.ops.do("DELETE", "/groups/"+room, nil), 204, "")

	deep := site
	for range 31 {
		deep = expect(t, w.boss.do("POST", "/groups", body{"name": "n", "parent_id": deep}), 201, "").String("id")
	}
	expect(t, w.boss.do("POST", "/groups", body{"name": "n", "parent_id": deep}), 409, "group.too_deep")

	// Two moves that together would make a cycle: one of them is refused.
	for range 5 {
		group := func() string {
			return expect(t, w.boss.do("POST", "/groups", body{"name": "c"}), 201, "").String("id")
		}
		a, b := group(), group()
		results := make(chan int, 2)
		for _, m := range [][2]string{{a, b}, {b, a}} {
			go func() { results <- w.boss.do("PATCH", "/groups/"+m[0], body{"parent_id": m[1]}).Status }()
		}
		require.ElementsMatch(t, []int{200, 409}, []int{<-results, <-results})
	}

	// Another tenant.
	for _, q := range []struct {
		method, path, code string
		in                 any
	}{
		{"GET", "/devices/" + g, "device.not_found", nil},
		{"PATCH", "/devices/" + g, "device.not_found", body{"name": "x"}},
		{"PUT", "/devices/" + g + "/parent", "device.not_found", body{"parent_id": "", "address": ""}},
		{"GET", "/groups/" + site, "group.not_found", nil},
		{"PATCH", "/groups/" + site, "group.not_found", body{"name": "x"}},
		{"DELETE", "/groups/" + site, "group.not_found", nil},
		{"POST", "/groups/" + site + "/devices", "group.not_found", body{"device_ids": []string{g}}},
	} {
		expect(t, w.stranger.do(q.method, q.path, q.in), 404, q.code)
	}
	require.Empty(t, entries(expect(t, w.stranger.do("GET", "/devices", nil), 200, "")))
	require.Empty(t, entries(expect(t, w.stranger.do("GET", "/groups", nil), 200, "")))
	require.Empty(t, entries(expect(t, w.stranger.do("GET", "/groups?parent_id="+site, nil), 200, "")))
	r = expect(t, w.stranger.do("POST", "/devices", body{"product_id": meter, "device_key": "x"}), 422, "request.validation_failed")
	require.Contains(t, refusedFields(r), "product_id")
	expect(t, w.eye.do("PATCH", "/devices/"+g, body{"name": "x"}), 403, "admin.permission_denied")
	expect(t, w.eye.do("POST", "/groups", body{"name": "x"}), 403, "admin.permission_denied")
}

func TestDataAndAlarms(t *testing.T) {
	parallel(t)
	storetest.Each(t, alarmScenario)
}

func alarmScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	meter := w.product(body{"name": "Meter", "category": "modbus_meter", "thing_model": json.RawMessage(meterModel)})
	d := w.register(body{"product_id": meter, "device_key": "M-1", "name": "Pump"})

	rule := expect(t, w.ops.do("POST", "/alarm-rules", body{"product_id": meter, "property": "volts",
		"comparison": ">", "threshold": 240, "clear_threshold": 235, "severity": "critical"}), 201, "").String("id")
	for field, in := range map[string]body{
		"property":        {"product_id": meter, "property": "nothing", "comparison": ">", "threshold": 1},
		"comparison":      {"product_id": meter, "property": "volts", "comparison": "=", "threshold": 1},
		"severity":        {"product_id": meter, "property": "volts", "comparison": ">", "threshold": 1, "severity": "loud"},
		"clear_threshold": {"product_id": meter, "property": "volts", "comparison": ">", "threshold": 1, "clear_threshold": 2},
		"product_id":      {"product_id": uuid.NewString(), "property": "volts", "comparison": ">", "threshold": 1},
		"device_id":       {"product_id": meter, "device_id": uuid.NewString(), "property": "volts", "comparison": ">", "threshold": 1},
	} {
		r := expect(t, w.boss.do("POST", "/alarm-rules", in), 422, "request.validation_failed")
		require.Contains(t, refusedFields(r), field, "%s", r.Raw)
	}

	start := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	for i, v := range []string{"230", "241", "242", "233", "250"} {
		w.report(d, start.Add(time.Duration(i)*time.Minute), `{"volts":`+v+`}`)
	}

	data := entries(w.get("/devices/" + d + "/data"))
	require.Equal(t, []any{"volts"}, field(data, "property"))
	require.EqualValues(t, 250, data[0]["value"])
	require.Equal(t, "good", data[0]["quality"])

	from := "&from=" + start.Format(time.RFC3339)
	history := w.get("/devices/" + d + "/history?property=volts" + from)
	require.Len(t, history.JSON["points"], 5)
	require.Equal(t, false, history.JSON["truncated"])
	history = w.get("/devices/" + d + "/history?property=volts&limit=2" + from)
	require.Equal(t, true, history.JSON["truncated"])
	require.EqualValues(t, 250, history.JSON["points"].([]any)[1].(map[string]any)["value"])
	buckets := w.get("/devices/" + d + "/history/buckets?property=volts&width=3600" + from)
	require.NotEmpty(t, buckets.JSON["buckets"])
	for query, field := range map[string]string{
		"/history": "property", "/history?property=nothing": "property", "/history?property=extra": "property",
		"/history?property=volts&limit=9999": "limit", "/history?property=volts&from=yesterday": "from",
		"/history?property=volts&from=2000-01-01T00:00:00Z":                                         "from",
		"/history/buckets?property=volts":                                                           "width",
		"/history/buckets?property=volts&width=1&from=2026-01-01T00:00:00Z&to=2026-06-01T00:00:00Z": "width",
	} {
		r := expect(t, w.boss.do("GET", "/devices/"+d+query, nil), 422, "request.validation_failed")
		require.Contains(t, refusedFields(r), field, "%s %s", query, r.Raw)
	}

	all := w.get("/alarms")
	require.EqualValues(t, 2, all.JSON["total"])
	list := entries(all)
	require.Equal(t, []any{true, false}, field(list, "active"), "newest first")
	require.Equal(t, "Pump", list[0]["device_name"])
	require.Equal(t, "V", list[0]["unit"])
	require.Len(t, entries(w.get("/alarms?active=true&severity=critical&device_id="+d+"&product_id="+meter+"&acknowledged=false")), 1)
	require.Empty(t, entries(w.get("/alarms?severity=info")))
	page := w.get("/alarms?limit=1")
	rest := entries(w.get("/alarms?limit=1&cursor=" + page.String("next_cursor")))
	require.Equal(t, list[1]["id"], rest[0]["id"])

	ack := "/alarms/" + list[0]["id"].(string) + "/acknowledge"
	r := expect(t, w.ops.do("POST", ack, nil), 200, "")
	require.Equal(t, "ops", r.String("acknowledged_by"))
	r = expect(t, w.boss.do("POST", ack, nil), 200, "")
	require.Equal(t, "ops", r.String("acknowledged_by"), "the first is kept")
	require.Len(t, entries(w.get("/alarms?acknowledged=true")), 1)

	// Rules.
	require.Equal(t, []any{rule}, field(entries(w.get("/alarm-rules?product_id="+meter)), "id"))
	r = expect(t, w.ops.do("PATCH", "/alarm-rules/"+rule, body{"threshold": 260, "enabled": false}), 200, "")
	require.EqualValues(t, 235, r.JSON["clear_threshold"])
	require.Equal(t, false, r.JSON["enabled"])
	expect(t, w.ops.do("PATCH", "/alarm-rules/"+rule, body{"comparison": "<"}), 422, "request.validation_failed")

	expect(t, w.stranger.do("POST", ack, nil), 404, "alarm.not_found")
	expect(t, w.stranger.do("PATCH", "/alarm-rules/"+rule, body{"enabled": true}), 404, "alarm_rule.not_found")
	expect(t, w.stranger.do("DELETE", "/alarm-rules/"+rule, nil), 404, "alarm_rule.not_found")
	expect(t, w.stranger.do("GET", "/devices/"+d+"/data", nil), 404, "device.not_found")
	expect(t, w.stranger.do("GET", "/devices/"+d+"/history?property=volts", nil), 404, "device.not_found")
	require.Empty(t, entries(expect(t, w.stranger.do("GET", "/alarms?device_id="+d, nil), 200, "")))
	require.Empty(t, entries(expect(t, w.stranger.do("GET", "/alarm-rules", nil), 200, "")))
	expect(t, w.eye.do("POST", ack, nil), 403, "admin.permission_denied")
	expect(t, w.eye.do("DELETE", "/alarm-rules/"+rule, nil), 403, "admin.permission_denied")
	require.Len(t, entries(expect(t, w.eye.do("GET", "/alarms", nil), 200, "")), 2)

	expect(t, w.ops.do("DELETE", "/alarm-rules/"+rule, nil), 204, "")
	expect(t, w.ops.do("DELETE", "/alarm-rules/"+rule, nil), 404, "alarm_rule.not_found")
	require.EqualValues(t, 2, w.get("/alarms").JSON["total"], "alarms stay")
}
