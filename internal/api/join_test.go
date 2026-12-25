package api_test

// Where device tools, the console and the guard of vendor addresses meet.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"

	_ "github.com/hongheshan-svg/aiiot/internal/capability/mcp"
)

// A product with every field of a thing model is read and written back as it is.
func TestThingModelRoundTrip(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newConsole(t, s)
		model := body{
			"properties": []any{
				body{"id": "volume", "name": "Volume", "type": "int", "access": "rw", "min": 0, "max": 100, "step": 1, "unit": "%",
					"read": body{"service": "status", "path": "/audio/volume"}, "write": body{"service": "set", "argument": "volume"}},
				body{"id": "mode", "type": "enum", "access": "r", "options": []any{body{"value": "a", "name": "A"}},
					"read": body{"service": "status"}},
			},
			"events": []any{body{"id": "shake", "name": "Shake", "params": body{"type": "object"}}},
			"services": []any{body{"id": "reboot", "name": "Restart", "source": "mcp", "description": "Restarts",
				"input_schema": body{"type": "object"}, "hidden": true, "user_only": true}},
		}
		id := w.product(body{"name": "Toy", "category": "ai_toy", "thing_model": model})
		first := w.get("/products/" + id).JSON["thing_model"]
		want, err := json.Marshal(model)
		require.NoError(t, err)
		got, err := json.Marshal(first)
		require.NoError(t, err)
		require.JSONEq(t, string(want), string(got))
		changed := expect(t, w.boss.do("PATCH", "/products/"+id, body{"thing_model": first}), 200, "")
		require.Equal(t, first, changed.JSON["thing_model"])

		long := func(n int) string { return strings.Repeat("a", n) }
		for name, mapping := range map[string]body{
			"read service":   {"read": body{"service": long(129)}},
			"read path":      {"read": body{"service": "s", "path": "/" + long(512)}},
			"write service":  {"write": body{"service": long(129), "argument": "a"}},
			"write argument": {"write": body{"service": "s", "argument": long(129)}},
			"no argument":    {"write": body{"service": "s"}},
			"no pointer":     {"read": body{"service": "s", "path": "a"}},
		} {
			property := body{"id": "p", "type": "int", "access": "rw"}
			for k, v := range mapping {
				property[k] = v
			}
			r := expect(t, w.boss.do("PATCH", "/products/"+id, body{"thing_model": body{"properties": []any{property}}}),
				422, "request.validation_failed")
			require.Contains(t, refusedFields(r), "thing_model", name)
		}
	})
}

// A product that was created with a model of its own takes the defaults of its
// category when asked, and keeps what it declares.
func TestApplyCategoryDefaults(t *testing.T) {
	parallel(t)
	storetest.Each(t, applyDefaultsScenario)
}

func applyDefaultsScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	id := w.product(body{"name": "Old toy", "category": "ai_toy", "capabilities": []string{"voice"},
		"thing_model": body{
			"properties": []any{
				body{"id": "volume", "name": "Loudness", "type": "int", "access": "rw", "max": 50},
				body{"id": "brightness", "type": "string", "access": "rw"},
			},
			"services": []any{body{"id": "self.upgrade_firmware", "source": "mcp", "name": "Mine"}},
		}})
	path := "/products/" + id + "/apply-category-defaults"
	expect(t, w.ops.do("POST", "/products/"+uuid.NewString()+"/apply-category-defaults", nil), 404, "product.not_found")
	expect(t, w.stranger.do("POST", path, nil), 404, "product.not_found")
	r := expect(t, w.boss.do("POST", path, nil), 200, "")
	added := r.Object("added")
	require.Equal(t, []any{"mcp", "telemetry"}, added["capabilities"])
	require.Equal(t, []any{"battery"}, added["properties"])
	require.Equal(t, []any{"volume"}, added["reads"])
	require.Equal(t, []any{"volume"}, added["writes"])
	require.Len(t, added["services"], 3)

	p := w.e.Store.Client(w.f.ctx).Product.GetX(w.f.ctx, uuid.MustParse(id))
	require.Equal(t, []string{"voice", "mcp", "telemetry"}, p.Capabilities)
	model, err := core.ParseThingModel(p.ThingModel)
	require.NoError(t, err)
	volume, _ := model.Property("volume")
	require.Equal(t, "Loudness", volume.Name)
	require.Equal(t, json.Number("50"), volume.Max)
	require.NotNil(t, volume.Write)
	brightness, _ := model.Property("brightness")
	require.Nil(t, brightness.Write, "of another type")
	upgrade, _ := model.Service("self.upgrade_firmware")
	require.False(t, upgrade.Hidden, "declared by the operator")

	again := expect(t, w.boss.do("POST", path, nil), 200, "")
	for name, list := range again.Object("added") {
		require.Empty(t, list, name)
	}
}

// An operator sees and calls the tools that the device has, and a toy shows its
// owner only the properties it can back.
func TestConsoleAndAppSeeTheDevice(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newConsole(t, s)
		n := w.node()
		productID, id := w.thing("toy")
		c := w.e.Store.Client(w.f.ctx)
		c.Product.UpdateOneID(uuid.MustParse(productID)).SetCapabilities([]string{"mcp"}).SetAllowPlaintextControl(false).
			SetThingModel(json.RawMessage(`{"properties":[
				{"id":"volume","type":"int","access":"rw","read":{"service":"status"},"write":{"service":"set_volume","argument":"volume"}},
				{"id":"brightness","type":"int","access":"rw","read":{"service":"status"},"write":{"service":"set_brightness","argument":"brightness"}},
				{"id":"plain","type":"int","access":"rw"}],
				"services":[{"id":"set_volume","source":"mcp","name":"Volume"},{"id":"gone","source":"mcp"},{"id":"reboot"}]}`)).
			ExecX(w.f.ctx)

		detail := w.get("/devices/" + id)
		require.Nil(t, detail.JSON["tools_discovered_at"])
		services := func(r apitest.Response) map[string]map[string]any {
			out := map[string]map[string]any{}
			for _, v := range r.JSON["services"].([]any) {
				m := v.(map[string]any)
				out[m["id"].(string)] = m
			}
			return out
		}
		require.Equal(t, "declared", services(detail)["gone"]["origin"])

		found := []core.ServiceSpec{{ID: "status", Source: core.SourceMCP}, {ID: "set_volume", Source: core.SourceMCP},
			{ID: "upgrade", Source: core.SourceMCP, UserOnly: true}}
		require.NoError(t, device.SaveServices(w.f.ctx, s, uuid.MustParse(id), found))
		detail = w.get("/devices/" + id)
		require.NotNil(t, detail.JSON["tools_discovered_at"])
		got := services(detail)
		require.Equal(t, "both", got["set_volume"]["origin"])
		require.Equal(t, "Volume", got["set_volume"]["name"])
		require.Equal(t, "discovered", got["upgrade"]["origin"])
		require.Equal(t, true, got["upgrade"]["user_only"])
		require.Equal(t, "declared", got["reboot"]["origin"])
		require.NotContains(t, got, "gone")

		// An unchanged list is found again later, without changing the row.
		row := c.DeviceManifest.Query().OnlyX(w.f.ctx)
		time.Sleep(5 * time.Millisecond)
		require.NoError(t, device.SaveServices(w.f.ctx, s, uuid.MustParse(id), found))
		again := c.DeviceManifest.GetX(w.f.ctx, row.ID)
		require.Equal(t, row.UpdatedAt, again.UpdatedAt)
		require.True(t, again.DiscoveredAt.After(row.DiscoveredAt))

		// The operator may call a tool that only a person may ask for, and the
		// link that is not encrypted still stands in the way.
		n.connect(id, func(core.Message) *core.ServiceReply { return &core.ServiceReply{} })
		call := expect(t, w.ops.do("POST", "/devices/"+id+"/services/upgrade", body{}, "Idempotency-Key", "call-upgrade"), 200, "")
		require.Equal(t, "refused", call.String("outcome"), "%s", call.Raw)
		require.Equal(t, core.CodeLinkNotEncrypted, call.String("error_code"))

		// The app shows what the toy can do.
		parent := register(t, app{e: w.e, key: w.f.appKey}, "parent@example.com")
		a := app{e: w.e, key: w.f.appKey}.as(parent)
		user := c.EndUser.Query().OnlyX(w.f.ctx)
		c.DeviceBinding.Create().SetDeviceID(uuid.MustParse(id)).SetUserID(user.ID).SetRole(devicebinding.RoleOwner).ExecX(w.f.ctx)
		shown := func() []any {
			r := expect(t, a.do("GET", "/devices/"+id, nil), 200, "")
			out := []any{}
			for _, v := range r.JSON["properties"].([]any) {
				out = append(out, v.(map[string]any)["id"])
			}
			return out
		}
		require.Equal(t, []any{"volume", "plain"}, shown())
		require.NoError(t, device.ForgetServices(w.f.ctx, s, uuid.MustParse(id)))
		require.Equal(t, []any{"volume", "brightness", "plain"}, shown())

		// A product that asks no more does not list what was stored.
		require.NoError(t, device.SaveServices(w.f.ctx, s, uuid.MustParse(id), found))
		c.Product.UpdateOneID(uuid.MustParse(productID)).SetCapabilities([]string{}).ExecX(w.f.ctx)
		detail = w.get("/devices/" + id)
		require.Nil(t, detail.JSON["tools_discovered_at"])
		require.NotContains(t, services(detail), "upgrade")
	})
}

// The app learns why a change was not made, and no longer waits for one that an
// operator takes back.
func TestFailedAndCancelledChanges(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newConsole(t, s)
		n := w.node()
		_, id := w.thing("thing")
		c := w.e.Store.Client(w.f.ctx)
		parent := register(t, app{e: w.e, key: w.f.appKey}, "parent@example.com")
		a := app{e: w.e, key: w.f.appKey}.as(parent)
		user := c.EndUser.Query().OnlyX(w.f.ctx)
		c.DeviceBinding.Create().SetDeviceID(uuid.MustParse(id)).SetUserID(user.ID).SetRole(devicebinding.RoleOwner).ExecX(w.f.ctx)
		path := "/devices/" + id
		shadow := func() apitest.Response { return expect(t, a.do("GET", path+"/shadow", nil), 200, "") }
		code := func(r apitest.Response, property string) any {
			failed, _ := r.JSON["failed"].(map[string]any)
			entry, _ := failed[property].(map[string]any)
			return entry["code"]
		}

		// Waiting for the device, then taken back by an operator.
		r := expect(t, a.do("PUT", path+"/properties", body{"limit": 7}), 200, "")
		require.Equal(t, map[string]any{"limit": float64(7)}, r.JSON["desired"])
		waiting := entries(w.get(path + "/commands?waiting=true"))
		require.Len(t, waiting, 1)
		expect(t, w.ops.do("DELETE", path+"/commands/"+waiting[0]["id"].(string), nil), 204, "")
		now := shadow()
		require.Empty(t, now.JSON["desired"])
		require.Equal(t, "cancelled", code(now, "limit"))
		require.Equal(t, "cancelled", code(w.get(path+"/data"), "limit"))

		// Writing it again forgets the failure.
		r = expect(t, a.do("PUT", path+"/properties", body{"limit": 8}), 200, "")
		require.Nil(t, r.JSON["failed"])
		require.Nil(t, w.get(path + "/data").JSON["failed"])

		// A device that refuses.
		answers := make(chan *core.ServiceReply, 8)
		answers <- &core.ServiceReply{Error: &core.ServiceError{Code: "tool_failed", Message: "no"}}
		n.connect(id, func(m core.Message) *core.ServiceReply {
			if _, ok := m.(core.PropertySet); ok {
				return <-answers
			}
			return nil
		})
		require.Eventually(t, func() bool { return code(shadow(), "limit") == "tool_failed" }, 10*time.Second, 20*time.Millisecond)
		// The code outlives the command.
		require.Eventually(t, func() bool {
			return c.DeviceShadow.Query().OnlyX(w.f.ctx).Failed["limit"].Code == "tool_failed"
		}, 10*time.Second, 50*time.Millisecond)
		c.PendingCommand.Delete().Where(pendingcommand.StatusEQ(pendingcommand.StatusFailed)).ExecX(w.f.ctx)
		require.Equal(t, "tool_failed", code(shadow(), "limit"))

		// A value that is confirmed afterwards ends it.
		w.report(id, time.Now(), `{"limit":9}`)
		require.Nil(t, shadow().JSON["failed"])

		// Over a link that is not encrypted nothing is sent, and the answer to
		// the write itself says so.
		p := c.Product.Query().OnlyX(w.f.ctx)
		p.Update().SetAllowPlaintextControl(false).ExecX(w.f.ctx)
		r = expect(t, a.do("PUT", path+"/properties", body{"relay": true}), 200, "")
		require.Equal(t, core.CodeLinkNotEncrypted, code(r, "relay"), "%s", r.Raw)

		// One that expires without ever being sent.
		cmd := c.PendingCommand.Create().SetDeviceID(uuid.MustParse(id)).SetKind(pendingcommand.KindPropertySet).
			SetArguments(json.RawMessage(`{"label":"x"}`)).SetExpiresAt(time.Now().Add(-time.Second)).SetCreatedBy("app:x").
			SaveX(w.f.ctx)
		c.DeviceShadow.Update().SetDesired(map[string]json.RawMessage{"label": json.RawMessage(`"x"`)}).ExecX(w.f.ctx)
		_, err := downlink.SweepCommands(context.WithoutCancel(w.f.ctx), s)
		require.NoError(t, err)
		require.Equal(t, pendingcommand.StatusExpired, c.PendingCommand.GetX(w.f.ctx, cmd.ID).Status)
		require.Equal(t, downlink.ReasonExpired, code(shadow(), "label"))
	})
}

// Where the server dials only public addresses, a tenant says where to call.
func TestTenantSetsVendorAddresses(t *testing.T) {
	parallel(t)
	w := newConsoleWith(t, storetest.New(t), credentialOptions())
	made := expect(t, w.boss.do("POST", "/provider-credentials", body{"kind": "llm", "provider": "openai_compat", "name": "Own",
		"config": body{"base_url": "https://example.com/v1", "model": "m"}, "secret": "made-up-secret-value-1"}), 201, "")
	path := "/provider-credentials/" + made.String("id")
	for _, address := range []string{"http://example.com", "https://user@example.com", "https://example.com/#a", "https://example.com/?"} {
		r := expect(t, w.boss.do("PATCH", path, body{"config": body{"base_url": address}, "secret": "made-up-secret-value-1"}),
			422, "request.validation_failed")
		require.Equal(t, "invalid_format", refusedFields(r)["config.base_url"], address)
	}
	// What a tenant sends replaces what there was.
	changed := expect(t, w.boss.do("PATCH", path, body{"config": body{"model": "o"}, "secret": "made-up-secret-value-1"}), 200, "")
	require.Equal(t, []any{"model"}, changed.JSON["config_fields"])
}
