package api_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	entalarm "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/auditlog"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
)

// plant is a gateway with meters in a room of a site, one of them raising an
// alarm, and a toy in no group.
type plant struct {
	*consoleWorld
	gatewayProduct, meterProduct, toyProduct string
	site, room, spare                        string
	gateway, m1, m2, toy                     string
}

func newPlant(t *testing.T, w *consoleWorld) plant {
	t.Helper()
	p := plant{consoleWorld: w}
	p.gatewayProduct = w.product(body{"name": "Gateway", "category": "industrial_gateway", "key": "gw"})
	p.meterProduct = w.product(body{"name": "Meter", "category": "modbus_meter", "key": "meter", "thing_model": meter()})
	p.toyProduct = w.product(body{"name": "Toy", "category": "ai_toy", "key": "toy", "protocol": "xiaozhi",
		"capabilities": []string{}, "provisioning": "preregistered"})
	group := func(in body) string {
		return expect(t, w.ops.do("POST", "/groups", in), 201, "").String("id")
	}
	p.site = group(body{"name": "Site", "kind": "site"})
	p.room = group(body{"name": "Room", "parent_id": p.site})
	p.spare = group(body{"name": "Spare"})
	p.gateway = w.register(body{"product_id": p.gatewayProduct, "device_key": "GW-1", "name": "Gate", "group_id": p.site})
	p.m1 = w.register(body{"product_id": p.meterProduct, "device_key": "M-1", "name": "M1", "parent_id": p.gateway,
		"address": "1", "group_id": p.room})
	p.m2 = w.register(body{"product_id": p.meterProduct, "device_key": "M-2", "name": "M2", "parent_id": p.gateway,
		"address": "2", "group_id": p.room})
	p.toy = w.register(body{"product_id": p.toyProduct, "device_key": "aa:bb:cc:00:00:01", "name": "Bear"})

	_, err := telemetry.CreateRule(w.f.ctx, w.e.Store, telemetry.Rule{ProductID: uuid.MustParse(p.meterProduct),
		Property: "volts", Comparison: ">", Threshold: 100, Severity: "critical"})
	require.NoError(t, err)
	w.report(p.m1, time.Now(), `{"volts":231}`)
	// The gateway answers, and of the meters only the first.
	now := time.Now().UTC()
	for _, id := range []string{p.gateway, p.m1, p.m2} {
		w.e.Store.Client(w.f.ctx).Device.UpdateOneID(uuid.MustParse(id)).SetStatus(entdevice.StatusActive).
			SetOnline(id != p.m2).SetLastSeenAt(now).ExecX(w.f.ctx)
	}
	return p
}

func meter() any {
	return body{"properties": []body{{"id": "volts", "type": "float", "access": "r"}}}
}

func (p plant) names(query string) []any {
	p.t.Helper()
	return field(entries(p.get("/devices?sort=name&"+query)), "name")
}

// session connects a device and returns a channel that is closed when the node
// ends the session.
func (n *node) session(id string) <-chan struct{} {
	t := n.w.t
	t.Helper()
	d := n.w.device(id)
	tok, err := n.adapter.Tokens.Issue(gatewaytest.Protocol, core.DeviceRef{TenantID: d.TenantID, ProductID: d.ProductID,
		DeviceID: d.ID, ClientID: "client-1", Epoch: core.Epoch(d.CredentialEpoch)}, time.Minute)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	c, _, err := gatewaytest.Dial(ctx, n.url, tok)
	require.NoError(t, err)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if _, err := c.Recv(ctx); err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		cancel()
		_ = c.WS.CloseNow()
		<-done
	})
	require.Eventually(t, func() bool { return n.w.device(id).Online }, 10*time.Second, 10*time.Millisecond)
	return done
}

// series is what the time series store holds of the voltage of a device.
func (w *consoleWorld) series(id string) []tsdb.Sample {
	w.t.Helper()
	db, err := tsdb.Open(w.f.ctx, config.TSDB{Driver: "store"},
		tsdb.Env{Env: driver.Env{Logger: slog.New(slog.DiscardHandler)}, Store: w.e.Store})
	require.NoError(w.t, err)
	out, err := db.Read(w.f.ctx, tsdb.Series{Device: uuid.MustParse(id), Property: "volts"}, tsdb.Range{}, tsdb.OldestFirst, 10)
	require.NoError(w.t, err)
	return out
}

func categoryScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	made := expect(t, w.ops.do("POST", "/categories", body{"key": "pump", "names": body{"en": "Pump", "zh-CN": "水泵"},
		"icon": "water-pump", "color": "#1A2b3C"}), 201, "")
	id := made.String("id")
	expect(t, w.ops.do("POST", "/categories", body{"key": "pump", "names": body{"en": "Again"}}), 409, "category.key_taken")
	expect(t, w.ops.do("POST", "/categories", body{"key": "ai_toy", "names": body{"en": "Mine"}}), 409, "category.key_taken")
	for name, in := range map[string]body{
		"key":      {"key": "No Good", "names": body{"en": "x"}},
		"names":    {"key": "a", "names": body{"EN_us": "x"}},
		"names.en": {"key": "a", "names": body{"en": ""}},
		"color":    {"key": "a", "names": body{"en": "x"}, "color": "red"},
		"icon":     {"key": "a", "names": body{"en": "x"}, "icon": "../x"},
	} {
		r := expect(t, w.ops.do("POST", "/categories", in), 422, "request.validation_failed")
		require.Contains(t, refusedFields(r), name, "%s", r.Raw)
	}

	require.Equal(t, []any{"pump"}, field(entries(w.get("/categories")), "key"))
	require.Empty(t, entries(expect(t, w.stranger.do("GET", "/categories", nil), 200, "")))
	expect(t, w.stranger.do("PATCH", "/categories/"+id, body{"icon": ""}), 404, "category.not_found")
	expect(t, w.stranger.do("DELETE", "/categories/"+id, nil), 404, "category.not_found")

	find := func(list any, member, key string) map[string]any {
		t.Helper()
		for _, v := range list.([]any) {
			if m := v.(map[string]any); m[member] == key {
				return m
			}
		}
		return nil
	}
	r := expect(t, w.boss.do("GET", "/catalog", nil, "Accept-Language", "zh-CN"), 200, "")
	own := find(r.JSON["categories"], "key", "pump")
	require.Equal(t, "水泵", own["name"])
	require.Equal(t, true, own["custom"])
	require.Equal(t, id, own["id"])
	require.Equal(t, "water-pump", own["icon"])
	require.Nil(t, own["protocol"])
	require.NotContains(t, find(r.JSON["categories"], "key", "ai_toy"), "custom")
	for key, want := range map[string][]any{
		"dtu":     {[]any{"tcp", "tls"}, true, "point_table"},
		"xiaozhi": {[]any{"http", "websocket", "mqtt", "udp"}, false, "none"},
	} {
		p := find(r.JSON["protocols"], "key", key)
		require.Equal(t, want, []any{p["transports"], p["behind_gateway"], p["config_kind"]}, key)
	}
	r = expect(t, w.boss.do("GET", "/context", nil, "Accept-Language", "en-GB"), 200, "")
	require.Equal(t, "Pump", find(r.JSON["categories"], "name", "pump")["display_name"])
	require.Nil(t, find(expect(t, w.stranger.do("GET", "/catalog", nil), 200, "").JSON["categories"], "key", "pump"))

	// A product of it names its protocol; the defaults have nothing to add.
	expect(t, w.boss.do("POST", "/products", body{"name": "P", "category": "pump"}), 422, "request.validation_failed")
	expect(t, w.stranger.do("POST", "/products", body{"name": "P", "category": "pump", "protocol": "dtu"}), 422,
		"request.validation_failed")
	product := w.product(body{"name": "P", "category": "pump", "protocol": "dtu"})
	applied := expect(t, w.boss.do("POST", "/products/"+product+"/apply-category-defaults", nil), 200, "")
	require.Empty(t, applied.Object("added")["capabilities"])
	expect(t, w.ops.do("DELETE", "/categories/"+id, nil), 409, "category.in_use")

	changed := expect(t, w.ops.do("PATCH", "/categories/"+id, body{"names": body{"de": "Pumpe"}, "color": ""}), 200, "")
	require.Equal(t, map[string]any{"de": "Pumpe"}, changed.JSON["names"])
	require.Equal(t, "water-pump", changed.String("icon"))
	spare := expect(t, w.ops.do("POST", "/categories", body{"key": "fan", "names": body{"en": "Fan"}}), 201, "").String("id")
	expect(t, w.ops.do("DELETE", "/categories/"+spare, nil), 204, "")
	expect(t, w.ops.do("DELETE", "/categories/"+spare, nil), 404, "category.not_found")
}

func groupTreeScenario(t *testing.T, s *store.Store) {
	p := newPlant(t, newConsole(t, s))
	r := p.get("/group-tree")
	require.EqualValues(t, 3, r.JSON["total"])
	require.EqualValues(t, 1, r.JSON["ungrouped_device_count"])
	byName := map[any]map[string]any{}
	for _, g := range entries(r) {
		byName[g["name"]] = g
	}
	counts := func(name string) []any {
		g := byName[name]
		return []any{g["device_count"], g["subtree_device_count"], g["subtree_online_count"], g["subtree_alarmed_count"]}
	}
	require.Equal(t, []any{1.0, 3.0, 2.0, 1.0}, counts("Site"))
	require.Equal(t, []any{2.0, 2.0, 1.0, 1.0}, counts("Room"))
	require.Equal(t, []any{0.0, 0.0, 0.0, 0.0}, counts("Spare"))
	require.Equal(t, p.site, byName["Room"]["parent_id"])

	first := p.get("/group-tree?limit=2&category=industrial_gateway")
	require.Equal(t, []any{"Room", "Site"}, field(entries(first), "name"))
	require.Equal(t, []any{0.0, 1.0}, field(entries(first), "subtree_device_count"))
	require.EqualValues(t, 0, first.JSON["ungrouped_device_count"])
	second := p.get("/group-tree?limit=2&category=industrial_gateway&cursor=" + first.String("next_cursor"))
	require.Equal(t, []any{"Spare"}, field(entries(second), "name"))
	require.EqualValues(t, 0, expect(t, p.stranger.do("GET", "/group-tree", nil), 200, "").JSON["total"])

	require.Equal(t, []any{"Gate"}, p.names("group_id="+p.site))
	require.Equal(t, []any{"Gate", "M1", "M2"}, p.names("include_subgroups=true&group_id="+p.site))
	require.Equal(t, []any{"Bear"}, p.names("ungrouped=true"))
	require.Equal(t, []any{"Gate", "M1", "M2"}, p.names("ungrouped=false"))

	require.Equal(t, []any{"M1"}, p.names("alarm=any"))
	require.Equal(t, []any{"M1"}, p.names("alarm=critical"))
	require.Equal(t, []any{"M1"}, p.names("alarm=unacknowledged"))
	require.Empty(t, p.names("alarm=info"))
	require.Equal(t, []any{"Bear", "Gate", "M2"}, p.names("alarm=none"))
	require.Equal(t, []any{"M1"}, p.names("answering=true"))
	require.Equal(t, []any{"M2"}, p.names("answering=false"))
	p.e.Store.Client(p.f.ctx).Alarm.Update().Where(entalarm.Active(true)).SetAcknowledgedAt(time.Now()).ExecX(p.f.ctx)
	require.Empty(t, p.names("alarm=unacknowledged"))
	expect(t, p.boss.do("GET", "/devices?alarm=loud", nil), 422, "request.validation_failed")

	gate := p.get("/devices/" + p.gateway)
	require.EqualValues(t, 2, gate.JSON["child_count"])
	require.EqualValues(t, 1, gate.JSON["children_online"])
	require.Equal(t, false, gate.JSON["bound"])

	for path, n := range map[string]int{"/alarms?category=modbus_meter": 1, "/alarms?category=ai_toy": 0,
		"/alarms?category=ai_toy,modbus_meter": 1, "/alarm-rules?category=modbus_meter": 1,
		"/alarm-rules?category=ai_toy": 0} {
		require.Len(t, entries(p.get(path)), n, path)
	}

	overview := p.get("/overview")
	require.EqualValues(t, 3, overview.JSON["products_total"])
	require.Len(t, overview.JSON["products"], 3)
}

func lifecycleScenario(t *testing.T, s *store.Store) {
	p := newPlant(t, newConsole(t, s))
	parent := p.user("", "owner@example.com")
	_, toy := p.thing("toy-9")
	p.bind(parent, toy, devicebinding.RoleOwner)
	closed := p.node().session(toy)
	require.Equal(t, true, p.get("/devices/" + toy).JSON["bound"])
	reset, remove := "/devices/"+toy+"/reset", "/devices/"+toy+"/delete"

	for _, path := range []string{reset, remove} {
		expect(t, p.boss.do("POST", path, "{"), 400, "request.malformed")
		expect(t, p.boss.do("POST", path, body{"confirm": 1}), 422, "request.validation_failed")
		expect(t, p.ops.do("POST", path, body{}), 403, "admin.permission_denied")
		expect(t, p.boss.do("POST", path, body{}), 409, "device.bound")
		r := expect(t, p.boss.do("POST", path, body{"confirm": "something else"}), 422, "request.validation_failed")
		require.Contains(t, refusedFields(r), "confirm")
		expect(t, p.stranger.do("POST", path, body{}), 404, "device.not_found")
	}
	require.True(t, p.device(toy).Online, "a refusal changes nothing")

	// The same request twice at once, then repeated, then with another body.
	confirm := body{"confirm": "toy-9"}
	release := p.e.KV.Hold()
	done := make(chan apitest.Response)
	go func() { done <- p.boss.do("POST", reset, confirm, "Idempotency-Key", "reset-0001") }()
	release.Wait()
	expect(t, p.boss.do("POST", reset, confirm, "Idempotency-Key", "reset-0001"), 503, "server.unavailable")
	release.Release()
	first := expect(t, <-done, 200, "")
	require.EqualValues(t, 1, first.JSON["bindings"])
	require.Equal(t, first.Raw, expect(t, p.boss.do("POST", reset, confirm, "Idempotency-Key", "reset-0001"), 200, "").Raw)
	expect(t, p.boss.do("POST", reset, body{}, "Idempotency-Key", "reset-0001"), 409, "request.idempotency_conflict")
	// The open session has been told to end.
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Fatal("the session did not end")
	}

	// A gateway with devices behind it stays.
	expect(t, p.boss.do("POST", "/devices/"+p.gateway+"/delete", body{}), 409, "device.has_devices_behind")
	require.NotEmpty(t, p.series(p.m1))
	require.Equal(t, 1, p.e.Store.Client(p.f.ctx).Alarm.Query().CountX(p.f.ctx))
	release = p.e.KV.Hold()
	go func() {
		done <- p.boss.do("POST", "/devices/"+p.m1+"/delete", body{}, "Idempotency-Key", "delete-0001")
	}()
	release.Wait()
	expect(t, p.boss.do("POST", "/devices/"+p.m1+"/delete", body{}, "Idempotency-Key", "delete-0001"), 503, "server.unavailable")
	release.Release()
	expect(t, <-done, 200, "")
	expect(t, p.boss.do("GET", "/devices/"+p.m1, nil), 404, "device.not_found")
	expect(t, p.boss.do("POST", "/devices/"+p.m1+"/delete", body{}), 404, "device.not_found")
	require.Zero(t, p.e.Store.Client(p.f.ctx).Alarm.Query().CountX(p.f.ctx))
	require.Empty(t, p.series(p.m1))
	entry := p.e.Store.Client(p.f.ctx).AuditLog.Query().Where(auditlog.Action("device.delete")).OnlyX(p.f.ctx)
	require.Equal(t, "M-1", entry.Detail["device_key"])
	require.Equal(t, p.m1, entry.TargetID)
	// Its place at the gateway is free again.
	p.register(body{"product_id": p.meterProduct, "device_key": "M-1", "parent_id": p.gateway, "address": "1"})
}

func importScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	p := newPlant(t, w)
	count := func() int { return w.e.Store.Client(w.f.ctx).Device.Query().CountX(w.f.ctx) }
	before := count()

	good := body{"devices": []body{
		// The gateway may come after what sits behind it.
		{"product_key": "meter", "device_key": "M-11", "gateway_key": "GW-11", "address": "1"},
		{"product_key": "gw", "device_key": "GW-11", "name": "New gateway", "group_id": p.room},
		{"product_key": "meter", "device_key": "M-12", "gateway_key": "GW-1", "address": "3"},
	}}
	dry := body{"dry_run": true, "devices": good["devices"]}
	r := expect(t, w.ops.do("POST", "/devices/import", dry), 200, "")
	require.EqualValues(t, 3, r.JSON["valid"], "%s", r.Raw)
	require.EqualValues(t, 0, r.JSON["imported"])
	require.Equal(t, before, count())

	bad := body{"product_key": "meter", "devices": []body{
		{"device_key": "M-20"},
		{"device_key": "M-1"},
		{"device_key": "M-20"},
		{"product_key": "nothing", "device_key": "x"},
		{"device_key": "M-21", "gateway_key": "none", "address": "1"},
		{"device_key": "M-22", "gateway_key": "GW-1", "address": "1"},
		{"device_key": "M-23", "group_id": uuid.NewString()},
		{"device_key": ""},
		{"device_key": "M-24", "address": "4"},
	}}
	r = expect(t, w.ops.do("POST", "/devices/import", bad), 200, "")
	require.EqualValues(t, 1, r.JSON["valid"], "%s", r.Raw)
	require.EqualValues(t, 0, r.JSON["imported"])
	var got []string
	for _, v := range r.JSON["errors"].([]any) {
		e := v.(map[string]any)
		got = append(got, strings.Join([]string{e["field"].(string), e["code"].(string)}, ":"))
	}
	require.Equal(t, []string{"device_key:device.already_exists", "device_key:device.already_exists",
		"product_key:unknown", "gateway_key:unknown", "address:device.address_taken", "group_id:not_allowed",
		"device_key:required", "gateway_key:required"}, got, "%s", r.Raw)
	require.Equal(t, before, count(), "no partial import")

	r = expect(t, w.ops.do("POST", "/devices/import", good, "Idempotency-Key", "import-0001"), 200, "")
	require.EqualValues(t, 3, r.JSON["imported"], "%s", r.Raw)
	require.Equal(t, before+3, count())
	require.Equal(t, r.Raw, expect(t, w.ops.do("POST", "/devices/import", good, "Idempotency-Key", "import-0001"), 200, "").Raw)
	expect(t, w.ops.do("POST", "/devices/import", dry, "Idempotency-Key", "import-0001"), 409, "request.idempotency_conflict")
	audits := w.e.Store.Client(w.f.ctx).AuditLog.Query().Where(auditlog.Action("device.import")).AllX(w.f.ctx)
	require.Len(t, audits, 1)
	require.EqualValues(t, 3, audits[0].Detail["imported"])

	release := w.e.KV.Hold()
	done := make(chan apitest.Response)
	csv := body{"csv": "\ufeffproduct_key,device_key,name,gateway_key,address,protocol_config\n" +
		"meter,M-30,\"Meter, thirty\",GW-11,2,\n"}
	go func() { done <- w.ops.do("POST", "/devices/import", csv, "Idempotency-Key", "import-0002") }()
	release.Wait()
	expect(t, w.ops.do("POST", "/devices/import", csv, "Idempotency-Key", "import-0002"), 503, "server.unavailable")
	release.Release()
	require.EqualValues(t, 1, expect(t, <-done, 200, "").JSON["imported"])
	require.Contains(t, p.names("parent_id="+p.gateway), "M1")
	require.Contains(t, p.names("q=thirty"), "Meter, thirty")

	for _, in := range []body{{}, {"devices": []body{}}, {"csv": "device_key\n"}, {"csv": "colour\nred\n"},
		{"csv": "device_key\n\"x\n"}, {"devices": []body{{}}, "csv": "device_key\nx\n"},
		{"csv": "device_key\n" + strings.Repeat("x\n", 1001)}} {
		expect(t, w.ops.do("POST", "/devices/import", in), 422, "request.validation_failed")
	}
	// Another tenant's gateway and group are not there.
	r = expect(t, w.stranger.do("POST", "/devices/import", good), 200, "")
	require.EqualValues(t, 0, r.JSON["imported"], "%s", r.Raw)
}

func TestConsoleThirdBatch(t *testing.T) {
	parallel(t)
	t.Run("overview cap and what the account may do", func(t *testing.T) {
		w := newConsole(t, storetest.New(t))
		may := func(who admin) any {
			return expect(t, who.do("GET", "/context", nil), 200, "").JSON["may_set_vendor_address"]
		}
		require.Equal(t, true, may(w.boss))
		require.Equal(t, false, may(w.ops))
		private := newConsoleWith(t, storetest.New(t), apitest.Options{PrivateVendorAddresses: true})
		require.Equal(t, false, may(private.boss))
		require.Equal(t, true, may(private.platform()))
		for i := range 101 {
			w.e.Store.Client(w.f.ctx).Product.Create().SetKey(fmt.Sprintf("p-%03d", i)).
				SetName("P").SetCategory("generic").SetProtocol("dtu").ExecX(w.f.ctx)
		}
		r := w.get("/overview")
		require.EqualValues(t, 101, r.JSON["products_total"])
		require.Len(t, r.JSON["products"], 100)
	})

	t.Run("wake reply", func(t *testing.T) {
		w := newConsole(t, storetest.New(t))
		r := expect(t, w.ops.do("POST", "/agent-templates", body{"name": "A", "persona_prompt": "kind"}), 201, "")
		require.Equal(t, true, r.JSON["wake_reply"])
		id := r.String("id")
		r = expect(t, w.ops.do("PATCH", "/agent-templates/"+id, body{"wake_reply": false}), 200, "")
		require.Equal(t, false, r.JSON["wake_reply"])
		require.Equal(t, false, w.get("/agent-templates/" + id).JSON["wake_reply"])
		r = expect(t, w.ops.do("POST", "/agent-templates", body{"name": "B", "persona_prompt": "kind", "wake_reply": false}), 201, "")
		require.Equal(t, false, r.JSON["wake_reply"])

		require.Equal(t, true, r.JSON["instant_reply"])
		r = expect(t, w.ops.do("PATCH", "/agent-templates/"+id, body{"instant_reply": false}), 200, "")
		require.Equal(t, false, r.JSON["instant_reply"])
		require.Equal(t, false, w.get("/agent-templates/" + id).JSON["instant_reply"])
	})

	t.Run("long messages and addresses of app users", func(t *testing.T) {
		w := newConsole(t, storetest.New(t))
		p := newPlant(t, w)
		c := w.e.Store.Client(w.f.ctx)
		owner := p.user("", "talker@example.com")
		p.bind(owner, p.toy, devicebinding.RoleOwner)
		chat := c.ChatSession.Create().SetDeviceID(uuid.MustParse(p.toy)).SetUserID(owner.ID).SaveX(w.f.ctx)
		for _, n := range []int{4000, 4001} {
			c.ChatMessage.Create().SetSessionID(chat.ID).SetRole(chatmessage.RoleUser).SetText(strings.Repeat("好", n)).ExecX(w.f.ctx)
		}
		reader := w.platform()
		account := expect(t, reader.do("GET", "/me", nil), 200, "").String("id")
		expect(t, reader.without().do("PATCH", "/accounts/"+account, body{"grants": []string{string(iam.ConversationRead)}}), 200, "")
		items := entries(expect(t, reader.do("GET", "/conversations/"+chat.ID.String()+"/messages", nil), 200, ""))
		require.NotContains(t, items[0], "truncated")
		require.Equal(t, true, items[1]["truncated"])
		require.Equal(t, strings.Repeat("好", 4000), items[1]["text"])

		for _, ip := range []string{"203.0.113.77", "2001:db8:1234:5678::9"} {
			netip.MustParseAddr(ip)
			c.AuditLog.Create().SetActorType(auditlog.ActorType(iam.ActorUser)).SetAction("user.sign_in").
				SetTargetType("end_user").SetIP(ip).ExecX(w.f.ctx)
		}
		c.AuditLog.Create().SetActorType(auditlog.ActorType(iam.ActorAdmin)).SetAction("user.sign_in").
			SetTargetType("end_user").SetIP("203.0.113.78").ExecX(w.f.ctx)
		ips := func(who admin) []any {
			return field(entries(expect(t, who.do("GET", "/audit-logs?action=user.sign_in", nil), 200, "")), "ip")
		}
		require.ElementsMatch(t, []any{"203.0.113.0/24", "2001:db8:1234::/48", "203.0.113.78"}, ips(w.boss))
		require.ElementsMatch(t, []any{"203.0.113.77", "2001:db8:1234:5678::9", "203.0.113.78"}, ips(reader))
	})
}
