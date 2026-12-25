package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
)

// A category names plugins by name only: they must exist in this binary.
func TestCategoriesNamePlugins(t *testing.T) {
	require.Contains(t, category.Names(), "ai_toy")
	for _, name := range category.Names() {
		c, _ := category.Lookup(name)
		if c.Protocol != "" {
			require.True(t, slices.Contains(protocol.Registered().Names(), c.Protocol), "%s: %s", name, c.Protocol)
		}
		for _, have := range c.Capabilities {
			require.True(t, slices.Contains(capability.Registered().Names(), have), "%s: %s", name, have)
		}
	}
}

func TestProductAndDeviceCommands(t *testing.T) {
	t.Setenv("AIIOT_DATA_DIR", t.TempDir())
	must := func(args ...string) map[string]any {
		t.Helper()
		out, err := run(append(args, "--json")...)
		require.NoError(t, err, "%s", out)
		// Warnings of setup precede the object.
		m := map[string]any{}
		require.NoError(t, json.Unmarshal([]byte(out[slices.Index([]byte(out), '{'):]), &m), "%s", out)
		return m
	}
	fails := func(want string, args ...string) {
		t.Helper()
		out, err := run(args...)
		require.ErrorContains(t, err, want, "%s", out)
	}

	setup := must("setup")
	toy := must("product", "set", setup["product_key"].(string))
	require.Equal(t, []any{"ai_toy", "xiaozhi", "activation_code", setup["agent_id"]},
		[]any{toy["category"], toy["protocol"], toy["provisioning"], toy["default_agent_id"]})
	fails("not preregistered", "device", "add", "--product", toy["product_key"].(string), "--key", "k")

	fails("unknown category", "product", "create", "--name", "x", "--category", "robot")
	fails("give --protocol", "product", "create", "--name", "x", "--category", "generic")
	fails("--provisioning", "product", "create", "--name", "x", "--provisioning", "magic")
	meter := must("product", "create", "--name", "Meter", "--key", "meter", "--category", "generic",
		"--protocol", meterProtocol, "--provisioning", "preregistered")
	require.Nil(t, meter["default_agent_id"])
	// The category's defaults, the agent given: it is changed by setting again.
	second := must("product", "create", "--name", "Toy 2", "--agent", setup["agent_id"].(string))
	require.Equal(t, setup["agent_id"], second["default_agent_id"])
	other := must("agent", "create", "--name", "Other")["agent_id"].(string)
	require.Equal(t, other, must("product", "set", second["product_key"].(string), "--agent", other)["default_agent_id"])
	require.Equal(t, other, must("product", "set", second["product_key"].(string))["default_agent_id"])
	// A character can be told to stay quiet when it hears its wake word.
	quiet := must("agent", "create", "--name", "Quiet", "--wake-reply=false")["agent_id"].(string)
	must("agent", "set", quiet, "--wake-reply=true", "--greeting", "Hello")
	fails("--greeting or --wake-reply", "agent", "set", quiet)
	fails("there is no character", "agent", "set", "0190a6a0-0000-7000-8000-000000000000", "--wake-reply=false")
	must("product", "set", "meter", "--protocol-config", `{"registers":[1]}`)
	fails("JSON object", "product", "set", "meter", "--protocol-config", `[1]`)
	fails("language", "voice", "create", "--name", "v", "--provider", "p", "--voice-id", "v")

	site := must("group", "create", "--name", "Plant", "--kind", "site")["group_id"].(string)
	must("group", "create", "--name", "Hall", "--parent", site)
	fails("does not exist", "group", "create", "--name", "x", "--parent", "0190a6a0-0000-7000-8000-000000000000")
	out, err := run("group", "list")
	require.NoError(t, err)
	require.Contains(t, out, site+"\t-\tsite\tPlant")
	require.Contains(t, out, site+"\t-\tHall")

	config := filepath.Join(t.TempDir(), "slave.json")
	require.NoError(t, os.WriteFile(config, []byte(`{"slave":2}`), 0o600))
	gateway := must("device", "add", "--product", "meter", "--key", "gw", "--serial", "SN1", "--group", site)
	require.Equal(t, "inactive", gateway["status"])
	child := must("device", "add", "--product", "meter", "--key", "m1", "--parent", "gw", "--address", "2",
		"--protocol-config-file", config, "--name", "Meter 1")
	require.Equal(t, gateway["device_id"], child["parent_id"])
	fails("already has a device", "device", "add", "--product", "meter", "--key", "m1")
	fails("at this address", "device", "add", "--product", "meter", "--key", "m2", "--parent", "gw", "--address", "2")
	fails("go together", "device", "add", "--product", "meter", "--key", "m2", "--address", "3")
	fails("behind a gateway", "device", "add", "--product", "meter", "--key", "m2", "--parent", "m1", "--address", "3")

	changed := must("device", "set", "m1", "--name", "Main meter", "--group", site, "--protocol-config", `{"slave":3}`)
	require.Equal(t, []any{"Main meter", site}, []any{changed["name"], changed["group_id"]})
	changed = must("device", "set", child["device_id"].(string), "--group", "")
	require.Nil(t, changed["group_id"])
	require.Equal(t, "Main meter", changed["name"], "what is not given stays")
	fails("there is no device", "device", "set", "nobody", "--name", "x")
	fails("does not exist", "device", "set", "m1", "--group", "0190a6a0-0000-7000-8000-000000000000")
}
