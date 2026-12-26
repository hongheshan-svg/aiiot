package api_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/auditlog"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

// watched is a console, a gateway toy and the capturing side of a gateway node.
type watched struct {
	*consoleWorld
	hub     *tap.Hub
	product string
	device  string
}

func newWatched(t *testing.T, s *store.Store, maximum time.Duration) *watched {
	t.Helper()
	w := &watched{consoleWorld: newConsoleWith(t, s, apitest.Options{MaxWatch: maximum})}
	w.product = w.consoleWorld.product(body{"name": "Toy", "category": "ai_toy", "protocol": "xiaozhi",
		"provisioning": "preregistered", "capabilities": []string{}})
	w.device = w.register(body{"product_id": w.product, "device_key": "a"})
	hub, err := tap.NewHub(w.e.Bus, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(hub.Close)
	w.hub = hub
	return w
}

// start begins a watch and returns its answer once it has ended.
func (w *watched) start(who admin, id string) <-chan apitest.Response {
	done := make(chan apitest.Response, 1)
	go func() { done <- who.do("GET", "/devices/"+id+"/messages", nil) }()
	return done
}

func (w *watched) capturing(id string) *tap.Watched {
	w.t.Helper()
	var out *tap.Watched
	require.Eventually(w.t, func() bool {
		out = w.hub.Watched(w.f.id, uuid.MustParse(id))
		return out != nil
	}, 5*time.Second, 5*time.Millisecond)
	return out
}

func (w *watched) claimCode(in body) string {
	w.t.Helper()
	r := w.boss.do("POST", "/devices/"+w.device+"/claim-code", in)
	require.Equal(w.t, 201, r.Status, "%s", r.Raw)
	return r.String("code")
}

// meter adds a gateway and a device of a product that can sit behind it, and
// returns both.
func (w *watched) meter() (gateway, meter string) {
	w.t.Helper()
	of := func(name, category string) string {
		return w.consoleWorld.product(body{"name": name, "category": category, "protocol": "dtu",
			"provisioning": "preregistered", "capabilities": []string{}})
	}
	return w.register(body{"product_id": of("Gateway", "industrial_gateway"), "device_key": "G1"}),
		w.register(body{"product_id": of("Meter", "modbus_meter"), "device_key": "M1"})
}

// say emits something with what was said in it.
func say(d *tap.Watched, name, said string) {
	d.Emit(tap.Entry{Direction: tap.Up, Kind: tap.KindText, Name: name,
		Body: map[string]any{"text": tap.Said(said)}})
}

func finished(t *testing.T, done <-chan apitest.Response) string {
	t.Helper()
	select {
	case r := <-done:
		require.Equal(t, 200, r.Status, "%s", r.Raw)
		require.Equal(t, "text/event-stream", r.Header.Get("Content-Type"))
		return string(r.Raw)
	case <-time.After(20 * time.Second):
		t.Fatal("the watch did not end")
		return ""
	}
}

func (w *watched) audits(action string) []map[string]any {
	w.t.Helper()
	rows, err := w.e.Store.Client(w.f.ctx).AuditLog.Query().Where(auditlog.Action(action)).All(w.f.ctx)
	require.NoError(w.t, err)
	var out []map[string]any
	for _, r := range rows {
		out = append(out, r.Detail)
	}
	return out
}

func (w *watched) grant(account string, permissions ...string) {
	w.t.Helper()
	for _, a := range entries(w.get("/accounts")) {
		if a["username"] == account {
			expect(w.t, w.boss.do("PATCH", "/accounts/"+a["id"].(string), body{"grants": append([]string{}, permissions...)}), 200, "")
			return
		}
	}
	w.t.Fatal("no account " + account)
}

func (w *watched) account(name string) string {
	w.t.Helper()
	for _, a := range entries(w.get("/accounts")) {
		if a["username"] == name {
			return a["id"].(string)
		}
	}
	w.t.Fatal("no account " + name)
	return ""
}

// What was said is hidden from who may not read conversations, and shown, with
// an entry in the audit log, to who may. Both watch at the same time.
func TestWatchContentAndAudit(t *testing.T) {
	parallel(t)
	w := newWatched(t, storetest.New(t), 2*time.Second)
	w.grant("boss", "conversation.read")

	full, hidden := w.start(w.boss, w.device), w.start(w.ops, w.device)
	require.Eventually(t, func() bool { return len(w.audits("device.watch.start")) == 2 }, 5*time.Second, 10*time.Millisecond)
	d := w.capturing(w.device)
	time.Sleep(200 * time.Millisecond) // both have asked
	say(d, "stt", "my secret story")
	got := finished(t, full)
	require.Contains(t, got, `"content":true`)
	require.Contains(t, got, "my secret story")
	require.Contains(t, got, `"reason":"expired"`)
	got = finished(t, hidden)
	require.Contains(t, got, `"content":false`)
	require.Contains(t, got, "[15 characters]")
	require.NotContains(t, got, "story")

	require.Len(t, w.audits("conversation.read"), 1)
	ends := w.audits("device.watch.end")
	require.Len(t, ends, 2)
	for _, e := range ends {
		require.Equal(t, "expired", e["reason"])
		require.NotEmpty(t, e["from"])
		require.NotEmpty(t, e["to"])
		require.Contains(t, e, "content")
	}
}

// A watch ends at once when the device changes hands or the account loses what
// it needs, and nothing captured afterwards is sent.
func TestWatchEndsAtOnce(t *testing.T) {
	parallel(t)
	claim := func(w *watched) {
		code := w.claimCode(body{})
		user, err := w.e.Store.Client(w.f.ctx).EndUser.Create().SetPhone("+8613800138000").Save(w.f.ctx)
		require.NoError(w.t, err)
		_, err = device.New(w.e.Store, w.e.KV, device.Options{Now: w.e.Clock.Now}).Bind(w.f.ctx, code, user.ID, "")
		require.NoError(w.t, err)
	}
	for name, c := range map[string]struct {
		reason        string
		before, after func(w *watched)
		content       bool
	}{
		"bound by an app user": {reason: "device_changed", after: claim},
		"reset": {reason: "device_changed", after: func(w *watched) {
			expect(w.t, w.boss.do("POST", "/devices/"+w.device+"/reset", body{}), 200, "")
		}},
		"put behind a gateway": {reason: "device_changed",
			before: func(w *watched) { _, w.device = w.meter() },
			after: func(w *watched) {
				var g string
				for _, d := range entries(w.get("/devices?q=G1")) {
					g = d["id"].(string)
				}
				expect(w.t, w.boss.do("PUT", "/devices/"+w.device+"/parent", body{"parent_id": g, "address": "1"}), 200, "")
			}},
		"deleted": {reason: "device_gone", after: func(w *watched) {
			expect(w.t, w.boss.do("POST", "/devices/"+w.device+"/delete", body{}), 200, "")
		}},
		"account disabled": {reason: "permission", after: func(w *watched) {
			expect(w.t, w.boss.do("PATCH", "/accounts/"+w.account("ops"), body{"status": "disabled"}), 200, "")
		}},
		"role lowered": {reason: "permission", after: func(w *watched) {
			expect(w.t, w.boss.do("PATCH", "/accounts/"+w.account("ops"), body{"role": "viewer"}), 200, "")
		}},
		"conversation permission withdrawn": {reason: "permission", content: true,
			before: func(w *watched) { w.grant("ops", "conversation.read") },
			after:  func(w *watched) { w.grant("ops") }},
		"signed out": {reason: "permission", after: func(w *watched) {
			expect(w.t, w.boss.do("PUT", "/accounts/"+w.account("ops")+"/password",
				body{"password": "another-password-9"}), 204, "")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			parallel(t)
			w := newWatched(t, storetest.New(t), 15*time.Second)
			w.e.Secret("another-password-9")
			who := w.ops
			if c.before != nil {
				c.before(w)
			}
			done := w.start(who, w.device)
			d := w.capturing(w.device)
			say(d, "before", "first")
			time.Sleep(500 * time.Millisecond)
			c.after(w)
			say(d, "after", "second")
			got := finished(t, done)
			require.Contains(t, got, `"name":"before"`)
			require.NotContains(t, got, `"name":"after"`)
			require.Contains(t, got, `"reason":"`+c.reason+`"`)
			// The gateway node lets go of it.
			require.Eventually(t, func() bool { return w.hub.Watched(w.f.id, uuid.MustParse(w.device)) == nil },
				5*time.Second, 10*time.Millisecond)
		})
	}
}

// Who may watch what, and how often at once.
func TestWatchAccessAndLimits(t *testing.T) {
	parallel(t)
	w := newWatched(t, storetest.New(t), 3*time.Second)
	path := "/devices/" + w.device + "/messages"
	expect(t, w.eye.do("GET", path, nil), 403, "admin.permission_denied")
	expect(t, w.stranger.do("GET", path, nil), 404, "device.not_found")
	expect(t, admin{e: w.e}.do("GET", path, nil), 401, "auth.token_invalid")
	expect(t, w.boss.do("GET", "/devices/"+uuid.NewString()+"/messages", nil), 404, "device.not_found")

	g, child := w.meter()
	expect(t, w.boss.do("PUT", "/devices/"+child+"/parent", body{"parent_id": g, "address": "2"}), 200, "")
	expect(t, w.boss.do("GET", "/devices/"+child+"/messages", nil), 409, "device.behind_gateway")

	// Three at a time for a device, whoever asks.
	running := []<-chan apitest.Response{w.start(w.ops, w.device), w.start(w.ops, w.device), w.start(w.boss, w.device)}
	require.Eventually(t, func() bool { return len(w.audits("device.watch.start")) == 3 }, 5*time.Second, 10*time.Millisecond)
	expect(t, w.boss.do("GET", path, nil), 429, "device.watch_limit")
	// And for an account.
	running = append(running, w.start(w.ops, g))
	require.Eventually(t, func() bool { return len(w.audits("device.watch.start")) == 4 }, 5*time.Second, 10*time.Millisecond)
	expect(t, w.ops.do("GET", "/devices/"+g+"/messages", nil), 429, "device.watch_limit")
	for _, done := range running {
		finished(t, done)
	}
	// What has ended counts no more.
	finished(t, w.start(w.ops, w.device))
}

// A reader that does not keep up loses the oldest and is told how many.
func TestWatchSkipped(t *testing.T) {
	parallel(t)
	w := newWatched(t, storetest.New(t), 2*time.Second)
	done := w.start(w.ops, w.device)
	d := w.capturing(w.device)
	for range 5000 {
		d.Emit(tap.Entry{Kind: tap.KindControl, Name: "many"})
	}
	got := finished(t, done)
	require.Contains(t, got, "event: skipped")
	require.Less(t, strings.Count(got, `"name":"many"`), 5000)
}

// The device list says whether a device is bound, and the device what became of
// its claim code, never the code.
func TestBoundAndClaimCode(t *testing.T) {
	parallel(t)
	w := newWatched(t, storetest.New(t), time.Second)
	other := w.register(body{"product_id": w.product, "device_key": "b"})
	state := func() any { return w.get("/devices/" + w.device).JSON["claim_code"] }
	require.Nil(t, state())
	code := w.claimCode(body{"expires_in_seconds": 60})
	r := w.get("/devices/" + w.device)
	require.Equal(t, "active", r.Object("claim_code")["state"])
	require.NotEmpty(t, r.Object("claim_code")["expires_at"])
	require.NotContains(t, string(r.Raw), code)
	w.e.Clock.Advance(2 * time.Minute)
	require.Equal(t, "expired", state().(map[string]any)["state"])
	expect(t, w.boss.do("DELETE", "/devices/"+w.device+"/claim-code", nil), 204, "")
	require.Equal(t, "revoked", state().(map[string]any)["state"])
	code = w.claimCode(body{})
	user, err := w.e.Store.Client(w.f.ctx).EndUser.Create().SetPhone("+8613800138000").Save(w.f.ctx)
	require.NoError(t, err)
	_, err = device.New(w.e.Store, w.e.KV, device.Options{Now: w.e.Clock.Now}).Bind(w.f.ctx, code, user.ID, "")
	require.NoError(t, err)
	require.Equal(t, "used", state().(map[string]any)["state"])

	ids := func(query string) []string {
		var out []string
		for _, d := range entries(w.get("/devices?" + query)) {
			out = append(out, d["id"].(string))
			require.Equal(t, d["id"] == w.device, d["bound"])
		}
		return out
	}
	require.Equal(t, []string{w.device}, ids("bound=true"))
	require.Equal(t, []string{other}, ids("bound=false"))
	require.Len(t, ids(""), 2)
}

// Provokes what the contract says of watching, for TestResponsesMatchTheContracts.
func messageScenario(t *testing.T, s *store.Store) {
	w := newWatched(t, s, 500*time.Millisecond)
	g, child := w.meter()
	expect(t, w.boss.do("PUT", "/devices/"+child+"/parent", body{"parent_id": g, "address": "2"}), 200, "")
	expect(t, w.boss.do("GET", "/devices/"+child+"/messages", nil), 409, "device.behind_gateway")

	done := w.start(w.boss, w.device)
	d := w.capturing(w.device)
	time.Sleep(100 * time.Millisecond)
	d.Emit(tap.Entry{Direction: tap.Up, Transport: "tcp", Kind: tap.KindFrame, Name: "frame", Size: 8, Sub: "1",
		Hex: "0103", Audio: &tap.Audio{Frames: 1, Bytes: 2, DurationMS: 60}, Body: map[string]any{"unit": 1}})
	for range 2000 {
		d.Emit(tap.Entry{Kind: tap.KindControl})
	}
	finished(t, done)

	running := []<-chan apitest.Response{w.start(w.ops, w.device), w.start(w.ops, w.device), w.start(w.ops, w.device)}
	require.Eventually(t, func() bool { return len(w.audits("device.watch.start")) == 4 }, 5*time.Second, 10*time.Millisecond)
	expect(t, w.boss.do("GET", "/devices/"+w.device+"/messages", nil), 429, "device.watch_limit")
	for _, done := range running {
		finished(t, done)
	}
}

// Nothing said to the toy of a disabled account is stored, so none of it is
// shown: from the moment of the disabling, whatever the watcher may read, and
// again once the account is enabled.
func TestWatchOwnerDisabled(t *testing.T) {
	parallel(t)
	w := newWatched(t, storetest.New(t), 6*time.Second)
	w.grant("boss", "conversation.read")
	code := w.claimCode(body{})
	user, err := w.e.Store.Client(w.f.ctx).EndUser.Create().SetPhone("+8613800138000").Save(w.f.ctx)
	require.NoError(t, err)
	_, err = device.New(w.e.Store, w.e.KV, device.Options{Now: w.e.Clock.Now}).Bind(w.f.ctx, code, user.ID, "")
	require.NoError(t, err)
	status := func(s string) {
		expect(t, w.boss.do("PATCH", "/app-users/"+user.ID.String(), body{"status": s}), 200, "")
	}

	done := w.start(w.boss, w.device)
	d := w.capturing(w.device)
	time.Sleep(200 * time.Millisecond)
	say(d, "one", "before the disabling")
	time.Sleep(600 * time.Millisecond)
	status("disabled")
	say(d, "two", "while disabled")
	time.Sleep(2 * time.Second)
	status("active")
	time.Sleep(1500 * time.Millisecond)
	say(d, "three", "enabled again")
	got := finished(t, done)
	require.Contains(t, got, "before the disabling")
	require.NotContains(t, got, "while disabled")
	require.Contains(t, got, `"name":"two"`)
	require.Contains(t, got, `"content":false,"withheld":"owner_disabled"`)
	require.Contains(t, got, "enabled again")
}
