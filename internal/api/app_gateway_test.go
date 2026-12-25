package api_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func TestAppGateway(t *testing.T) { storetest.Each(t, gatewayScenario) }

// gatewayScenario follows a gateway with a meter from the console, where they
// are entered and get a claim code, into the app of the customer.
func gatewayScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	anon := app{e: w.e, key: w.f.appKey}
	signUp := func(email string) (app, uuid.UUID) {
		r := register(t, anon, email)
		return anon.as(r), uuid.MustParse(r.Object("user")["id"].(string))
	}
	owner, _ := signUp("owner@example.com")
	member, memberID := signUp("member@example.com")
	stranger, _ := signUp("stranger@example.com")

	gatewayProduct := w.product(body{"name": "DTU", "category": "industrial_gateway"})
	meterProduct := w.product(body{"name": "Meter", "category": "modbus_meter", "thing_model": json.RawMessage(meterModel)})
	gateway := w.register(body{"product_id": gatewayProduct, "device_key": "gw-1"})
	spare := w.register(body{"product_id": gatewayProduct, "device_key": "gw-2"})
	meter := w.register(body{"product_id": meterProduct, "device_key": "m-1", "name": "Pump", "parent_id": gateway, "address": "1"})
	rule := expect(t, w.boss.do("POST", "/alarm-rules", body{"product_id": meterProduct, "property": "volts",
		"comparison": ">", "threshold": 240, "severity": "critical"}), 201, "").String("id")

	// How the app shows the meter.
	display := "/products/" + meterProduct + "/display"
	require.Empty(t, w.get(display).JSON)
	refused := expect(t, w.boss.do("PUT", display, body{"card": []string{"nothing"}}), 422, "request.validation_failed")
	require.Contains(t, refusedFields(refused), "card.0")
	expect(t, w.boss.do("PUT", display, "{"), 400, "request.malformed")
	set := body{"icon": "meter", "card": []string{"volts", "relay"},
		"words":    body{"thing": body{"en": "Power meter", "zh-CN": "电表"}},
		"sections": []any{body{"title": body{"en": "Electricity"}, "properties": []string{"volts"}, "trend": true}},
		"services": body{"reboot": body{"confirm": true}}}
	expect(t, w.boss.do("PUT", display, set), 200, "")
	require.Equal(t, "meter", w.get(display).JSON["icon"])
	missing := "/products/" + uuid.NewString() + "/display"
	expect(t, w.boss.do("GET", missing, nil), 404, "product.not_found")
	expect(t, w.boss.do("PUT", missing, body{}), 404, "product.not_found")

	// Claim codes.
	claimPath := "/devices/" + gateway + "/claim-code"
	// The answer has a member "code", which expect reads as that of a problem.
	claim := func(in body) string {
		r := w.boss.do("POST", claimPath, in)
		require.Equal(t, 201, r.Status, "%s", r.Raw)
		return r.String("code")
	}
	first := claim(body{})
	code := claim(body{"expires_in_seconds": 3600})
	require.NotEqual(t, first, code)
	expect(t, w.boss.do("POST", claimPath, body{"expires_in_seconds": 1}), 422, "request.validation_failed")
	expect(t, w.boss.do("POST", claimPath, "{"), 400, "request.malformed")
	expect(t, w.boss.do("POST", "/devices/"+meter+"/claim-code", body{}), 409, "device.behind_gateway")
	expect(t, w.boss.do("POST", "/devices/"+uuid.NewString()+"/claim-code", body{}), 404, "device.not_found")
	expect(t, w.boss.do("DELETE", "/devices/"+uuid.NewString()+"/claim-code", nil), 404, "device.not_found")
	_, thing := w.thing("announced")
	w.e.Store.Client(w.f.ctx).Product.Update().SetProvisioning("activation_code").ExecX(w.f.ctx)
	expect(t, w.boss.do("POST", "/devices/"+thing+"/claim-code", body{}), 409, "product.not_preregistered")
	w.e.Store.Client(w.f.ctx).Product.Update().SetProvisioning("preregistered").ExecX(w.f.ctx)

	batch := expect(t, w.boss.do("POST", "/claim-codes", body{"device_ids": []string{spare}}), 201, "")
	spareCode := batch.JSON["items"].([]any)[0].(map[string]any)["code"].(string)
	r := expect(t, w.boss.do("POST", "/claim-codes", body{"device_ids": []string{spare, uuid.NewString()}}), 422, "request.validation_failed")
	require.Contains(t, refusedFields(r), "device_ids.1")
	expect(t, w.boss.do("DELETE", "/devices/"+spare+"/claim-code", nil), 204, "")

	// Wrong, replaced and revoked codes answer the same.
	for _, wrong := range []string{"00000-00000-00000-00000", first, spareCode} {
		expect(t, owner.do("POST", "/devices/bind", body{"activation_code": wrong}), 404, "device.activation_code_invalid")
	}
	bound := expect(t, owner.do("POST", "/devices/bind", body{"activation_code": code, "name": "Plant"}), 201, "")
	require.Equal(t, gateway, bound.String("id"))
	require.EqualValues(t, 1, bound.JSON["child_count"])
	expect(t, stranger.do("POST", "/devices/bind", body{"activation_code": code}), 404, "device.activation_code_invalid")
	expect(t, w.boss.do("POST", claimPath, body{}), 409, "device.already_bound")
	w.e.Store.Client(w.f.ctx).DeviceBinding.Create().SetDeviceID(uuid.MustParse(gateway)).SetUserID(memberID).
		SetRole("member").ExecX(w.f.ctx)

	// Values and an alarm, measured after the binding.
	time.Sleep(5 * time.Millisecond)
	at := time.Now().UTC().Truncate(time.Millisecond)
	w.report(meter, at, `{"volts":250,"relay":true}`)

	gatewayPath, meterPath := "/devices/"+gateway, "/devices/"+meter
	home := list(expect(t, owner.do("GET", "/devices", nil), 200, ""))
	require.Len(t, home, 1)
	require.EqualValues(t, 1, home[0]["active_alarms"])
	require.Equal(t, "critical", home[0]["alarm_severity"])

	children := list(expect(t, member.do("GET", gatewayPath+"/children", nil), 200, ""))
	require.Len(t, children, 1)
	require.Equal(t, "member", children[0]["binding_role"])
	require.Equal(t, gateway, children[0]["parent_id"])
	require.Len(t, children[0]["values"], 2)
	require.EqualValues(t, 1, children[0]["active_alarms"])

	detail := expect(t, owner.do("GET", meterPath, nil, "Accept-Language", "zh-CN"), 200, "")
	shown := detail.Object("display")
	require.Equal(t, "modbus_meter", shown["module"])
	require.Equal(t, "电表", shown["words"].(map[string]any)["thing"])
	require.Len(t, shown["sections"], 1)
	services := list(expect(t, owner.do("GET", meterPath+"/services", nil), 200, ""))
	require.Equal(t, true, services[0]["confirm"])
	require.Equal(t, "form", services[0]["widget"])
	expect(t, owner.do("GET", meterPath+"/shadow", nil), 200, "")

	window := "&to=" + at.Add(time.Minute).Format(time.RFC3339)
	history := expect(t, owner.do("GET", meterPath+"/history?property=volts"+window, nil), 200, "")
	require.Len(t, history.JSON["points"], 1)
	buckets := expect(t, member.do("GET", meterPath+"/history?property=volts&width=3600"+window, nil), 200, "")
	require.Len(t, buckets.JSON["buckets"], 1)
	for _, query := range []string{"", "?property=nothing", "?property=extra", "?property=volts&limit=2001",
		"?property=volts&width=1", "?property=volts&from=2000-01-01T00:00:00Z"} {
		expect(t, owner.do("GET", meterPath+"/history"+query, nil), 422, "request.validation_failed")
	}

	for _, path := range []string{"/alarms", "/alarms?active=true", gatewayPath + "/alarms", meterPath + "/alarms"} {
		require.Len(t, list(expect(t, member.do("GET", path, nil), 200, "")), 1, path)
	}
	require.Empty(t, list(expect(t, owner.do("GET", "/alarms?active=false", nil), 200, "")))
	require.Empty(t, list(expect(t, stranger.do("GET", "/alarms", nil), 200, "")))
	for _, path := range []string{"/alarms?limit=0", "/alarms?active=1", meterPath + "/alarms?limit=0", gatewayPath + "/children?limit=0"} {
		expect(t, owner.do("GET", path, nil), 422, "request.validation_failed")
	}
	alarm := list(expect(t, owner.do("GET", "/alarms", nil), 200, ""))[0]
	require.EqualValues(t, 250, alarm["value"])
	require.EqualValues(t, 240, alarm["threshold"])
	require.Equal(t, ">", alarm["comparison"])
	require.Equal(t, "Pump", alarm["device_name"])
	ack := "/alarms/" + alarm["id"].(string) + "/acknowledge"
	expect(t, stranger.do("POST", ack, nil), 404, "alarm.not_found")
	expect(t, member.do("POST", ack, nil), 403, "device.owner_required")
	done := expect(t, owner.do("POST", ack, nil), 200, "")
	require.Equal(t, "user", done.JSON["acknowledged_by"])
	expect(t, owner.do("POST", "/alarms/"+uuid.NewString()+"/acknowledge", nil), 404, "alarm.not_found")

	for _, path := range []string{"/children", "/history?property=volts", "/alarms", ""} {
		expect(t, stranger.do("GET", meterPath+path, nil), 404, "device.not_found")
	}
	expect(t, owner.do("DELETE", meterPath+"/binding", nil), 409, "device.bound_through_gateway")

	// Moving the meter away and unbinding the gateway end the access at once.
	expect(t, w.boss.do("PUT", meterPath+"/parent", body{"parent_id": spare, "address": "1"}), 200, "")
	for _, path := range []string{"/history?property=volts", "/alarms", ""} {
		expect(t, owner.do("GET", meterPath+path, nil), 404, "device.not_found")
	}
	expect(t, owner.do("POST", ack, nil), 404, "alarm.not_found")
	require.Empty(t, list(expect(t, owner.do("GET", "/alarms", nil), 200, "")))
	expect(t, w.boss.do("PUT", meterPath+"/parent", body{"parent_id": gateway, "address": "1"}), 200, "")
	expect(t, owner.do("GET", meterPath, nil), 200, "")
	expect(t, owner.do("DELETE", gatewayPath+"/binding", nil), 204, "")
	for _, who := range []app{owner, member} {
		expect(t, who.do("GET", meterPath, nil), 404, "device.not_found")
	}
	expect(t, w.boss.do("DELETE", "/alarm-rules/"+rule, nil), 204, "")
}

// A label comes in the language of the request.
func TestAppNamesByLanguage(t *testing.T) {
	w := newWorld(t, storetest.New(t), apitest.Options{})
	// The toy as its category makes it: no names of its own.
	kind, ok := category.Lookup("ai_toy")
	require.True(t, ok)
	w.db().Product.UpdateOne(w.product).SetThingModel(kind.ThingModel).ExecX(w.f.ctx)
	a, _ := w.parent("names@example.com")
	path := "/devices/" + w.bind(a, "cc:11")

	for language, want := range map[string]string{"zh-CN": "音量", "en-US": "Volume"} {
		properties := expect(t, a.do("GET", path, nil, "Accept-Language", language), 200, "").JSON["properties"].([]any)
		var got []any
		for _, p := range properties {
			if p := p.(map[string]any); p["id"] == "volume" {
				got = append(got, p["name"])
			}
		}
		require.Equal(t, []any{want}, got, language)
	}
}
