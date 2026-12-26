package iam

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// Sign-ins that fail because the database is away check no password, so they
// must not use up the attempts of the account.
func TestSignInWhileTheDatabaseIsAway(t *testing.T) {
	s := storetest.New(t)
	svc, _ := newService(t, s)
	ctx := tenancy.Bypass(t.Context(), tenancy.PlatformAdmin)
	_, err := svc.CreateAccount(ctx, System, NewAccount{Username: "root", Password: "a-long-console-password", Role: PlatformAdmin})
	require.NoError(t, err)

	var away atomic.Bool
	s.Client(ctx).AdminUser.Intercept(ent.InterceptFunc(func(next ent.Querier) ent.Querier {
		return ent.QuerierFunc(func(ctx context.Context, q ent.Query) (ent.Value, error) {
			if away.Load() {
				return nil, errors.New("the database is away")
			}
			return next.Query(ctx, q)
		})
	}))
	away.Store(true)
	for range 2 * attemptLimit {
		_, err := svc.AdminLogin(t.Context(), "root", "a-long-console-password", Client{})
		require.ErrorContains(t, err, "the database is away")
	}
	away.Store(false)
	_, err = svc.AdminLogin(t.Context(), "root", "a-long-console-password", Client{})
	require.NoError(t, err)
}
