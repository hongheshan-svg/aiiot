package bus_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
)

func TestDedupWindow(t *testing.T) {
	require.Equal(t, 2*time.Minute, bus.StreamConfig{}.DedupWindow())
	require.Equal(t, 2*time.Minute, bus.StreamConfig{MaxAge: time.Hour}.DedupWindow())
	require.Equal(t, time.Minute, bus.StreamConfig{MaxAge: time.Minute}.DedupWindow())
	require.Equal(t, time.Second, bus.StreamConfig{MaxAge: time.Minute, DuplicateWindow: time.Second}.DedupWindow())
}
