package clockwatch_test

import (
	"log/slog"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/clockwatch"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
)

func node(t *testing.T, b bus.Bus, name string, ahead time.Duration) *clockwatch.Watch {
	t.Helper()
	w, err := clockwatch.New(b, prometheus.NewRegistry(), clockwatch.Options{
		Node: name, Log: slog.New(slog.DiscardHandler), Interval: 20 * time.Millisecond,
		Now: func() time.Time { return time.Now().Add(ahead) },
	})
	require.NoError(t, err)
	require.NoError(t, w.Start(t.Context()))
	t.Cleanup(func() { _ = w.Stop(t.Context()) })
	return w
}

func TestOneNodeIsOff(t *testing.T) {
	b := infratest.NewBus()
	a := node(t, b, "a", 0)
	require.Empty(t, a.Warning(), "alone")
	node(t, b, "b", time.Second)
	c := node(t, b, "c", 5*time.Minute)
	require.Eventually(t, func() bool {
		return a.Warning() == "the clock of node c is up to 5m0s apart from the others"
	}, time.Second, 5*time.Millisecond, a.Warning())
	require.Eventually(t, func() bool {
		return c.Warning() == "the clock of this node is up to 5m0s apart from the others"
	}, time.Second, 5*time.Millisecond, c.Warning())

	require.NoError(t, c.Stop(t.Context()))
	require.Eventually(t, func() bool { return a.Warning() == "" }, time.Second, 5*time.Millisecond, "forgotten")
}

func TestOfTwoNeitherIsRight(t *testing.T) {
	b := infratest.NewBus()
	a := node(t, b, "a", 0)
	node(t, b, "b", -time.Minute)
	require.Eventually(t, func() bool {
		return a.Warning() == "the clocks of this node and node b are 1m0s apart"
	}, time.Second, 5*time.Millisecond, a.Warning())
}
