package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// What an operator types for a gateway and its meters is checked when it is
// stored.
func TestIndustrialChecks(t *testing.T) {
	t.Setenv("AIIOT_DATA_DIR", t.TempDir())
	ok := func(args ...string) string {
		t.Helper()
		out, err := run(args...)
		require.NoError(t, err, "%s", out)
		return out
	}
	fails := func(want string, args ...string) {
		t.Helper()
		out, err := run(args...)
		require.ErrorContains(t, err, want, "%s", out)
	}
	model := func(properties string) string {
		file := filepath.Join(t.TempDir(), "model.json")
		require.NoError(t, os.WriteFile(file, []byte(`{"properties":[`+properties+`]}`), 0o600))
		return file
	}
	const volts, setpoint = `{"id":"volts","type":"float","access":"r"}`, `{"id":"setpoint","type":"float","access":"rw"}`
	table := `{"points":[{"id":"volts","function":3,"address":0,"type":"uint16","scale":0.1},
		{"id":"setpoint","function":3,"address":1,"type":"uint16","access":"rw"}]}`

	ok("tenant", "create", "--name", "Plant", "--slug", "plant")
	ok("product", "create", "--name", "Gateway", "--key", "gw", "--category", "industrial_gateway")
	ok("product", "create", "--name", "Meter", "--key", "meter", "--category", "modbus_meter")

	// The table and the model agree, whichever of them is saved.
	fails(`no property "volts"`, "product", "set", "meter", "--protocol-config", table)
	ok("product", "set", "meter", "--model-file", model(volts+","+setpoint))
	ok("product", "set", "meter", "--protocol-config", table)
	fails(`no property "setpoint"`, "product", "set", "meter", "--model-file", model(volts))
	fails(`access "rw"`, "product", "set", "meter", "--model-file", model(volts+`,{"id":"setpoint","type":"float","access":"r"}`))
	fails("of type float", "product", "set", "meter", "--model-file", model(setpoint+`,{"id":"volts","type":"int","access":"r"}`))
	// Both at once change together.
	ok("product", "set", "meter", "--model-file", model(volts),
		"--protocol-config", `{"points":[{"id":"volts","function":3,"address":0,"type":"uint16"}]}`)
	// A misspelt field is not passed over.
	fails(`unknown field "mn"`, "product", "set", "meter", "--model-file", model(`{"id":"volts","type":"float","access":"r","mn":1}`))

	// An address is checked when it is entered.
	ok("device", "add", "--product", "gw", "--key", "SN-1")
	for _, bad := range []string{"0", "248", "01", "meter"} {
		fails("Modbus unit", "device", "add", "--product", "meter", "--key", "M", "--parent", "SN-1", "--address", bad)
	}
	ok("device", "add", "--product", "meter", "--key", "M", "--parent", "SN-1", "--address", "247")
	var devices []map[string]any
	require.NoError(t, json.Unmarshal([]byte(ok("device", "list", "--json")), &devices))
	require.Len(t, devices, 2)
}
