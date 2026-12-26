package transport

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestThrottle(t *testing.T) {
	th := &Throttle{Every: time.Hour}
	require.True(t, th.Allow("a"))
	require.False(t, th.Allow("a"))
	require.True(t, th.Allow("b"))
	for i := range 3 * maxThrottled {
		th.Allow(strconv.Itoa(i))
	}
	require.LessOrEqual(t, len(th.last), maxThrottled, "bounded")
}
