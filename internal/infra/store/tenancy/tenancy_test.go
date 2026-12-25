package tenancy

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestScope(t *testing.T) {
	bg := context.Background()
	a, b := uuid.New(), uuid.New()

	_, err := FromContext(bg)
	require.ErrorIs(t, err, ErrNoScope)
	_, ok := Tenant(bg)
	require.False(t, ok)

	ctx := WithTenant(bg, a)
	id, ok := Tenant(ctx)
	require.True(t, ok)
	require.Equal(t, a, id)
	id, ok = Tenant(WithTenant(ctx, a))
	require.True(t, ok)
	require.Equal(t, a, id)

	free := Bypass(ctx, Background)
	s, err := FromContext(free)
	require.NoError(t, err)
	why, ok := s.Bypass()
	require.True(t, ok)
	require.Equal(t, "background", why.String())
	_, ok = s.Tenant()
	require.False(t, ok)
	id, ok = Tenant(WithTenant(free, b)) // narrowing a bypass
	require.True(t, ok)
	require.Equal(t, b, id)
}

// A wrong use must not be undone by a later call.
func TestInvalidScopeSticks(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	for name, ctx := range map[string]context.Context{
		"zero tenant":   WithTenant(context.Background(), uuid.Nil),
		"switch tenant": WithTenant(WithTenant(context.Background(), a), b),
		"no reason":     Bypass(context.Background(), Reason{}),
	} {
		for _, ctx := range []context.Context{ctx, WithTenant(ctx, a), Bypass(ctx, Background)} {
			_, err := FromContext(ctx)
			require.ErrorIs(t, err, ErrInvalidScope, name)
			_, ok := Tenant(ctx)
			require.False(t, ok, name)
		}
	}
}
