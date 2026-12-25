package storetest_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func TestFreshStores(t *testing.T) {
	a, b := storetest.New(t), storetest.New(t)
	ctxA, ctxB := storetest.Tenant(t, a), storetest.Tenant(t, b)
	a.Client(ctxA).EndUser.Create().SetPhone("1").SaveX(ctxA)
	require.Equal(t, 1, a.Client(ctxA).EndUser.Query().CountX(ctxA))
	require.Zero(t, b.Client(ctxB).EndUser.Query().CountX(ctxB))
}

func BenchmarkNew(b *testing.B) {
	for b.Loop() {
		storetest.New(b)
	}
}
