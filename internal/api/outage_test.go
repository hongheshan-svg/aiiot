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

// Without the key-value store signing in goes on and guessing stays limited;
// what must happen only once is refused for the moment, never a server error.
func TestKeyValueStoreAway(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		e := apitest.New(t, s, apitest.Options{})
		account(t, e, uuid.Nil, "root", iam.PlatformAdmin)
		account(t, e, uuid.Nil, "victim", iam.PlatformAdmin)
		root, _ := signIn(t, e, "root")
		e.KV.Break(true)

		signIn(t, e, "root")
		expect(t, root.do("GET", "/context", nil), 200, "")
		tenant := body{"name": "Acme", "slug": "acme"}
		r := expect(t, root.do("POST", "/tenants", tenant, "Idempotency-Key", "tenant-000001"), 503, "server.unavailable")
		require.NotEmpty(t, r.Header.Get("Retry-After"))
		expect(t, root.do("POST", "/tenants", tenant), 201, "")

		wrong := body{"username": "victim", "password": "not the password"}
		e.Secret("not the password")
		guesser := admin{e: e}
		last := 0
		for range 30 {
			last = guesser.do("POST", "/auth/login", wrong).Status
			require.Less(t, last, 500)
		}
		require.Equal(t, 429, last, "guessing is still limited")

		e.KV.Break(false)
		expect(t, root.do("POST", "/tenants", body{"name": "Beta", "slug": "beta"}, "Idempotency-Key", "tenant-000002"), 201, "")
	})
}
