package category_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/category"
)

// The registry lives as long as the process, so with -count the category is
// registered once.
var capabilities = []string{"telemetry"}

func init() {
	category.Register(category.Category{Name: "meter", Protocol: "modbus", Capabilities: capabilities,
		Provisioning: category.ProvisioningPreregistered})
}

func TestRegistry(t *testing.T) {
	generic, ok := category.Lookup(category.Generic)
	require.True(t, ok)
	require.Equal(t, category.Category{Name: "generic", Provisioning: category.ProvisioningActivationCode,
		Display: category.DisplayDefaults{Icon: "device", Words: "display.generic"}}, generic)

	capabilities[0] = "changed"
	got, ok := category.Lookup("meter")
	require.True(t, ok)
	require.Equal(t, []string{"telemetry"}, got.Capabilities, "a copy")
	require.Equal(t, []string{"generic", "meter"}, category.Names())

	for name, c := range map[string]category.Category{
		"no name":      {},
		"twice":        {Name: "meter"},
		"provisioning": {Name: "a", Provisioning: "magic"},
		"thing model":  {Name: "b", ThingModel: json.RawMessage(`{"properties":[{}]}`)},
	} {
		require.Panics(t, func() { category.Register(c) }, name)
	}
	_, ok = category.Lookup("a")
	require.False(t, ok)
}
