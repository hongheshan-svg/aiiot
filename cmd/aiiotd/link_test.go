package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// The opt-in of a product, what a write over a plain link is told, and what may
// sit behind a gateway.
func TestLinkEncryptionCommands(t *testing.T) {
	t.Setenv("AIIOT_DATA_DIR", t.TempDir())
	ok := func(args ...string) string {
		t.Helper()
		out, err := run(args...)
		require.NoError(t, err, "%s", out)
		return out
	}
	object := func(args ...string) map[string]any {
		t.Helper()
		out := ok(append(args, "--json")...)
		m := map[string]any{}
		require.NoError(t, json.Unmarshal([]byte(out[slices.Index([]byte(out), '{'):]), &m), "%s", out)
		return m
	}
	ok("tenant", "create", "--name", "Plant", "--slug", "plant")
	const warning = "warning: devices of this product can be controlled over connections that are not encrypted"
	require.NotContains(t, ok("product", "create", "--name", "Gateway", "--key", "gw", "--category", "industrial_gateway"), warning)
	require.Equal(t, false, object("product", "set", "gw")["allow_plaintext_control"])
	require.Contains(t, ok("product", "set", "gw", "--allow-plaintext-control"), warning)
	require.Equal(t, true, object("product", "set", "gw", "--require-proof=false")["allow_plaintext_control"], "what is not given stays")
	require.Equal(t, false, object("product", "set", "gw", "--allow-plaintext-control=false")["allow_plaintext_control"])
	require.Equal(t, true, object("product", "create", "--name", "Open", "--key", "open", "--category", "industrial_gateway",
		"--allow-plaintext-control")["allow_plaintext_control"])

	// A capability that serves no device behind a gateway keeps a product from
	// sitting behind one.
	ok("product", "create", "--name", "Talker", "--key", "talker", "--category", "generic", "--protocol", "dtu",
		"--capability", "voice", "--provisioning", "preregistered")
	gw := object("device", "add", "--product", "gw", "--key", "SN-1")
	require.Nil(t, gw["link_encrypted"], "offline")
	out, err := run("device", "add", "--product", "talker", "--key", "t", "--parent", "SN-1", "--address", "1")
	require.ErrorContains(t, err, "cannot serve a device behind a gateway", "%s", out)

	ok("product", "create", "--name", "Meter", "--key", "meter", "--category", "modbus_meter")
	file := filepath.Join(t.TempDir(), "model.json")
	require.NoError(t, os.WriteFile(file, []byte(`{"properties":[{"id":"setpoint","type":"float","access":"rw"}]}`), 0o600))
	ok("product", "set", "meter", "--model-file", file)
	meter := object("device", "add", "--product", "meter", "--key", "M1", "--parent", "SN-1", "--address", "1")
	// Nothing is known of the link of a device that is away: the write waits.
	out = ok("device", "write", "M1", "--set", "setpoint=1")
	require.Contains(t, out, "link_not_encrypted")
	require.NotEmpty(t, meter["device_id"])
}
