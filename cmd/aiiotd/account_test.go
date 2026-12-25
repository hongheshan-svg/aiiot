package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAccountCreate(t *testing.T) {
	t.Setenv("AIIOT_DATA_DIR", t.TempDir())
	const password = "a-long-console-password"
	t.Setenv("TEST_CONSOLE_PASSWORD", password)

	out, err := run("account", "create", "--role", "platform_admin", "--username", "root", "--password-env", "TEST_CONSOLE_PASSWORD")
	require.NoError(t, err)
	require.NotContains(t, out, password)

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--role", "platform_admin", "--username", "root", "--password-env", "TEST_CONSOLE_PASSWORD"}, "already taken"},
		{[]string{"--role", "viewer", "--username", "eye", "--password-env", "TEST_CONSOLE_PASSWORD"}, "no tenant yet"},
		{[]string{"--role", "owner", "--username", "eye", "--password-env", "TEST_CONSOLE_PASSWORD"}, "--role"},
		{[]string{"--role", "platform_admin", "--username", "eye"}, "exactly one of"},
		{[]string{"--role", "platform_admin", "--username", "eye", "--password-env", "TEST_UNSET_VARIABLE"}, "is empty"},
		{[]string{"--role", "platform_admin", "--username", "No Such", "--password-env", "TEST_CONSOLE_PASSWORD"}, "--username: invalid format"},
		{[]string{"--role", "platform_admin", "--username", "eye", "--tenant", "x", "--password-env", "TEST_CONSOLE_PASSWORD"}, "has no tenant"},
	} {
		_, err := run(append([]string{"account", "create"}, c.args...)...)
		require.ErrorContains(t, err, c.want, "%v", c.args)
		require.NotContains(t, err.Error(), password)
	}

	_, err = run("tenant", "create", "--name", "Acme", "--slug", "acme")
	require.NoError(t, err)
	cmd := newRootCmd()
	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stdout)
	cmd.SetIn(strings.NewReader(password + "\n"))
	cmd.SetArgs([]string{"account", "create", "--role", "tenant_admin", "--username", "boss", "--password-stdin", "--json"})
	require.NoError(t, cmd.Execute())
	require.Contains(t, stdout.String(), `"role":"tenant_admin"`)
	require.NotContains(t, stdout.String(), password)
}
