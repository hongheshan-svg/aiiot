package api_test

import (
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// What the first holder leaves behind: none of it may reach another.
const (
	leftName    = "Left-behind name"
	leftVolts   = "251.5"
	leftDesired = 77
)

// handover is a world in which one user has a gateway with a meter behind it and
// a meter of their own, both with a name, values, an alarm, a wanted value and a
// conversation, and another user has a gateway.
type handover struct {
	t           *testing.T
	w           *consoleWorld
	first, next app
	g, m, o, h  string
	keys        map[string]string
	firstUser   uuid.UUID
	beforeAll   time.Time
}

func newHandover(t *testing.T, s *store.Store) *handover {
	w := newConsole(t, s)
	anon := app{e: w.e, key: w.f.appKey}
	x := &handover{t: t, w: w, keys: map[string]string{}, beforeAll: time.Now().UTC().Add(-time.Hour)}
	r := register(t, anon, "first@example.com")
	x.first, x.firstUser = anon.as(r), uuid.MustParse(r.Object("user")["id"].(string))
	x.next = anon.as(register(t, anon, "next@example.com"))
	gateways := w.product(body{"name": "DTU", "category": "industrial_gateway"})
	meters := w.product(body{"name": "Meter", "category": "modbus_meter", "thing_model": json.RawMessage(meterModel)})
	expect(t, w.boss.do("POST", "/alarm-rules", body{"product_id": meters, "property": "volts",
		"comparison": ">", "threshold": 240, "severity": "critical"}), 201, "")
	enter := func(product, key string, more body) string {
		in := body{"product_id": product, "device_key": key}
		for k, v := range more {
			in[k] = v
		}
		id := w.register(in)
		x.keys[id] = key
		return id
	}
	x.g = enter(gateways, "g", nil)
	x.h = enter(gateways, "h", nil)
	x.m = enter(meters, "m", body{"parent_id": x.g, "address": "1"})
	x.o = enter(meters, "o", nil)
	x.claim(x.first, x.g)
	x.claim(x.first, x.o)
	x.claim(x.next, x.h)
	for _, id := range []string{x.m, x.o} {
		x.report(id, leftVolts)
		expect(t, x.first.do("PATCH", "/devices/"+id, body{"name": leftName}), 200, "")
		expect(t, x.first.do("PUT", "/devices/"+id+"/properties", body{"limit": leftDesired}), 200, "")
		alarms := list(expect(t, x.first.do("GET", "/devices/"+id+"/alarms", nil), 200, ""))
		require.Len(t, alarms, 1)
		expect(t, x.first.do("POST", "/alarms/"+alarms[0]["id"].(string)+"/acknowledge", nil), 200, "")
		w.e.Store.Client(w.f.ctx).ChatSession.Create().SetDeviceID(uuid.MustParse(id)).SetUserID(x.firstUser).SaveX(w.f.ctx)
	}
	return x
}

func (x *handover) claim(u app, id string) {
	x.t.Helper()
	r := x.w.boss.do("POST", "/devices/"+id+"/claim-code", body{})
	require.Equal(x.t, 201, r.Status, "%s", r.Raw)
	expect(x.t, u.do("POST", "/devices/bind", body{"activation_code": r.String("code")}), 201, "")
}

func (x *handover) report(id, volts string) {
	time.Sleep(5 * time.Millisecond)
	x.w.report(id, time.Now().UTC().Truncate(time.Millisecond), `{"volts":`+volts+`,"relay":true}`)
	time.Sleep(5 * time.Millisecond)
}

func (x *handover) move(id, parent, address string) {
	x.t.Helper()
	expect(x.t, x.w.boss.do("PUT", "/devices/"+id+"/parent",
		body{"parent_id": parent, "address": address, "confirm": x.keys[id]}), 200, "")
}

func (x *handover) end(how, id string) {
	x.t.Helper()
	expect(x.t, x.w.boss.do("POST", "/devices/"+id+"/"+how, body{"confirm": x.keys[id]}), 200, "")
}

func (x *handover) history(u app, id, extra string) []any {
	x.t.Helper()
	q := url.Values{"property": {"volts"}, "from": {x.beforeAll.Format(time.RFC3339)},
		"to": {time.Now().UTC().Add(time.Hour).Format(time.RFC3339)}}
	r := expect(x.t, u.do("GET", "/devices/"+id+"/history?"+q.Encode()+extra, nil), 200, "")
	points, _ := r.JSON["points"].([]any)
	buckets, _ := r.JSON["buckets"].([]any)
	return append(points, buckets...)
}

var idRE = regexp.MustCompile(`[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}`)

// withoutIDs is an answer without its random ids, which may hold any digits.
func withoutIDs(raw []byte) string { return idRE.ReplaceAllString(string(raw), "id") }

// nothing checks every read of a user for anything that values name, and that
// there is no alarm, value or conversation of the devices to be seen.
func (x *handover) nothing(u app, ids []string, values ...string) {
	t := x.t
	t.Helper()
	clean := func(path string) (int, string, map[string]any) {
		r := u.do("GET", path, nil)
		for _, v := range values {
			require.NotContains(t, withoutIDs(r.Raw), v, "GET %s", path)
		}
		return r.Status, string(r.Raw), r.JSON
	}
	empty := func(path string) {
		status, raw, out := clean(path)
		require.Equal(t, 200, status, "GET %s: %s", path, raw)
		require.Empty(t, out["items"], "GET %s", path)
	}
	// The lists hold other devices too: only the items of these count.
	of := func(path, key string) []map[string]any {
		var out []map[string]any
		for _, item := range list(expect(t, u.do("GET", path, nil), 200, "")) {
			if slices.Contains(ids, item[key].(string)) {
				raw, err := json.Marshal(item)
				require.NoError(t, err)
				for _, v := range values {
					require.NotContains(t, withoutIDs(raw), v, "GET %s", path)
				}
				out = append(out, item)
			}
		}
		return out
	}
	require.Empty(t, of("/alarms", "device_id"))
	for _, item := range of("/devices", "id") {
		require.EqualValues(t, 0, item["active_alarms"], "%v", item)
		require.Empty(t, item["values"], "%v", item)
	}
	for _, id := range ids {
		path := "/devices/" + id
		status, raw, detail := clean(path)
		require.Equal(t, 200, status, raw)
		require.EqualValues(t, 0, detail["active_alarms"], raw)
		require.Empty(t, detail["values"], raw)
		status, raw, shadow := clean(path + "/shadow")
		require.Equal(t, 200, status, raw)
		require.Empty(t, shadow["reported"], raw)
		require.Empty(t, shadow["desired"], raw)
		if key := x.keys[id]; key == "m" || key == "o" { // a gateway measures nothing
			require.Empty(t, x.history(u, id, ""), "history of %s", id)
			require.Empty(t, x.history(u, id, "&width=3600"), "buckets of %s", id)
		}
		empty(path + "/alarms")
		empty(path + "/sessions")
		clean(path + "/services")
		status, raw, _ = clean(path + "/children")
		require.Contains(t, []int{200, 404}, status, raw)
	}
}

// gone checks that the devices are not the user's at all.
func (x *handover) gone(u app, ids ...string) {
	x.t.Helper()
	for _, id := range ids {
		for _, path := range []string{"", "/shadow", "/alarms", "/sessions", "/history?property=volts"} {
			r := u.do("GET", "/devices/"+id+path, nil)
			require.Equal(x.t, 404, r.Status, "GET %s: %s", path, r.Raw)
		}
	}
	for _, a := range list(expect(x.t, u.do("GET", "/alarms", nil), 200, "")) {
		require.NotContains(x.t, ids, a["device_id"])
	}
}

// kept checks that the first user still has what was theirs of a device.
func (x *handover) kept(id string) {
	t := x.t
	t.Helper()
	detail := expect(t, x.first.do("GET", "/devices/"+id, nil), 200, "")
	require.Equal(t, leftName, detail.String("name"))
	require.EqualValues(t, 1, detail.JSON["active_alarms"])
	require.Len(t, x.history(x.first, id, ""), 1)
	require.Len(t, list(expect(t, x.first.do("GET", "/devices/"+id+"/alarms", nil), 200, "")), 1)
	require.Len(t, list(expect(t, x.first.do("GET", "/devices/"+id+"/sessions", nil), 200, "")), 1)
	shadow := expect(t, x.first.do("GET", "/devices/"+id+"/shadow", nil), 200, "")
	require.EqualValues(t, leftDesired, shadow.Object("desired")["limit"])
}

var handovers = map[string]func(x *handover){
	"the gateway is unbound and claimed by another": func(x *handover) {
		expect(x.t, x.first.do("DELETE", "/devices/"+x.g+"/binding", nil), 204, "")
		x.gone(x.first, x.g, x.m)
		x.claim(x.next, x.g)
		x.nothing(x.next, []string{x.g, x.m}, leftName, leftVolts)
		// What still holds is raised anew, for the new holder.
		x.report(x.m, "260")
		require.Len(x.t, list(x.next.do("GET", "/devices/"+x.m+"/alarms", nil)), 1)
		// The operator keeps the record.
		require.Equal(x.t, 2, x.w.e.Store.Client(x.w.f.ctx).Alarm.Query().CountX(x.w.f.ctx)-1)
	},
	"a device is unbound and claimed by another": func(x *handover) {
		expect(x.t, x.first.do("DELETE", "/devices/"+x.o+"/binding", nil), 204, "")
		x.gone(x.first, x.o)
		x.claim(x.next, x.o)
		x.nothing(x.next, []string{x.o}, leftName, leftVolts)
	},
	"moved behind another's gateway": func(x *handover) {
		x.move(x.o, x.h, "2")
		x.gone(x.first, x.o)
		x.nothing(x.next, []string{x.o}, leftName, leftVolts)
	},
	"moved from one user's gateway to another's": func(x *handover) {
		x.move(x.m, x.h, "2")
		x.gone(x.first, x.m)
		x.nothing(x.next, []string{x.m}, leftName, leftVolts)
	},
	"moved out from behind a gateway and claimed": func(x *handover) {
		x.move(x.m, "", "")
		x.gone(x.first, x.m)
		x.claim(x.next, x.m)
		x.nothing(x.next, []string{x.m}, leftName, leftVolts)
	},
	"moved out and back": func(x *handover) {
		x.move(x.m, "", "")
		x.move(x.m, x.g, "1")
		x.nothing(x.first, []string{x.m}, leftName, leftVolts)
	},
	"an old binding does not come back": func(x *handover) {
		x.move(x.o, x.h, "2")
		x.report(x.o, "261.5")
		expect(x.t, x.next.do("PATCH", "/devices/"+x.o, body{"name": "Somebody else's"}), 200, "")
		x.move(x.o, "", "")
		x.gone(x.first, x.o)
		x.gone(x.next, x.o)
		x.claim(x.first, x.o)
		x.nothing(x.first, []string{x.o}, "Somebody else's", "261.5")
	},
	"reset": func(x *handover) {
		x.end("reset", x.o)
		x.gone(x.first, x.o)
		x.claim(x.next, x.o)
		x.nothing(x.next, []string{x.o}, leftName, leftVolts)
	},
	"reset behind a gateway": func(x *handover) {
		x.end("reset", x.m)
		x.nothing(x.first, []string{x.m}, leftName, leftVolts)
	},
	"reset of a gateway": func(x *handover) {
		x.end("reset", x.g)
		x.gone(x.first, x.g, x.m)
		x.claim(x.next, x.g)
		x.nothing(x.next, []string{x.g, x.m}, leftName, leftVolts)
	},
	"deleted": func(x *handover) {
		x.end("delete", x.o)
		x.end("delete", x.m)
		x.gone(x.first, x.o, x.m)
		require.Empty(x.t, list(x.first.do("GET", "/alarms", nil)))
		x.nothing(x.first, []string{x.g}, leftName, leftVolts)
	},
	"the account is deleted": func(x *handover) {
		expect(x.t, x.first.do("DELETE", "/me", nil), 204, "")
		x.claim(x.next, x.g)
		x.claim(x.next, x.o)
		x.nothing(x.next, []string{x.g, x.m, x.o}, leftName, leftVolts)
	},
	"disabled and enabled between holders": func(x *handover) {
		expect(x.t, x.first.do("DELETE", "/devices/"+x.o+"/binding", nil), 204, "")
		expect(x.t, x.w.boss.do("PATCH", "/devices/"+x.o, body{"status": "disabled"}), 200, "")
		expect(x.t, x.w.boss.do("PATCH", "/devices/"+x.o, body{"status": "active"}), 200, "")
		x.claim(x.next, x.o)
		x.nothing(x.next, []string{x.o}, leftName, leftVolts)
	},
	// The holder stays: so does everything.
	"disabled and enabled while held": func(x *handover) {
		expect(x.t, x.w.boss.do("PATCH", "/devices/"+x.o, body{"status": "disabled"}), 200, "")
		expect(x.t, x.w.boss.do("PATCH", "/devices/"+x.o, body{"status": "active"}), 200, "")
		x.kept(x.o)
	},
	"moved behind the holder's own gateway": func(x *handover) {
		expect(x.t, x.w.boss.do("PUT", "/devices/"+x.o+"/parent", body{"parent_id": x.g, "address": "2"}), 200, "")
		x.kept(x.o)
	},
}

func TestAppHandover(t *testing.T) {
	parallel(t)
	for name, transition := range handovers {
		t.Run(name, func(t *testing.T) {
			storetest.Each(t, func(t *testing.T, s *store.Store) {
				x := newHandover(t, s)
				x.kept(x.o)
				x.kept(x.m)
				transition(x)
			})
		})
	}
}
