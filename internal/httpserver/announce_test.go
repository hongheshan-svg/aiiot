package httpserver_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/httpserver"
	"github.com/hongheshan-svg/aiiot/internal/infra"
)

// Readiness fails for the whole announcement, before anything else stops.
func TestAnnouncement(t *testing.T) {
	inf := &infra.Infra{}
	require.NoError(t, inf.Ready(t.Context()))
	a := httpserver.NewAnnouncement(inf, 100*time.Millisecond)
	start := time.Now()
	require.NoError(t, a.Stop(t.Context()))
	require.GreaterOrEqual(t, time.Since(start), 100*time.Millisecond)
	require.Error(t, inf.Ready(t.Context()))

	over, cancel := context.WithCancel(t.Context())
	cancel()
	require.NoError(t, httpserver.NewAnnouncement(inf, time.Hour).Stop(over))
}

func TestWarningsAreNotFailures(t *testing.T) {
	inf := &infra.Infra{}
	inf.AddWarning(func() string { return "" })
	require.Empty(t, inf.Warnings())
	inf.AddWarning(func() string { return "clock" })
	require.Equal(t, []string{"clock"}, inf.Warnings())
	require.NoError(t, inf.Ready(t.Context()))
}
