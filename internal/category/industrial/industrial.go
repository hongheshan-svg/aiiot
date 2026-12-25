// Package industrial registers the categories of industrial hardware: a
// gateway that the platform's DTU protocol serves, and a Modbus meter behind
// it. Both are registered by an operator beforehand.
package industrial

import "github.com/hongheshan-svg/aiiot/internal/category"

// Names of the categories.
const (
	Gateway = "industrial_gateway"
	Meter   = "modbus_meter"
)

// What is controlled here drives machines: the app asks before it does.
func init() {
	for name, icon := range map[string]string{Gateway: "gateway", Meter: "meter"} {
		// What a meter measures is recorded because its own product lists
		// telemetry; the gateway's covers what the gateway itself reports.
		category.Register(category.Category{
			Name:         name,
			Protocol:     "dtu",
			Capabilities: []string{"telemetry"},
			Provisioning: category.ProvisioningPreregistered,
			Display:      category.DisplayDefaults{Icon: icon, Words: "display." + name, ConfirmControls: true},
		})
	}
}
