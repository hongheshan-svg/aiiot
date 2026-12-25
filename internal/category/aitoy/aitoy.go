// Package aitoy registers the category of AI toys: they talk the xiaozhi
// protocol, hold conversations and are bound to their owner by activation code.
package aitoy

import (
	_ "embed"

	"github.com/hongheshan-svg/aiiot/internal/category"
)

// Name of the category.
const Name = "ai_toy"

// thingModel backs the usual properties with the common tools of the
// xiaozhi-esp32 firmware, and hides those of its tools that take an address to
// load from or to send to. Names are left to the clients, which know the
// language.
//
//go:embed thing_model.json
var thingModel []byte

func init() {
	category.Register(category.Category{
		Name:         Name,
		Protocol:     "xiaozhi",
		Capabilities: []string{"voice", "mcp", "telemetry"},
		Provisioning: category.ProvisioningActivationCode,
		ThingModel:   thingModel,
		Display: category.DisplayDefaults{Icon: "toy", Words: "display.ai_toy",
			Names: "names.ai_toy", Card: []string{"battery", "volume"}},
	})
}
