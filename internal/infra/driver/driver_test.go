package driver

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRegistry(t *testing.T) {
	ctx := context.Background()
	r := NewRegistry[string, int]("thing")
	_, err := r.Open(ctx, "x", "", Env{})
	require.EqualError(t, err, `thing: unknown driver "x" (registered: none)`)

	boom := errors.New("boom")
	r.Register("b", func(_ context.Context, cfg string, env Env) (int, error) {
		require.NotNil(t, env.Logger)
		return len(cfg), nil
	})
	r.Register("a", func(context.Context, string, Env) (int, error) { return 7, boom })

	n, err := r.Open(ctx, "b", "four", Env{})
	require.NoError(t, err)
	require.Equal(t, 4, n)
	n, err = r.Open(ctx, "a", "", Env{})
	require.ErrorIs(t, err, boom)
	require.ErrorContains(t, err, `thing driver "a"`)
	require.Zero(t, n)
	_, err = r.Open(ctx, "x", "", Env{})
	require.EqualError(t, err, `thing: unknown driver "x" (registered: a, b)`)

	require.PanicsWithValue(t, `thing: driver "a" registered twice`, func() {
		r.Register("a", func(context.Context, string, Env) (int, error) { return 0, nil })
	})
	require.Panics(t, func() { r.Register("c", nil) })
}
