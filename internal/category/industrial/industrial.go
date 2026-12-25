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
		// The capabilities are given with the product: none for storing
		// telemetry exists yet. A meter has no session, so only those of its
		// gateway's product see what it reports.
		category.Register(category.Category{
			Name:         name,
			Protocol:     "dtu",
			Provisioning: category.ProvisioningPreregistered,
		})
	}
}
