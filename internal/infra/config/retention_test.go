package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRetention(t *testing.T) {
	c, err := load(t, "")
	require.NoError(t, err)
	require.Zero(t, c.TSDB.Retention, "unset keeps samples for ever")
	c, err = load(t, "tsdb:\n  retention: 0\n")
	require.NoError(t, err)
	require.Zero(t, c.TSDB.Retention)
	c, err = load(t, "tsdb:\n  retention: 2160h\n")
	require.NoError(t, err)
	require.Equal(t, 90*24*time.Hour, c.TSDB.Retention)
	c, err = load(t, "", "AIIOT_TSDB__RETENTION=1h")
	require.NoError(t, err)
	require.Equal(t, time.Hour, c.TSDB.Retention)
	for _, bad := range []string{"tsdb:\n  retention: 90\n", "tsdb:\n  retention: 59m\n", "tsdb:\n  retention: -1h\n"} {
		_, err = load(t, bad)
		require.ErrorContains(t, err, "tsdb.retention", bad)
	}
}
