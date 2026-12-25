// Package category is the registry of product categories. A category says what a
// new product of a kind of hardware starts with. It names protocols and
// capabilities but imports neither, so that a category can be added without
// touching the core. A category lives in a subpackage, registers itself, and is
// imported in cmd/aiiotd/plugins.go.
package category

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/hongheshan-svg/aiiot/internal/core"
)

// The ways the devices of a product come into being.
const (
	// ProvisioningActivationCode: a device checks in, gets a six-digit code and a
	// person confirms it.
	ProvisioningActivationCode = "activation_code"
	// ProvisioningPreregistered: an operator enters the devices beforehand. A
	// check-in never creates one and no device gets a code.
	ProvisioningPreregistered = "preregistered"
)

// Generic is the built-in category, without defaults.
const Generic = "generic"

// Category is the defaults of a new product. Empty fields have no default.
type Category struct {
	Name string
	// Protocol is the name of a protocol adapter.
	Protocol string
	// Capabilities are names of capabilities.
	Capabilities []string
	// Provisioning is one of the Provisioning constants; Register fills in
	// ProvisioningActivationCode for an empty one.
	Provisioning string
	// ThingModel is a thing model in JSON; nil means an empty one.
	ThingModel json.RawMessage
	// Display is how the app shows a product that has no settings of its own.
	Display DisplayDefaults
}

// genericDisplay shows what no category says anything about.
var genericDisplay = DisplayDefaults{Icon: "device", Words: "display.generic"}

var (
	mu       sync.RWMutex
	registry = map[string]Category{Generic: {Name: Generic, Provisioning: ProvisioningActivationCode,
		Display: genericDisplay}}
)

// Register adds a category. It panics on an empty or duplicate name, an unknown
// way of provisioning or an invalid thing model, all of which are programming
// errors.
func Register(c Category) {
	if c.Provisioning == "" {
		c.Provisioning = ProvisioningActivationCode
	}
	if c.Name == "" {
		panic("category: Register needs a name")
	}
	if c.Provisioning != ProvisioningActivationCode && c.Provisioning != ProvisioningPreregistered {
		panic(fmt.Sprintf("category %q: unknown provisioning %q", c.Name, c.Provisioning))
	}
	if _, err := core.ParseThingModel(c.ThingModel); err != nil {
		panic(fmt.Sprintf("category %q: %v", c.Name, err))
	}
	mu.Lock()
	defer mu.Unlock()
	if _, dup := registry[c.Name]; dup {
		panic(fmt.Sprintf("category: %q registered twice", c.Name))
	}
	registry[c.Name] = c.clone()
}

// Lookup returns the category with that name.
func Lookup(name string) (Category, bool) {
	mu.RLock()
	defer mu.RUnlock()
	c, ok := registry[name]
	return c.clone(), ok
}

// Names returns the names of the registered categories, sorted.
func Names() []string {
	mu.RLock()
	defer mu.RUnlock()
	return slices.Sorted(maps.Keys(registry))
}

func (c Category) clone() Category {
	c.Capabilities = slices.Clone(c.Capabilities)
	c.ThingModel = slices.Clone(c.ThingModel)
	c.Display = c.Display.clone()
	return c
}
