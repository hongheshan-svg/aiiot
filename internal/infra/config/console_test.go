package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestConsole(t *testing.T) {
	c, err := Load("")
	require.NoError(t, err)
	require.Equal(t, Console{Enabled: true, Path: "/admin/"}, c.Console)
	for given, want := range map[string]string{"/console": "/console/", "/ops/ui/": "/ops/ui/", "": "/admin/"} {
		t.Setenv("AIIOT_CONSOLE__PATH", given)
		c, err = Load("")
		require.NoError(t, err, given)
		require.Equal(t, want, c.Console.Path, given)
	}
	for _, bad := range []string{"/", "admin/", "//x/", "/a/../b/", "/api/", "/api/console/", "/d/", "/files/", "/xiaozhi/",
		"/healthz/", "/readyz/", "/firmware/", "/a b/", "/{x}/", "/*/"} {
		t.Setenv("AIIOT_CONSOLE__PATH", bad)
		_, err = Load("")
		require.ErrorContains(t, err, "console.path", bad)
	}
	// A path that is not served is not checked.
	t.Setenv("AIIOT_CONSOLE__ENABLED", "false")
	c, err = Load("")
	require.NoError(t, err)
	require.False(t, c.Console.Enabled)
}
