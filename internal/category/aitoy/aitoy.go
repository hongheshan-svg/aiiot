// Package aitoy registers the category of AI toys: they talk the xiaozhi
// protocol, hold conversations and are bound to their owner by activation code.
package aitoy

import "github.com/hongheshan-svg/aiiot/internal/category"

// Name of the category.
const Name = "ai_toy"

func init() {
	category.Register(category.Category{
		Name:         Name,
		Protocol:     "xiaozhi",
		Capabilities: []string{"voice"},
		Provisioning: category.ProvisioningActivationCode,
	})
}
