package api_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/adminapi"
	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/credential"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/serviceconf"
)

func TestOverview(t *testing.T)        { storetest.Each(t, overviewScenario) }
func TestAuditLog(t *testing.T)        { storetest.Each(t, auditScenario) }
func TestConsoleAppUsers(t *testing.T) { storetest.Each(t, appUserScenario) }
func TestConversations(t *testing.T)   { storetest.Each(t, conversationScenario) }
func TestBrandSettings(t *testing.T)   { storetest.Each(t, brandScenario) }
func TestVendorCredentials(t *testing.T) {
	parallel(t)
	storetest.Each(t, credentialScenario)
}
func TestAgentTemplates(t *testing.T) { storetest.Each(t, characterScenario) }
func TestUsage(t *testing.T)          { storetest.Each(t, usageScenario) }

// checkStandIn stands for the check that cmd/aiiotd makes with the providers,
// which this package may not import: it refuses a provider it does not know and
// a setting called "broken".
func checkStandIn(_ context.Context, in adminapi.CredentialCheck) error {
	if !slices.Contains([]string{"openai_compat", "anthropic", "doubao", "fake", "smtp", "mail_login", "voiceprint"}, in.Provider) {
		return &iam.Invalid{Field: "provider", Reason: iam.NotAllowed}
	}
	if _, broken := in.Config["broken"]; broken {
		return &iam.Invalid{Field: "config", Reason: iam.InvalidFormat}
	}
	return nil
}

// credentialOptions seals and opens secrets as cmd/aiiotd does.
func credentialOptions() apitest.Options {
	return apitest.Options{CheckCredential: checkStandIn, SealCredential: func(s *crypto.Sealer) func(uuid.UUID, uuid.UUID, string) ([]byte, error) {
		return func(tenant, id uuid.UUID, secret string) ([]byte, error) {
			return credential.SealFor(s, tenant, id, secret)
		}
	}, CloneVendors: voice.CloneOpener(provider.Env{}), OpenSecret: func(s *crypto.Sealer) serviceconf.Opener {
		return func(r *ent.ProviderCredential) (string, error) {
			return credential.OpenFor(s, serviceconf.Owner(r), r.ID, r.Secret)
		}
	}}
}

// user creates an app user of the tenant of the world.
func (w *consoleWorld) user(phone, email string) *ent.EndUser {
	w.t.Helper()
	c := w.e.Store.Client(w.f.ctx).EndUser.Create().SetNickname("Parent")
	if phone != "" {
		c.SetPhone(phone)
	}
	if email != "" {
		c.SetEmail(email)
	}
	return c.SaveX(w.f.ctx)
}

func (w *consoleWorld) bind(u *ent.EndUser, device string, role devicebinding.Role) {
	w.t.Helper()
	w.e.Store.Client(w.f.ctx).DeviceBinding.Create().SetUserID(u.ID).SetDeviceID(uuid.MustParse(device)).SetRole(role).ExecX(w.f.ctx)
}

func object(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	require.True(t, ok, "%v", v)
	return m
}

func overviewScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	empty := w.get("/overview")
	require.EqualValues(t, 0, empty.Object("devices")["total"])
	require.Empty(t, empty.JSON["products"])

	product, first := w.thing("one")
	_, second := w.thing("two")
	bare := w.product(body{"name": "Zed", "category": "modbus_meter"})
	c := w.e.Store.Client(w.f.ctx)
	now := time.Now().UTC().Truncate(time.Microsecond)
	c.Device.UpdateOneID(uuid.MustParse(first)).SetOnline(true).SetConnectionID("x").SetActivatedAt(now).ExecX(w.f.ctx)
	// Older than what counts as new.
	c.Device.Create().SetProductID(uuid.MustParse(product)).SetDeviceKey("old").SetStatus(entdevice.StatusActive).
		SetActivatedAt(now).SetCreatedAt(now.Add(-8 * 24 * time.Hour)).ExecX(w.f.ctx)
	for i, severity := range []alarm.Severity{alarm.SeverityWarning, alarm.SeverityCritical, alarm.SeverityCritical} {
		device := first
		if i == 2 {
			device = second
		}
		c.Alarm.Create().SetDeviceID(uuid.MustParse(device)).SetProperty([]string{"a", "b", "c"}[i]).SetSeverity(severity).
			SetActive(true).SetValue(1).SetCount(1).SetFirstAt(now).SetLastAt(now).ExecX(w.f.ctx)
	}
	c.Alarm.Create().SetDeviceID(uuid.MustParse(first)).SetProperty("d").SetSeverity(alarm.SeverityInfo).SetActive(false).
		SetValue(1).SetCount(1).SetFirstAt(now).SetLastAt(now).ExecX(w.f.ctx)

	r := w.get("/overview")
	require.Equal(t, map[string]any{"total": 3.0, "activated": 2.0, "online": 1.0, "added_last_7_days": 2.0}, r.Object("devices"))
	require.Equal(t, map[string]any{"info": 0.0, "warning": 1.0, "critical": 2.0}, r.Object("active_alarms"))
	products := r.JSON["products"].([]any)
	require.Len(t, products, 3)
	for _, v := range products {
		p := object(t, v)
		switch p["product_id"] {
		case product:
			require.EqualValues(t, 2, object(t, p["devices"])["total"])
			require.EqualValues(t, 1, object(t, p["active_alarms"])["critical"])
		case bare:
			require.EqualValues(t, 0, object(t, p["devices"])["total"])
		}
	}
	categories := r.JSON["categories"].([]any)
	require.Len(t, categories, 2)
	require.Equal(t, "generic", object(t, categories[0])["category"])
	require.EqualValues(t, 3, object(t, object(t, categories[0])["devices"])["total"])

	other := expect(t, w.stranger.do("GET", "/overview", nil), 200, "")
	require.EqualValues(t, 0, other.Object("devices")["total"])
	require.EqualValues(t, 0, other.Object("active_alarms")["critical"])
}

func auditScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	id := w.product(body{"name": "A", "category": "modbus_meter"})
	expect(t, w.boss.do("PATCH", "/products/"+id, body{"name": "B"}), 200, "")
	all := w.get("/audit-logs")
	require.NotEmpty(t, entries(all))
	// Newest first.
	require.Equal(t, "product.update", entries(all)[0]["action"])
	require.Equal(t, "boss", entries(all)[0]["actor_name"])
	require.Equal(t, id, entries(all)[0]["target_id"])

	one := w.get("/audit-logs?action=product.create&target_type=product&target_id=" + id + "&actor_type=admin&outcome=success")
	require.Len(t, entries(one), 1)
	actor := entries(one)[0]["actor_id"].(string)
	require.NotEmpty(t, entries(w.get("/audit-logs?actor_id="+actor)))
	require.Empty(t, entries(w.get("/audit-logs?actor_id="+uuid.NewString())))
	require.Empty(t, entries(w.get("/audit-logs?outcome=failure&action=product.create")))
	require.Empty(t, entries(w.get("/audit-logs?from=2999-01-01T00:00:00Z")))
	require.Empty(t, entries(w.get("/audit-logs?to=2000-01-01T00:00:00Z")))
	require.NotEmpty(t, entries(w.get("/audit-logs?from=2000-01-01T00:00:00Z")))
	expect(t, w.boss.do("GET", "/audit-logs?outcome=maybe", nil), 422, "request.validation_failed")

	page := w.get("/audit-logs?limit=1")
	require.Len(t, entries(page), 1)
	next := w.get("/audit-logs?limit=1&cursor=" + page.String("next_cursor"))
	require.NotEqual(t, entries(page)[0]["id"], entries(next)[0]["id"])
	expect(t, w.boss.do("GET", "/audit-logs?limit=1&action=x&cursor="+page.String("next_cursor"), nil), 422, "request.validation_failed")

	for _, e := range entries(expect(t, w.stranger.do("GET", "/audit-logs", nil), 200, "")) {
		require.NotEqual(t, id, e["target_id"])
		require.NotEqual(t, actor, e["actor_id"])
	}
}

func appUserScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	// Made-up contacts.
	const phone, email = "+15005550006", "parent@example.com"
	a := app{e: w.e, key: w.f.appKey}
	in := register(t, a, email)
	signedIn := a.as(in)
	mail := signedIn.do("GET", "/me", nil).String("id")
	byPhone := w.user(phone, "")
	gone := w.user("", "gone@example.com")
	w.e.Store.Client(w.f.ctx).EndUser.UpdateOne(gone).SetStatus("deleted").ClearEmail().ExecX(w.f.ctx)
	_, device := w.thing("toy")
	w.bind(byPhone, device, devicebinding.RoleOwner)

	list := w.ops.do("GET", "/app-users", nil)
	expect(t, list, 200, "")
	require.Len(t, entries(list), 2)
	require.NotContains(t, string(list.Raw), phone)
	require.NotContains(t, string(list.Raw), email)
	require.NotContains(t, string(list.Raw), "password")

	one := w.get("/app-users/" + byPhone.ID.String())
	require.Equal(t, "********0006", one.String("phone"))
	require.Nil(t, one.JSON["disabled_at"])
	require.Nil(t, one.JSON["email"])
	require.EqualValues(t, 1, one.JSON["device_count"])
	require.Equal(t, "p***@example.com", w.get("/app-users/"+mail).String("email"))
	devices := w.get("/app-users/" + byPhone.ID.String() + "/devices")
	require.Equal(t, "owner", entries(devices)[0]["role"])
	require.Equal(t, device, object(t, entries(devices)[0]["device"])["id"])

	page := w.get("/app-users?limit=1")
	require.Len(t, entries(page), 1)
	expect(t, w.boss.do("GET", "/app-users/"+mail+"/devices?limit=0", nil), 422, "request.validation_failed")
	require.Len(t, entries(w.get("/app-users?limit=1&cursor="+page.String("next_cursor"))), 1)

	// A contact is found by its whole value only, and is sent in the body.
	lookup := func(by admin, in body) apitest.Response { return by.do("POST", "/app-users/lookup", in) }
	for _, in := range []body{{"phone": phone}, {"email": email}, {"email": " Parent@EXAMPLE.com"}} {
		r := expect(t, lookup(w.ops, in), 200, "")
		require.Len(t, entries(r), 1, "%v", in)
		require.Empty(t, r.String("next_cursor"))
		require.NotContains(t, string(r.Raw), phone)
		require.NotContains(t, string(r.Raw), email)
	}
	for _, in := range []body{{"phone": "+1500555000"}, {"phone": "15005550006"}, {"phone": "0006"}, {"email": "parent"},
		{"email": "@example.com"}, {"email": "arent@example.com"}, {"email": "%"}, {"email": " "}} {
		require.Empty(t, entries(expect(t, lookup(w.boss, in), 200, "")), "%v", in)
	}
	for _, in := range []body{{}, {"phone": phone, "email": email}, {"phone": ""}, {"email": strings.Repeat("x", 255)}} {
		r := expect(t, lookup(w.boss, in), 422, "request.validation_failed")
		require.NotContains(t, string(r.Raw), phone)
		require.NotContains(t, string(r.Raw), email)
	}
	require.Empty(t, entries(expect(t, lookup(w.stranger, body{"phone": phone}), 200, "")))
	expect(t, lookup(w.eye, body{"phone": phone}), 403, "admin.permission_denied")
	expect(t, w.eye.do("GET", "/app-users", nil), 403, "admin.permission_denied")
	log := w.get("/audit-logs?limit=100")
	for _, value := range []string{phone, email} {
		require.NotContains(t, string(log.Raw), value)
		require.NotContains(t, w.e.Log(), value)
	}

	for _, path := range []string{"/app-users/" + gone.ID.String(), "/app-users/" + uuid.NewString(),
		"/app-users/" + gone.ID.String() + "/devices"} {
		expect(t, w.boss.do("GET", path, nil), 404, "app_user.not_found")
	}
	expect(t, w.boss.do("PATCH", "/app-users/"+gone.ID.String(), body{"status": "active"}), 404, "app_user.not_found")
	expect(t, w.stranger.do("GET", "/app-users/"+mail, nil), 404, "app_user.not_found")
	expect(t, w.stranger.do("PATCH", "/app-users/"+mail, body{"status": "disabled"}), 404, "app_user.not_found")
	expect(t, w.stranger.do("GET", "/app-users/"+mail+"/devices", nil), 404, "app_user.not_found")
	require.Empty(t, entries(expect(t, w.stranger.do("GET", "/app-users", nil), 200, "")))
	expect(t, w.boss.do("PATCH", "/app-users/"+mail, body{"status": "deleted"}), 422, "request.validation_failed")

	// Disabled: the token stops working, and the refresh token for good.
	off := expect(t, w.ops.do("PATCH", "/app-users/"+mail, body{"status": "disabled"}), 200, "")
	require.Equal(t, "disabled", off.String("status"))
	require.NotEmpty(t, off.String("disabled_at"))
	disabled := func() bool {
		yes, err := iam.UserDisabled(w.f.ctx, w.e.Store.Client(w.f.ctx), uuid.MustParse(mail))
		require.NoError(t, err)
		return yes
	}
	require.True(t, disabled())
	again := expect(t, w.ops.do("PATCH", "/app-users/"+mail, body{"status": "disabled"}), 200, "")
	require.Equal(t, off.String("disabled_at"), again.String("disabled_at"))
	expect(t, signedIn.do("GET", "/me", nil), 403, "auth.account_disabled")
	require.Len(t, entries(w.get("/app-users?status=disabled")), 1)
	// As if a sign-in had overlapped the disabling and left a live token.
	w.e.Store.Client(w.f.ctx).RefreshToken.Update().ClearRevokedAt().ExecX(w.f.ctx)
	on := expect(t, w.ops.do("PATCH", "/app-users/"+mail, body{"status": "active"}), 200, "")
	require.Equal(t, "active", on.String("status"))
	require.Nil(t, on.JSON["disabled_at"])
	require.False(t, disabled())
	expect(t, a.do("POST", "/auth/refresh", body{"refresh_token": in.String("refresh_token")}), 401, "auth.refresh_token_invalid")
	expect(t, a.do("POST", "/auth/email/login", body{"email": email, "password": userPassword}), 200, "")
	require.Len(t, entries(w.get("/audit-logs?action=app_user.disable&target_id="+mail)), 2)
	require.Len(t, entries(w.get("/audit-logs?action=app_user.enable&target_id="+mail)), 1)
}

func conversationScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	_, device := w.thing("toy")
	owner, earlier := w.user("", "owner@example.com"), w.user("", "earlier@example.com")
	w.bind(owner, device, devicebinding.RoleOwner)
	c := w.e.Store.Client(w.f.ctx)
	session := func(user *ent.EndUser) *ent.ChatSession {
		q := c.ChatSession.Create().SetDeviceID(uuid.MustParse(device)).SetSummary("secret summary")
		if user != nil {
			q.SetUserID(user.ID)
		}
		return q.SaveX(w.f.ctx)
	}
	first, second := session(owner), session(owner)
	// What an earlier owner, or nobody, said is shown to no one.
	hidden, ownerless := session(earlier), session(nil)
	say := func(role chatmessage.Role, text string) {
		c.ChatMessage.Create().SetSessionID(first.ID).SetRole(role).SetText(text).SetAudioKey("audio/a.wav").ExecX(w.f.ctx)
	}
	say(chatmessage.RoleUser, "tell me a story")
	say(chatmessage.RoleTool, "tool output")
	say(chatmessage.RoleAssistant, "once upon a time")

	// No role alone can read.
	root := w.platform()
	for _, who := range []admin{w.boss, w.ops, w.eye, root} {
		expect(t, who.do("GET", "/conversations?device_id="+device, nil), 403, "admin.permission_denied")
		expect(t, who.do("GET", "/conversations/"+first.ID.String()+"/messages", nil), 403, "admin.permission_denied")
	}
	id := func(a admin) string { return expect(t, a.do("GET", "/me", nil), 200, "").String("id") }
	grant := func(by admin, to string, codes ...string) apitest.Response {
		return by.do("PATCH", "/accounts/"+to, body{"grants": append([]string{}, codes...)})
	}
	eye, boss := id(w.eye), id(w.boss)

	// A tenant administrator grants in their own tenant, and only what can be.
	expect(t, grant(w.stranger, eye, "conversation.read"), 404, "account.not_found")
	expect(t, grant(w.boss, id(w.stranger), "conversation.read"), 404, "account.not_found")
	for _, code := range []string{"tenant.manage", "account.manage", "nonsense"} {
		expect(t, grant(w.boss, eye, code), 422, "request.validation_failed")
	}
	expect(t, grant(w.boss, eye, "conversation.read", "conversation.read"), 422, "request.validation_failed")
	expect(t, grant(w.ops, eye, "conversation.read"), 403, "admin.permission_denied")
	expect(t, grant(w.eye, eye, "conversation.read"), 403, "admin.permission_denied")

	granted := expect(t, grant(w.boss, eye, "conversation.read"), 200, "")
	require.Equal(t, []any{"conversation.read"}, granted.JSON["grants"])
	require.Contains(t, granted.JSON["permissions"], "conversation.read")
	// At once, with the token from before.
	expect(t, w.eye.do("GET", "/conversations?device_id="+device, nil), 200, "")
	require.Contains(t, w.eye.do("GET", "/me", nil).JSON["permissions"], "conversation.read")
	require.Contains(t, w.eye.do("GET", "/context", nil).JSON["permissions"], "conversation.read")
	_, again := signIn(t, w.e, "eye")
	require.Contains(t, again.Object("account")["permissions"], "conversation.read")
	expect(t, grant(w.boss, eye), 200, "")
	expect(t, w.eye.do("GET", "/conversations?device_id="+device, nil), 403, "admin.permission_denied")
	require.NotContains(t, w.eye.do("GET", "/me", nil).JSON["permissions"], "conversation.read")
	for _, action := range []string{"account.grant", "account.revoke"} {
		log := entries(w.get("/audit-logs?action=" + action + "&target_id=" + eye))
		require.Len(t, log, 1, action)
		require.Equal(t, boss, log[0]["actor_id"])
		require.Contains(t, log[0]["detail"], "permission")
	}

	// A platform administrator needs the grant too, and may give it anywhere.
	expect(t, root.do("GET", "/conversations?device_id="+device, nil), 403, "admin.permission_denied")
	expect(t, grant(root.without(), id(root.without()), "conversation.read"), 200, "")
	expect(t, root.do("GET", "/conversations?device_id="+device, nil), 200, "")
	expect(t, grant(root, eye, "conversation.read"), 200, "")
	expect(t, grant(root, eye), 200, "")
	// Administrators of a tenant may give it to themselves.
	expect(t, grant(w.boss, boss, "conversation.read"), 200, "")
	expect(t, grant(w.stranger, id(w.stranger), "conversation.read"), 200, "")
	expect(t, w.boss.do("PATCH", "/accounts/"+boss, body{"role": "viewer"}), 409, "account.self_change_not_allowed")

	list := w.get("/conversations?device_id=" + device)
	require.Equal(t, []any{second.ID.String(), first.ID.String()}, field(entries(list), "id"))
	require.NotContains(t, string(list.Raw), "summary")
	page := w.get("/conversations?limit=1&user_id=" + owner.ID.String())
	require.Equal(t, []any{first.ID.String()},
		field(entries(w.get("/conversations?limit=1&user_id="+owner.ID.String()+"&cursor="+page.String("next_cursor"))), "id"))
	require.Empty(t, entries(w.get("/conversations?user_id="+earlier.ID.String())))
	for _, x := range []*ent.ChatSession{hidden, ownerless} {
		expect(t, w.boss.do("GET", "/conversations/"+x.ID.String(), nil), 404, "chat.session_not_found")
		expect(t, w.boss.do("GET", "/conversations/"+x.ID.String()+"/messages", nil), 404, "chat.session_not_found")
	}
	path := "/conversations/" + first.ID.String()
	require.Equal(t, device, w.get(path).String("device_id"))

	reads := func() []map[string]any { return entries(w.get("/audit-logs?action=conversation.read")) }
	require.Empty(t, reads(), "reading what is not content leaves no entry")
	messages := w.get(path + "/messages?limit=2")
	require.Equal(t, []any{"tell me a story", ""}, field(entries(messages), "text"))
	require.NotContains(t, string(messages.Raw), "audio")
	require.Len(t, reads(), 1)
	require.Equal(t, first.ID.String(), reads()[0]["target_id"])
	expect(t, w.boss.do("GET", path+"/messages?limit=0", nil), 422, "request.validation_failed")
	require.Equal(t, "boss", reads()[0]["actor_name"])
	rest := w.get(path + "/messages?limit=2&cursor=" + messages.String("next_cursor"))
	require.Equal(t, []any{"once upon a time"}, field(entries(rest), "text"))
	require.Len(t, reads(), 2)

	for _, p := range []string{path, path + "/messages"} {
		expect(t, w.stranger.do("GET", p, nil), 404, "chat.session_not_found")
		expect(t, w.ops.do("GET", p, nil), 403, "admin.permission_denied")
		expect(t, w.eye.do("GET", p, nil), 403, "admin.permission_denied")
	}
	require.Empty(t, entries(expect(t, w.stranger.do("GET", "/conversations?device_id="+device, nil), 200, "")))
	require.Len(t, reads(), 2)

	// Unbound: gone, even before anything has deleted it.
	c.DeviceBinding.Delete().ExecX(w.f.ctx)
	require.Empty(t, entries(w.get("/conversations?device_id="+device)))
	expect(t, w.boss.do("GET", path+"/messages", nil), 404, "chat.session_not_found")
}

func brandScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	list := w.get("/brands")
	require.Len(t, entries(list), 1)
	id := entries(list)[0]["id"].(string)
	path := "/brands/" + id
	require.Equal(t, w.f.appKey, w.get(path).String("app_key"))

	changed := expect(t, w.boss.do("PATCH", path, body{"name": "Acme Kids", "primary_color": "#1F7A6C", "dark_mode": "dark",
		"activation_message": "Enter the code", "support_url": "https://example.com/help", "terms_version": "2",
		"features": []string{"voiceprint"}, "login_methods": []string{"email"}, "default_locale": "en",
		"supported_locales": []string{"en", "zh-CN"}, "phone_calling_codes": []string{"+1"},
		"localized": body{"zh-CN": body{"name": "儿童版"}},
		"regions":   []any{body{"code": "eu", "name": "Europe", "api_base_url": "https://eu.example.com"}}}), 200, "")
	require.Equal(t, "Acme Kids", changed.String("name"))
	require.Equal(t, []any{"voiceprint"}, changed.JSON["features"])
	// The app sees it.
	require.Equal(t, "Acme Kids", expect(t, app{e: w.e, key: w.f.appKey}.do("GET", "/brand", nil, "Accept-Language", "en"), 200, "").String("name"))
	require.Len(t, entries(w.get("/audit-logs?action=brand.update&target_id="+id)), 1)

	for _, in := range []body{{"activation_message": apitest.Refused},
		{"localized": body{"zh-CN": body{"activation_message": "x " + apitest.Refused}}}} {
		expect(t, w.boss.do("PATCH", path, in), 422, "brand.content_rejected")
	}
	require.Equal(t, "Enter the code", w.get(path).String("activation_message"))

	for name, c := range map[string]struct {
		in    body
		field string
	}{
		"colour":           {body{"primary_color": "red"}, "primary_color"},
		"link":             {body{"terms_url": "http://example.com"}, "terms_url"},
		"feature":          {body{"features": []string{"teleport"}}, "features"},
		"no way to log in": {body{"login_methods": []string{}}, "login_methods"},
		"default left out": {body{"supported_locales": []string{"zh-CN"}}, "supported_locales"},
		"default unknown":  {body{"default_locale": "fr"}, "default_locale"},
		"locale":           {body{"localized": body{"EN_us": body{}}}, "localized"},
		"name":             {body{"name": " "}, "name"},
		"code":             {body{"phone_calling_codes": []string{"86"}}, "phone_calling_codes"},
		"region":           {body{"regions": []any{body{"code": "a", "name": "A"}}}, "regions.api_base_url"},
	} {
		r := expect(t, w.boss.do("PATCH", path, c.in), 422, "request.validation_failed")
		require.Contains(t, refusedFields(r), c.field, name)
	}
	for _, fixed := range []string{"app_key", "logo_url", "custom_domain"} {
		expect(t, w.boss.do("PATCH", path, body{fixed: "https://example.com/x"}), 422, "request.validation_failed")
	}
	require.Equal(t, "Acme Kids", w.get(path).String("name"))

	expect(t, w.stranger.do("GET", path, nil), 404, "brand.not_found")
	expect(t, w.stranger.do("PATCH", path, body{"name": "Mine"}), 404, "brand.not_found")
	expect(t, w.eye.do("GET", path, nil), 200, "")
	expect(t, w.ops.do("PATCH", path, body{"name": "Mine"}), 403, "admin.permission_denied")
}

func credentialScenario(t *testing.T, s *store.Store) {
	// A server that lets vendor calls reach any address, where only the platform
	// says where to call; the other case is TestTenantSetsVendorAddresses.
	options := credentialOptions()
	options.PrivateVendorAddresses = true
	w := newConsoleWith(t, s, options)
	const secret, second, typed = "made-up-secret-value-1", "made-up-secret-value-2", "https://example.com/v1"
	w.e.Secret(secret, second)
	// Addresses are the platform's to set.
	root := w.platform()
	made := expect(t, root.do("POST", "/provider-credentials", body{"kind": "llm", "provider": "openai_compat", "name": "Main",
		"config": body{"base_url": typed, "model": "m"}, "secret": secret, "is_default": true, "languages": []string{"en"}}), 201, "")
	id := made.String("id")
	require.Equal(t, true, made.JSON["secret_set"])
	require.Equal(t, []any{"base_url", "model"}, made.JSON["config_fields"])
	stored := func() *ent.ProviderCredential {
		return w.e.Store.Client(w.f.ctx).ProviderCredential.GetX(w.f.ctx, uuid.MustParse(id))
	}
	opens := func(want string) {
		got, err := credential.Open(w.e.Sealer, w.f.id, uuid.MustParse(id), stored().Secret)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	opens(secret)

	expect(t, w.boss.do("POST", "/provider-credentials", body{"kind": "llm", "provider": "anthropic", "name": "Main"}), 409, "credential.name_taken")
	other := expect(t, w.boss.do("POST", "/provider-credentials", body{"kind": "llm", "provider": "anthropic", "name": "Other", "is_default": true}), 201, "")
	require.Equal(t, false, other.JSON["secret_set"])
	require.False(t, stored().IsDefault, "one default of a kind")
	expect(t, w.boss.do("PATCH", "/provider-credentials/"+other.String("id"), body{"name": "Main"}), 409, "credential.name_taken")

	list := w.get("/provider-credentials?kind=llm")
	require.Len(t, entries(list), 2)
	for _, hidden := range []string{secret, typed} {
		require.NotContains(t, string(list.Raw), hidden)
		require.NotContains(t, string(made.Raw), hidden)
	}
	require.Empty(t, entries(w.get("/provider-credentials?kind=asr")))
	page := w.get("/provider-credentials?limit=1")
	require.Len(t, entries(w.get("/provider-credentials?limit=1&cursor="+page.String("next_cursor"))), 1)

	path := "/provider-credentials/" + id
	// The settings say where the secret goes.
	for _, name := range []string{"base_url", "Base_URL", "endpoint", "ENDPOINT"} {
		for _, refused := range []apitest.Response{
			w.boss.do("POST", "/provider-credentials", body{"kind": "llm", "provider": "fake", "name": "n", "config": body{name: "https://elsewhere.example.com"}}),
			w.boss.do("PATCH", path, body{"config": body{name: "https://elsewhere.example.com"}, "secret": second}),
		} {
			expect(t, refused, 422, "request.validation_failed")
			require.Contains(t, refusedFields(refused), "config."+strings.ToLower(name))
			require.Contains(t, string(refused.Raw), "set_by_platform")
		}
	}
	for _, address := range []any{"http://example.com", "example.com/v1", "https://user@example.com", "https://example.com/#a",
		"https://example.com/?", "ftp://example.com", "https://", "", 7} {
		refused := expect(t, root.do("PATCH", path, body{"config": body{"base_url": address}, "secret": secret}), 422, "request.validation_failed")
		require.Contains(t, refusedFields(refused), "config.base_url", "%v", address)
	}
	for _, address := range []string{"http://example.com", "https://example.com", "ws://example.com"} {
		expect(t, root.do("PATCH", path, body{"config": body{"endpoint": address}, "secret": secret}), 422, "request.validation_failed")
	}
	for _, config := range []body{{"base_url": "http://127.0.0.1:8080/v1"}, {"base_url": "http://localhost"},
		{"endpoint": "ws://[::1]:9"}, {"endpoint": "wss://example.com/x"}, {"base_url": typed, "model": "m"}} {
		expect(t, root.do("PATCH", path, body{"config": config, "secret": secret}), 200, "")
	}
	// The rest of the settings are the tenant's, and the address stays.
	expect(t, w.boss.do("PATCH", path, body{"config": body{"model": "o"}, "secret": secret}), 200, "")
	require.Equal(t, map[string]any{"base_url": typed, "model": "o"}, stored().Config)

	for _, bad := range []body{
		{"kind": "llm", "provider": "typo", "name": "x", "is_default": true},
		{"kind": "llm", "provider": "fake", "name": "x", "config": body{"broken": 1}, "is_default": true},
		{"kind": "llm", "provider": "fake", "name": "x", "config": body{"extra_body": body{"a": []any{body{"api_key": secret}}}}},
	} {
		refused := expect(t, w.boss.do("POST", "/provider-credentials", bad), 422, "request.validation_failed")
		require.NotContains(t, string(refused.Raw), secret)
	}
	require.True(t, stored().IsDefault == false && w.e.Store.Client(w.f.ctx).ProviderCredential.GetX(w.f.ctx, uuid.MustParse(other.String("id"))).IsDefault,
		"a refused credential takes no default")
	expect(t, w.boss.do("PATCH", path, body{"config": body{"broken": 1}, "secret": secret}), 422, "request.validation_failed")

	r := expect(t, root.do("PATCH", path, body{"config": body{"base_url": "https://elsewhere.example.com"}}), 422, "request.validation_failed")
	require.Contains(t, refusedFields(r), "secret")
	expect(t, w.boss.do("PATCH", path, body{"config": body{"model": "n"}, "secret": second, "is_default": true}), 200, "")
	opens(second)
	require.Equal(t, false, expect(t, w.boss.do("PATCH", path, body{"secret": ""}), 200, "").JSON["secret_set"])
	require.Empty(t, stored().Secret)

	for _, bad := range []body{
		{"kind": "llm", "provider": "fake", "name": "x", "config": body{"api_key": secret}},
		{"kind": "llm", "provider": "fake", "name": "x", "secret": 5},
		{"kind": "video", "provider": "fake", "name": "x"},
		{"kind": "llm", "provider": "Not A Name", "name": "x"},
	} {
		refused := expect(t, w.boss.do("POST", "/provider-credentials", bad), 422, "request.validation_failed")
		require.NotContains(t, string(refused.Raw), secret)
	}

	for _, p := range []string{path, "/provider-credentials/" + uuid.NewString()} {
		expect(t, w.stranger.do("PATCH", p, body{"name": "Mine"}), 404, "credential.not_found")
		expect(t, w.stranger.do("DELETE", p, nil), 404, "credential.not_found")
	}
	require.Empty(t, entries(expect(t, w.stranger.do("GET", "/provider-credentials", nil), 200, "")))

	agent := w.e.Store.Client(w.f.ctx).Agent.Create().SetIsTemplate(true).SetName("t").SetLlmProfileID(uuid.MustParse(id)).SaveX(w.f.ctx)
	expect(t, w.boss.do("DELETE", path, nil), 204, "")
	require.Nil(t, w.e.Store.Client(w.f.ctx).Agent.GetX(w.f.ctx, agent.ID).LlmProfileID)
	expect(t, w.boss.do("DELETE", path, nil), 404, "credential.not_found")

	log := w.get("/audit-logs?target_type=provider_credential&limit=100")
	require.Len(t, entries(log), 11)
	for _, hidden := range []string{secret, second, typed, "elsewhere"} {
		require.NotContains(t, string(log.Raw), hidden)
		require.NotContains(t, w.e.Log(), hidden)
	}
}

func characterScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	c := w.e.Store.Client(w.f.ctx)
	preset := c.Voice.Create().SetProvider("fake").SetProviderVoiceID("a").SetName("Warm").SetLanguage("en-US").SaveX(w.f.ctx)
	off := c.Voice.Create().SetProvider("fake").SetProviderVoiceID("b").SetName("Off").SetLanguage("zh-CN").SetEnabled(false).SaveX(w.f.ctx)
	user := w.user("", "parent@example.com")
	own := c.Agent.Create().SetOwnerUserID(user.ID).SetName("Mine").SetPersonaPrompt("private").SaveX(w.f.ctx)

	voices := w.get("/voices")
	require.Equal(t, []any{preset.ID.String()}, field(entries(voices), "id"))
	require.Len(t, entries(w.get("/voices?language=en")), 1)
	require.Empty(t, entries(w.get("/voices?language=zh")))

	made := expect(t, w.ops.do("POST", "/agent-templates", body{"name": "Teacher", "persona_prompt": "Be patient.",
		"voice_id": preset.ID.String(), "avatar_url": "https://example.com/a.png", "language": "en"}), 201, "")
	id := made.String("id")
	path := "/agent-templates/" + id
	require.Equal(t, preset.ID.String(), made.String("voice_id"))
	// The app offers it, without its instructions.
	require.Equal(t, []any{id}, field(entries(w.get("/agent-templates")), "id"))
	require.Equal(t, "Be patient.", w.get(path).String("persona_prompt"))

	expect(t, w.boss.do("POST", "/agent-templates", body{"name": "x", "persona_prompt": apitest.Refused}), 422, "agent.content_rejected")
	expect(t, w.boss.do("PATCH", path, body{"greeting": apitest.Refused}), 422, "agent.content_rejected")
	expect(t, w.boss.do("POST", "/agent-templates", body{"name": "x", "persona_prompt": "y", "voice_id": off.ID.String()}), 422, "agent.voice_unavailable")
	expect(t, w.boss.do("PATCH", path, body{"voice_id": uuid.NewString()}), 422, "agent.voice_unavailable")
	for _, bad := range []body{{"name": strings.Repeat("x", 25)}, {"avatar_url": "upload:images/x"}, {"language": "EN_us"}, {"persona_prompt": ""}} {
		expect(t, w.boss.do("PATCH", path, bad), 422, "request.validation_failed")
	}
	updated := expect(t, w.boss.do("PATCH", path, body{"name": "Coach", "voice_id": "", "memory_enabled": false}), 200, "")
	require.Nil(t, updated.JSON["voice_id"])
	require.Equal(t, false, updated.JSON["memory_enabled"])

	// A user's own character is not a template.
	for _, p := range []string{"/agent-templates/" + own.ID.String(), "/agent-templates/" + uuid.NewString()} {
		expect(t, w.boss.do("GET", p, nil), 404, "agent.not_found")
		expect(t, w.boss.do("PATCH", p, body{"name": "x"}), 404, "agent.not_found")
		expect(t, w.boss.do("DELETE", p, nil), 404, "agent.not_found")
	}
	expect(t, w.stranger.do("GET", path, nil), 404, "agent.not_found")
	expect(t, w.stranger.do("DELETE", path, nil), 404, "agent.not_found")
	require.Empty(t, entries(expect(t, w.stranger.do("GET", "/agent-templates", nil), 200, "")))
	require.Empty(t, entries(expect(t, w.stranger.do("GET", "/voices", nil), 200, "")))

	_, device := w.thing("toy")
	c.VoiceDeviceSetting.Create().SetDeviceID(uuid.MustParse(device)).SetAgentID(uuid.MustParse(id)).ExecX(w.f.ctx)
	expect(t, w.boss.do("DELETE", path, nil), 204, "")
	require.Nil(t, c.VoiceDeviceSetting.Query().OnlyX(w.f.ctx).AgentID)
	require.Len(t, entries(w.get("/audit-logs?target_type=agent&target_id="+id)), 3)
}

func usageScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	c := w.e.Store.Client(w.f.ctx)
	add := func(day string, asr float64, tts, in, out int64) {
		c.UsageRecord.Create().SetDay(day).SetDeviceID(uuid.New()).SetAsrSeconds(asr).SetTtsChars(tts).
			SetLlmInputTokens(in).SetLlmOutputTokens(out).ExecX(w.f.ctx)
	}
	add("2026-01-02", 1.5, 10, 100, 20)
	add("2026-01-02", 2, 5, 1, 2)
	add("2026-01-01", 1, 0, 0, 0)
	add("2025-06-01", 9, 9, 9, 9)

	r := w.get("/usage?from=2026-01-01&to=2026-01-31")
	var out struct {
		Days []struct {
			Day   string `json:"day"`
			Usage []struct {
				Kind     string  `json:"kind"`
				Quantity float64 `json:"quantity"`
			} `json:"usage"`
		} `json:"days"`
		Totals []struct {
			Kind     string  `json:"kind"`
			Quantity float64 `json:"quantity"`
		} `json:"totals"`
	}
	require.NoError(t, json.Unmarshal(r.Raw, &out))
	require.Len(t, out.Days, 2)
	require.Equal(t, "2026-01-01", out.Days[0].Day)
	want := map[string]float64{"asr_seconds": 4.5, "tts_chars": 15, "llm_input_tokens": 101, "llm_output_tokens": 22}
	got := map[string]float64{}
	for _, total := range out.Totals {
		got[total.Kind] = total.Quantity
	}
	require.Equal(t, want, got)

	expect(t, w.eye.do("GET", "/usage", nil), 200, "")
	for _, q := range []string{"from=2026-02-01&to=2026-01-01", "from=2024-01-01&to=2026-01-01", "to=soon"} {
		expect(t, w.boss.do("GET", "/usage?"+q, nil), 422, "request.validation_failed")
	}
	require.Empty(t, expect(t, w.stranger.do("GET", "/usage?from=2026-01-01&to=2026-01-31", nil), 200, "").JSON["days"])
}

// platform signs a platform administrator in who acts in the tenant of the
// world.
func (w *consoleWorld) platform() admin {
	w.t.Helper()
	account(w.t, w.e, uuid.Nil, "platform", iam.PlatformAdmin)
	a, _ := signIn(w.t, w.e, "platform")
	a.tenant = w.f.id.String()
	return a
}

// without is the caller naming no tenant.
func (a admin) without() admin {
	a.tenant = ""
	return a
}

// Without the check, no credential is stored.
func TestCredentialsFailClosed(t *testing.T) {
	parallel(t)
	o := credentialOptions()
	o.CheckCredential = nil
	w := newConsoleWith(t, storetest.New(t), o)
	expect(t, w.boss.do("POST", "/provider-credentials", body{"kind": "llm", "provider": "fake", "name": "x"}), 500, "server.internal")
	require.Zero(t, w.e.Store.Client(w.f.ctx).ProviderCredential.Query().CountX(w.f.ctx))
}
