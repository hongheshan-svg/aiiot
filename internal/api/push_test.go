package api_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// A phone lasts as long as the sign-in that registered it and the account.
func TestPhonesGoWithTheSignInAndTheAccount(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		e := apitest.New(t, s, apitest.Options{})
		f := newTenant(t, e, "acme")
		account(t, e, f.id, "boss", iam.TenantAdmin)
		boss, _ := signIn(t, e, "boss")
		a := app{e: e, key: f.appKey}
		count := func() int { return s.Client(f.ctx).PushPhone.Query().CountX(f.ctx) }
		phone := func(user app, installation string) {
			expect(t, user.do("PUT", "/me/push/phones/"+installation, body{"platform": "android", "channel": "jpush",
				"token": "rid-" + installation, "locale": "zh-CN", "timezone": "Asia/Shanghai"}), 200, "")
		}
		login := func() apitest.Response {
			return expect(t, a.do("POST", "/auth/email/login", body{"email": "a@example.com", "password": userPassword}), 200, "")
		}
		first := register(t, a, "a@example.com")
		userID := uuid.MustParse(first.Object("user")["id"].(string))
		second := login()
		phone(a.as(first), "installation-one")
		phone(a.as(second), "installation-two")
		require.Equal(t, 2, count())

		expect(t, a.do("POST", "/auth/logout", body{"refresh_token": first.String("refresh_token")}), 204, "")
		require.Equal(t, 1, count(), "signing out removes that sign-in's phone only")

		expect(t, boss.do("PATCH", "/app-users/"+userID.String(), body{"status": "disabled"}), 200, "")
		require.Zero(t, count())
		expect(t, boss.do("PATCH", "/app-users/"+userID.String(), body{"status": "active"}), 200, "")

		third := a.as(login())
		phone(third, "installation-one")
		expect(t, third.do("PATCH", "/me/push/preferences", body{"enabled": false}), 200, "")
		expect(t, third.do("DELETE", "/me", nil), 204, "")
		require.Zero(t, count())
		require.Zero(t, s.Client(f.ctx).PushPreference.Query().CountX(f.ctx))
	})
}
