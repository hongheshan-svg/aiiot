package api_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

func TestBrand(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		e := apitest.New(t, s, apitest.Options{})
		f := newTenant(t, e, "acme")
		require.NoError(t, f.brand(t, e).
			SetFeatures([]string{"blufi", "custom_agents", "voice_clone", "voiceprint", "sms_login"}).
			SetLoginMethods([]string{"email", "sms"}).
			SetSupportURL("https://example.com/support").
			SetLocalized(map[string]core.BrandText{"en": {Name: "Buddy"}}).
			SetRegions([]core.Region{{Code: "eu", Name: "Europe", APIBaseURL: "https://eu.example.com/api/app/v1"}}).
			Exec(f.ctx))
		a := app{e: e, key: f.appKey}

		r := expect(t, a.do("GET", "/brand", nil), 200, "")
		require.Equal(t, "Tenant acme", r.String("name"))
		// What the server cannot provide yet is left out.
		require.Equal(t, []any{"sms_login", "email_login", "blufi", "custom_agents"}, r.JSON["features"])
		require.Equal(t, "#1F7A6C", r.String("primary_color"))
		require.Nil(t, r.JSON["logo_url"])
		require.EqualValues(t, 0, r.JSON["voice_clone_limit"])

		a.lang = "en-GB, zh;q=0.5"
		require.Equal(t, "Buddy", a.do("GET", "/brand", nil).String("name"))
		a.lang = "zh-CN, en"
		require.Equal(t, "Tenant acme", a.do("GET", "/brand", nil).String("name"))

		a.lang = "en-US"
		a.key = "nobody"
		r = expect(t, a.do("GET", "/brand", nil), 403, "app.unknown_key")
		require.Equal(t, "The app key is not valid", r.String("detail"))
		require.NotEmpty(t, r.String("request_id"))
		a.lang = ""
		require.Equal(t, "应用标识无效", a.do("GET", "/brand", nil).String("detail"))
		a.key = ""
		expect(t, a.do("GET", "/brand", nil), 403, "app.unknown_key")

		// Without a sender of codes, signing in by SMS is not offered.
		e2 := apitest.New(t, s, apitest.Options{NoSMS: true})
		a2 := app{e: e2, key: f.appKey}
		require.Equal(t, []any{"email_login", "blufi", "custom_agents"}, a2.do("GET", "/brand", nil).JSON["features"])
		expect(t, a2.do("POST", "/auth/sms/send", body{"phone": "+8613800138000"}), 403, "app.feature_disabled")
		expect(t, a2.do("POST", "/auth/sms/login", body{"phone": "+8613800138000", "code": "123456"}), 403, "app.feature_disabled")
	})
}

// code returns the code of the last message.
func code(t *testing.T, e *apitest.Env) string {
	t.Helper()
	sent := e.SMS.Sent()
	require.NotEmpty(t, sent)
	return sent[len(sent)-1].Code
}

// other is a code that differs from c.
func other(c string) string {
	if c[0] == '0' {
		return "1" + c[1:]
	}
	return "0" + c[1:]
}

func TestSMSSignIn(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		e := apitest.New(t, s, apitest.Options{})
		f := newTenant(t, e, "acme")
		a := app{e: e, key: f.appKey, lang: "en-US"}
		const phone = "+8613800138000"
		send := func() apitest.Response { return a.do("POST", "/auth/sms/send", body{"phone": phone}) }
		login := func(c string) apitest.Response {
			return a.do("POST", "/auth/sms/login", body{"phone": phone, "code": c})
		}

		r := expect(t, a.do("POST", "/auth/sms/send", body{"phone": "+14155550100"}), 422, "request.validation_failed")
		require.Equal(t, []string{"phone:not_allowed"}, r.Fields())
		expect(t, a.do("POST", "/auth/sms/send", body{"phone": "13800138000"}), 422, "request.validation_failed")
		require.Empty(t, e.SMS.Sent())

		r = expect(t, send(), 200, "")
		require.EqualValues(t, 60, r.JSON["resend_after"])
		require.EqualValues(t, 300, r.JSON["expires_in"])
		require.Contains(t, e.SMS.Sent()[0].Text, "sign-in code")
		require.Regexp(t, `^[0-9]{6}$`, code(t, e))
		r = expect(t, send(), 429, "request.rate_limited")
		require.NotEmpty(t, r.Header.Get("Retry-After"))

		// Five wrong guesses void the code, whatever comes after.
		c := code(t, e)
		for range 5 {
			expect(t, login(other(c)), 422, "auth.invalid_code")
		}
		expect(t, login(c), 429, "auth.too_many_attempts")
		expect(t, login(other(c)), 429, "auth.too_many_attempts")

		// A new code works once.
		e.Clock.Advance(time.Minute)
		expect(t, send(), 200, "")
		c = code(t, e)
		r = expect(t, login(c), 200, "")
		require.Equal(t, "User 8000", r.Object("user")["nickname"])
		require.Equal(t, "en-US", r.Object("user")["locale"])
		require.EqualValues(t, 900, r.JSON["expires_in"])
		userID := r.Object("user")["id"]
		expect(t, login(c), 410, "auth.code_expired")

		// The next sign-in finds the same account.
		e.Clock.Advance(time.Minute)
		expect(t, send(), 200, "")
		r = expect(t, login(code(t, e)), 200, "")
		require.Equal(t, userID, r.Object("user")["id"])

		// Five minutes later a code is gone.
		e.Clock.Advance(time.Minute)
		expect(t, send(), 200, "")
		c = code(t, e)
		e.Clock.Advance(5 * time.Minute)
		expect(t, login(c), 410, "auth.code_expired")

		// A flood stops at five codes an hour.
		e.Clock.Advance(2 * time.Hour)
		for range 5 {
			e.Clock.Advance(time.Minute)
			expect(t, send(), 200, "")
		}
		e.Clock.Advance(time.Minute)
		sent := len(e.SMS.Sent())
		expect(t, send(), 429, "request.rate_limited")
		require.Len(t, e.SMS.Sent(), sent)

		// A provider's failure is told, and frees the number for a retry.
		e.Clock.Advance(25 * time.Hour) // and ten a day
		e.SMS.Fail(true)
		expect(t, send(), 502, "auth.sms_send_failed")
		require.Contains(t, e.Log(), "cannot send a verification code")
		e.SMS.Fail(false)
		expect(t, send(), 200, "")

		require.NoError(t, e.Store.Client(f.ctx).EndUser.Update().SetStatus(enduser.StatusDisabled).Exec(f.ctx))
		expect(t, login(code(t, e)), 403, "auth.account_disabled")
	})
}

// One caller cannot have codes sent to many numbers, and a forged forwarding
// header does not make them another caller.
func TestAddressLimitAndForwardingHeaders(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		e := apitest.New(t, s, apitest.Options{TrustedProxies: []string{"10.0.0.0/8"}})
		f := newTenant(t, e, "acme")
		send := func(i int, from string, header ...string) apitest.Response {
			a := app{e: e, key: f.appKey, from: from}
			return a.do("POST", "/auth/sms/send", body{"phone": fmt.Sprintf("+86138001%05d", i)}, header...)
		}
		for i := range 20 {
			expect(t, send(i, "203.0.113.9:1000", "X-Forwarded-For", fmt.Sprintf("198.51.100.%d", i)), 200, "")
		}
		expect(t, send(20, "203.0.113.9:1000", "X-Forwarded-For", "198.51.100.200"), 429, "request.rate_limited")

		// A trusted proxy is believed, from the end of the header.
		expect(t, send(21, "10.1.1.1:1000", "X-Forwarded-For", "203.0.113.9"), 429, "request.rate_limited")
		expect(t, send(22, "10.1.1.1:1000", "X-Forwarded-For", "203.0.113.9, 198.51.100.7"), 200, "")
		expect(t, send(23, "10.1.1.1:1000", "X-Forwarded-For", "198.51.100.7, 203.0.113.9, 10.2.2.2"), 429, "request.rate_limited")
	})
}

func TestEmailSignIn(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		e := apitest.New(t, s, apitest.Options{})
		f := newTenant(t, e, "acme")
		a := app{e: e, key: f.appKey, lang: "en"}

		r := register(t, a, " Parent@Example.com ")
		require.Equal(t, "parent@example.com", r.Object("user")["email"])
		require.Nil(t, r.Object("user")["phone"])
		expect(t, a.do("POST", "/auth/email/register", body{"email": "PARENT@example.com", "password": userPassword, "nickname": "x"}),
			409, "auth.email_taken")

		r = expect(t, a.do("POST", "/auth/email/register", body{"email": "nobody", "password": "short", "nickname": ""}),
			422, "request.validation_failed")
		require.Equal(t, []string{"email:invalid_format"}, r.Fields())
		r = expect(t, a.do("POST", "/auth/email/register", body{"email": "a@example.com", "password": "short", "nickname": ""}),
			422, "request.validation_failed")
		require.ElementsMatch(t, []string{"password:too_short", "nickname:too_short"}, r.Fields())
		r = expect(t, a.do("POST", "/auth/email/register", body{}), 422, "request.validation_failed")
		require.ElementsMatch(t, []string{"email:required", "password:required", "nickname:required"}, r.Fields())

		// An idempotency key replays the answer and refuses another body.
		in := body{"email": "twice@example.com", "password": userPassword, "nickname": "Twice"}
		first := expect(t, a.do("POST", "/auth/email/register", in, "Idempotency-Key", "attempt-0001"), 201, "")
		again := expect(t, a.do("POST", "/auth/email/register", in, "Idempotency-Key", "attempt-0001"), 201, "")
		require.JSONEq(t, string(first.Raw), string(again.Raw))
		in["nickname"] = "Other"
		expect(t, a.do("POST", "/auth/email/register", in, "Idempotency-Key", "attempt-0001"), 409, "request.idempotency_conflict")
		expect(t, a.do("POST", "/auth/email/register", in, "Idempotency-Key", "short"), 422, "request.validation_failed")

		login := func(email, password string) apitest.Response {
			return a.do("POST", "/auth/email/login", body{"email": email, "password": password})
		}
		expect(t, login("Parent@Example.com", userPassword), 200, "")

		wrong := expect(t, login("parent@example.com", "not-the-password"), 422, "auth.invalid_credentials")
		unknown := expect(t, login("stranger@example.com", "not-the-password"), 422, "auth.invalid_credentials")
		delete(wrong.JSON, "request_id")
		delete(unknown.JSON, "request_id")
		require.Equal(t, wrong.JSON, unknown.JSON)

		// Known or not, guessing stops after ten failures.
		for _, email := range []string{"parent@example.com", "stranger@example.com"} {
			for range 9 {
				expect(t, login(email, "not-the-password"), 422, "auth.invalid_credentials")
			}
			r = expect(t, login(email, userPassword), 429, "auth.too_many_attempts")
			require.NotEmpty(t, r.Header.Get("Retry-After"))
		}
		e.Clock.Advance(15 * time.Minute)
		expect(t, login("parent@example.com", userPassword), 200, "")

		require.NoError(t, e.Store.Client(f.ctx).EndUser.Update().SetStatus(enduser.StatusDisabled).Exec(f.ctx))
		expect(t, login("parent@example.com", userPassword), 403, "auth.account_disabled")
		// Only the owner of the password learns that the account is disabled.
		expect(t, login("parent@example.com", "not-the-password"), 422, "auth.invalid_credentials")
	})
}

// An unknown account costs the same hashing as a known one. The bound is wide:
// without it an unknown account would be many times faster.
func TestSignInTiming(t *testing.T) {
	e := apitest.New(t, storetest.New(t), apitest.Options{})
	f := newTenant(t, e, "acme")
	a := app{e: e, key: f.appKey}
	register(t, a, "parent@example.com")
	account(t, e, f.id, "someone", "viewer")

	// The two are timed in turn, so that a busy machine slows both alike.
	fastest := func(known, unknown func() apitest.Response) [2]time.Duration {
		best := [2]time.Duration{time.Hour, time.Hour}
		for range 8 {
			for i, do := range []func() apitest.Response{known, unknown} {
				start := time.Now()
				require.Equal(t, 422, do().Status)
				best[i] = min(best[i], time.Since(start))
			}
		}
		return best
	}
	user := func(email string) func() apitest.Response {
		return func() apitest.Response {
			return a.do("POST", "/auth/email/login", body{"email": email, "password": "not-the-password"})
		}
	}
	console := func(name string) func() apitest.Response {
		return func() apitest.Response {
			return admin{e: e}.do("POST", "/auth/login", body{"username": name, "password": "not-the-password"})
		}
	}
	for name, pair := range map[string][2]time.Duration{
		"app":   fastest(user("parent@example.com"), user("stranger@example.com")),
		"admin": fastest(console("someone"), console("stranger")),
	} {
		ratio := float64(pair[1]) / float64(pair[0])
		require.True(t, ratio > 0.4 && ratio < 2.5, "%s: known %s, unknown %s", name, pair[0], pair[1])
	}
}

func TestMe(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		e := apitest.New(t, s, apitest.Options{})
		f := newTenant(t, e, "acme")
		a := app{e: e, key: f.appKey}
		a = a.as(register(t, a, "parent@example.com"))

		r := expect(t, a.do("GET", "/me", nil), 200, "")
		require.Equal(t, "Parent", r.String("nickname"))
		require.Equal(t, "zh-CN", r.String("locale"))

		r = expect(t, a.do("PATCH", "/me", body{"nickname": "Dad", "locale": "en-US", "country": "US", "avatar_url": ""}), 200, "")
		require.Equal(t, "Dad", r.String("nickname"))
		require.Equal(t, "US", r.String("country"))
		r = expect(t, a.do("PATCH", "/me", body{"country": "", "nickname": nil}), 200, "")
		require.Nil(t, r.JSON["country"])
		require.Equal(t, "Dad", r.String("nickname"))

		for field, in := range map[string]body{
			"locale:invalid_format":   {"locale": "en_us"},
			"country:invalid_format":  {"country": "ZZ"},
			"nickname:too_long":       {"nickname": strings.Repeat("名", 33)},
			"avatar_url:not_allowed":  {"avatar_url": "https://example.com/tracker.png"},
			"body:required":           {},
			"status:unknown":          {"status": "active"},
			"Nickname:unknown":        {"Nickname": "x"},
			"nickname:invalid_format": {"nickname": 7},
		} {
			r := expect(t, a.do("PATCH", "/me", in), 422, "request.validation_failed")
			require.Equal(t, []string{field}, r.Fields())
		}
		for _, raw := range []string{"", "{", "[]", "null", `{"nickname":"a","nickname":"b"}`, `{"nickname":"a"} {}`,
			`{"nickname":"` + strings.Repeat("a", 70_000) + `"}`} {
			expect(t, a.do("PATCH", "/me", raw), 400, "request.malformed")
		}
		expect(t, a.do("PATCH", "/me", `{"nickname":"a"}`, "Content-Type", "text/plain"), 400, "request.malformed")

		// Disabling and deleting take effect at the next request.
		users := e.Store.Client(f.ctx).EndUser
		require.NoError(t, users.Update().SetStatus(enduser.StatusDisabled).Exec(f.ctx))
		expect(t, a.do("GET", "/me", nil), 403, "auth.account_disabled")
		require.NoError(t, users.Update().SetStatus(enduser.StatusDeleted).ClearEmail().Exec(f.ctx))
		expect(t, a.do("GET", "/me", nil), 401, "auth.token_invalid")
	})
}

func TestTokens(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		e := apitest.New(t, s, apitest.Options{})
		acme, other := newTenant(t, e, "acme"), newTenant(t, e, "other")
		a := app{e: e, key: acme.appKey}
		in := register(t, a, "parent@example.com")
		access, refresh := in.String("access_token"), in.String("refresh_token")
		a = a.as(in)
		expect(t, a.do("GET", "/me", nil), 200, "")

		// Of another tenant's app.
		stranger := a
		stranger.key = other.appKey
		expect(t, stranger.do("GET", "/me", nil), 403, "app.tenant_mismatch")
		expect(t, stranger.do("PATCH", "/me", body{"nickname": "x"}), 403, "app.tenant_mismatch")
		expect(t, stranger.do("POST", "/auth/refresh", body{"refresh_token": refresh}), 403, "app.tenant_mismatch")
		// Signing out there changes nothing here.
		expect(t, stranger.do("POST", "/auth/logout", body{"refresh_token": refresh}), 204, "")
		// Nor does renaming the tenant inside the token.
		forged := strings.Replace(refresh, acme.id.String(), other.id.String(), 1)
		e.Secret(forged)
		expect(t, stranger.do("POST", "/auth/refresh", body{"refresh_token": forged}), 401, "auth.refresh_token_invalid")

		// Of the other audience, both ways.
		expect(t, admin{e: e, token: access}.do("GET", "/me", nil), 401, "auth.token_invalid")
		account(t, e, acme.id, "boss", "tenant_admin")
		console, session := signIn(t, e, "boss")
		bad := a
		bad.token = console.token
		expect(t, bad.do("GET", "/me", nil), 401, "auth.token_invalid")
		expect(t, a.do("POST", "/auth/refresh", body{"refresh_token": session.String("refresh_token")}), 401, "auth.refresh_token_invalid")
		expect(t, admin{e: e}.do("POST", "/auth/refresh", body{"refresh_token": refresh}), 401, "auth.refresh_token_invalid")

		// Altered, truncated or missing.
		flip := []byte(access)
		flip[len(flip)/2] ^= 1
		for _, token := range []string{string(flip), access[:len(access)-1], access[:20], access + "x", "ua1..", ""} {
			bad.token = token
			expect(t, bad.do("GET", "/me", nil), 401, "auth.token_invalid")
		}
		e.Clock.Advance(15*time.Minute + time.Second)
		expect(t, a.do("GET", "/me", nil), 401, "auth.token_expired")

		// Rotation, with a retry inside the grace period.
		rotate := func(token string) apitest.Response {
			return a.do("POST", "/auth/refresh", body{"refresh_token": token})
		}
		second := expect(t, rotate(refresh), 200, "")
		e.Clock.Advance(20 * time.Second)
		retry := expect(t, rotate(refresh), 200, "")
		require.NotEqual(t, second.String("refresh_token"), retry.String("refresh_token"))
		expect(t, a.as(retry).do("GET", "/me", nil), 200, "")

		// A second sign-in is a family of its own.
		elsewhere := expect(t, a.do("POST", "/auth/email/login", body{"email": "parent@example.com", "password": userPassword}), 200, "")

		// Later, the used token is a stolen one: the whole family ends.
		e.Clock.Advance(20 * time.Second)
		expect(t, rotate(refresh), 401, "auth.refresh_token_invalid")
		expect(t, rotate(second.String("refresh_token")), 401, "auth.refresh_token_invalid")
		expect(t, rotate(retry.String("refresh_token")), 401, "auth.refresh_token_invalid")
		next := expect(t, rotate(elsewhere.String("refresh_token")), 200, "")

		// Signing out ends the family, grace or not, and is repeatable.
		for range 2 {
			expect(t, a.do("POST", "/auth/logout", body{"refresh_token": next.String("refresh_token")}), 204, "")
		}
		expect(t, rotate(next.String("refresh_token")), 401, "auth.refresh_token_invalid")
		expect(t, rotate(elsewhere.String("refresh_token")), 401, "auth.refresh_token_invalid")
		expect(t, a.do("POST", "/auth/logout", body{"refresh_token": "never-issued-token"}), 204, "")

		// Thirty days end a refresh token.
		last := expect(t, a.do("POST", "/auth/email/login", body{"email": "parent@example.com", "password": userPassword}), 200, "")
		e.Clock.Advance(30 * 24 * time.Hour)
		expect(t, rotate(last.String("refresh_token")), 401, "auth.refresh_token_invalid")

		last = expect(t, a.do("POST", "/auth/email/login", body{"email": "parent@example.com", "password": userPassword}), 200, "")
		require.NoError(t, e.Store.Client(acme.ctx).EndUser.Update().SetStatus(enduser.StatusDisabled).Exec(acme.ctx))
		expect(t, rotate(last.String("refresh_token")), 403, "auth.account_disabled")

		// Only hashes are stored.
		all := tenancy.Bypass(t.Context(), tenancy.Background)
		for _, row := range e.Store.Client(all).RefreshToken.Query().AllX(all) {
			require.Regexp(t, `^[0-9a-f]{64}$`, row.TokenHash)
		}

		// A suspended tenant refuses its app.
		require.NoError(t, e.Store.Client(all).Tenant.UpdateOneID(acme.id).SetStatus("suspended").Exec(all))
		expect(t, a.do("GET", "/me", nil), 403, "app.suspended")
		expect(t, a.do("GET", "/brand", nil), 403, "app.suspended")
	})
}
