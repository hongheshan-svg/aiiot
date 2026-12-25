package iam

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/notify"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/adminuser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

type recorder struct {
	mu    sync.Mutex
	codes []string
}

func (r *recorder) SendCode(_ context.Context, m notify.Code) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.codes = append(r.codes, m.Code)
	return nil
}

func newService(t *testing.T, s *store.Store) (*Service, *recorder) {
	t.Helper()
	r := &recorder{}
	svc, err := New(Options{Store: s, KV: infratest.NewKV(), SMS: r, Secret: make([]byte, 32)})
	require.NoError(t, err)
	return svc, r
}

func TestPasswordHash(t *testing.T) {
	h, err := hashPassword("some long password")
	require.NoError(t, err)
	require.Regexp(t, `^\$argon2id\$v=19\$m=19456,t=2,p=1\$[^$]{22}\$[^$]{43}$`, h)
	again, err := hashPassword("some long password")
	require.NoError(t, err)
	require.NotEqual(t, h, again, "salted")

	ok, err := verifyPassword(h, "some long password")
	require.NoError(t, err)
	require.True(t, ok)
	ok, err = verifyPassword(h, "some long passwore")
	require.NoError(t, err)
	require.False(t, ok)

	// The parameters stored with a hash are used, so they can be raised later.
	old := "$argon2id$v=19$m=8,t=1,p=1$c29tZXNhbHQ$" + "AAAAAAAAAAAAAAAAAAAAAA"
	ok, err = verifyPassword(old, "x")
	require.NoError(t, err)
	require.False(t, ok)
	for _, bad := range []string{"", "plain", "$argon2i$v=19$m=8,t=1,p=1$a$b", "$argon2id$v=19$m=8,t=0,p=1$c29tZXNhbHQ$AAAAAAAAAAAAAAAAAAAAAA"} {
		_, err = verifyPassword(bad, "x")
		require.Error(t, err, bad)
	}

	// Without an account the dummy, hashed like any other, is checked and
	// never matches.
	svc, _ := newService(t, storetest.New(t))
	require.Contains(t, svc.dummy, "m=19456,t=2,p=1")
	ok, err = svc.verify(t.Context(), "", "there is no such account")
	require.NoError(t, err)
	require.False(t, ok)
}

func TestTokenKinds(t *testing.T) {
	svc, _ := newService(t, storetest.New(t))
	c := Claims{Account: uuid.New(), Tenant: uuid.New(), Session: uuid.New()}
	app := svc.sign(appPrefix, svc.appKey, c)
	got, err := svc.VerifyAppToken(app)
	require.NoError(t, err)
	require.Equal(t, c.Account, got.Account)

	// The key, not only the prefix, keeps the kinds apart.
	for _, forged := range []string{
		svc.sign(appPrefix, svc.adminKey, c),
		svc.sign(adminPrefix, svc.adminKey, c),
		adminPrefix + app[len(appPrefix):],
		"d1." + app[len(appPrefix):],
	} {
		_, err := svc.VerifyAppToken(forged)
		require.ErrorIs(t, err, ErrTokenInvalid)
	}
	_, _, err = svc.Admin(t.Context(), adminPrefix+app[len(appPrefix):])
	require.ErrorIs(t, err, ErrTokenInvalid)
}

func TestPermissions(t *testing.T) {
	for _, p := range Permissions(Viewer) {
		require.Regexp(t, `\.read$`, string(p), "a viewer changes nothing")
	}
	require.False(t, Allows(TenantAdmin, TenantRead))
	require.False(t, Allows(TenantAdmin, TenantManage))
	require.False(t, Allows(Operator, AccountRead))
	require.False(t, Allows(Operator, CredentialRead))
	require.True(t, Allows(Operator, DeviceManage))
	require.False(t, Allows(Role("nobody"), DeviceRead))
	require.False(t, Known(""))
}

// Two platform administrators disabling each other at once: one is left.
func TestLastPlatformAdmin(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		svc, _ := newService(t, s)
		ctx := tenancy.Bypass(t.Context(), tenancy.PlatformAdmin)
		var ids []uuid.UUID
		for _, name := range []string{"first", "second"} {
			a, err := svc.CreateAccount(ctx, System, NewAccount{Username: name, Password: "a-long-console-password", Role: PlatformAdmin})
			require.NoError(t, err)
			ids = append(ids, a.ID)
		}
		disabled := adminuser.StatusDisabled
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i := range 2 {
			wg.Go(func() {
				_, errs[i] = svc.UpdateAccount(ctx, Actor{ID: ids[i], Role: PlatformAdmin}, ids[1-i], AccountUpdate{Status: &disabled})
			})
		}
		wg.Wait()
		require.GreaterOrEqual(t, s.Client(ctx).AdminUser.Query().Where(adminuser.StatusEQ(adminuser.StatusActive)).CountX(ctx), 1)
		require.True(t, errs[0] != nil || errs[1] != nil)
		for _, err := range errs {
			if err != nil {
				require.ErrorIs(t, err, ErrLastPlatformAdmin)
			}
		}
	})
}

// A code is good for one sign-in however many try at once, and a refresh token
// presented in parallel serves each caller within the grace period.
func TestConcurrentUse(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		svc, sms := newService(t, s)
		tenant, _, err := CreateTenant(t.Context(), s, TenantSpec{Name: "A", Slug: "a"})
		require.NoError(t, err)
		ctx := tenancy.WithTenant(t.Context(), tenant)
		brand, err := svc.Brand(t.Context(), "a")
		require.NoError(t, err)
		const phone = "+8613800138000"
		require.NoError(t, svc.SendCode(ctx, brand, phone, "zh-CN", Client{}))

		const n = 4
		sessions, errs := make([]Session, n), make([]error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() {
				sessions[i], errs[i] = svc.LoginWithCode(ctx, brand, phone, sms.codes[0], NewUser{Locale: "zh-CN"}, Client{})
			})
		}
		wg.Wait()
		var winner Session
		won := 0
		for i, err := range errs {
			if err == nil {
				winner, won = sessions[i], won+1
				continue
			}
			require.True(t, errors.Is(err, ErrCodeExpired), "%v", err)
		}
		require.Equal(t, 1, won)

		for i := range n {
			wg.Go(func() { sessions[i], errs[i] = svc.Refresh(ctx, winner.Refresh, Client{}) })
		}
		wg.Wait()
		for i := range n {
			require.NoError(t, errs[i])
		}
		require.NoError(t, svc.Logout(ctx, sessions[0].Refresh, Client{}))
		for i := range n {
			_, err := svc.Refresh(ctx, sessions[i].Refresh, Client{})
			require.ErrorIs(t, err, ErrRefreshInvalid)
		}
	})
}
