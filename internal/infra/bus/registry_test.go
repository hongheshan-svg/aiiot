package bus_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
)

var want = infratest.NewBus()

func factory(context.Context, config.Bus, bus.Env) (bus.Bus, error) {
	return want, nil
}

// The registry is global, so register once even under -count.
func init() { bus.Register("test", factory) }

func TestRegistry(t *testing.T) {
	require.Panics(t, func() { bus.Register("test", factory) })

	got, err := bus.Open(context.Background(), config.Bus{Driver: "test"}, bus.Env{})
	require.NoError(t, err)
	require.Same(t, want, got)

	_, err = bus.Open(context.Background(), config.Bus{Driver: "nope"}, bus.Env{})
	require.EqualError(t, err, `bus: unknown driver "nope" (registered: test)`)
}
