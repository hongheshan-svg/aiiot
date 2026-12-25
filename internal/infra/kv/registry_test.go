package kv_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
)

var want = infratest.NewKV()

func factory(context.Context, config.KV, kv.Env) (kv.Store, error) {
	return want, nil
}

// The registry is global, so register once even under -count.
func init() { kv.Register("test", factory) }

func TestRegistry(t *testing.T) {
	require.Panics(t, func() { kv.Register("test", factory) })

	got, err := kv.Open(context.Background(), config.KV{Driver: "test"}, kv.Env{})
	require.NoError(t, err)
	require.Same(t, want, got)

	_, err = kv.Open(context.Background(), config.KV{Driver: "nope"}, kv.Env{})
	require.EqualError(t, err, `kv: unknown driver "nope" (registered: test)`)
}
