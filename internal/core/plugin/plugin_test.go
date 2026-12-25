package plugin

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type named string

func (n named) Name() string { return string(n) }

func TestRegistry(t *testing.T) {
	env := func(name string) string { return "env of " + name }
	r := NewRegistry[string, named]("thing")
	got, err := r.Build(env)
	require.NoError(t, err)
	require.Empty(t, got)

	for _, n := range []string{"b", "a"} {
		r.Register(n, func(e string) (named, error) {
			require.Equal(t, "env of "+n, e)
			return named(n), nil
		})
	}
	require.Equal(t, 2, r.Len())
	got, err = r.Build(env)
	require.NoError(t, err)
	require.Equal(t, []named{"a", "b"}, got)
	one, err := r.BuildOne("b", env("b"))
	require.NoError(t, err)
	require.Equal(t, named("b"), one)
	_, err = r.BuildOne("missing", "")
	require.ErrorContains(t, err, "missing")

	require.PanicsWithValue(t, `thing: "a" registered twice`, func() { r.Register("a", func(string) (named, error) { return "a", nil }) })
	require.Panics(t, func() { r.Register("c", nil) })

	r.Register("c", func(string) (named, error) { return "other", nil })
	_, err = r.Build(env)
	require.ErrorContains(t, err, `thing "c" calls itself "other"`)

	r = NewRegistry[string, named]("thing")
	boom := errors.New("boom")
	r.Register("d", func(string) (named, error) { return "", boom })
	_, err = r.Build(env)
	require.ErrorIs(t, err, boom)
}
