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

func init() {
	for _, name := range []string{Gateway, Meter} {
		// What a meter measures is recorded because its own product lists
		// telemetry; the gateway's covers what the gateway itself reports.
		category.Register(category.Category{
			Name:         name,
			Protocol:     "dtu",
			Capabilities: []string{"telemetry"},
			Provisioning: category.ProvisioningPreregistered,
		})
	}
}
