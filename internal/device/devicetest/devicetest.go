// Package devicetest has what tests of other packages need of the device
// registry. Nothing outside tests may import it.
package devicetest

import (
	"encoding/json"

	"github.com/hongheshan-svg/aiiot/internal/device"
)

// Permissive is a device.Plugins that accepts everything, for tests that are
// about something else than these checks.
type Permissive struct{}

var _ device.Plugins = Permissive{}

// NormalizeKey implements device.Plugins.
func (Permissive) NormalizeKey(_, key string) (string, error) { return key, nil }

// ValidateDeviceConfig implements device.Plugins.
func (Permissive) ValidateDeviceConfig(string, json.RawMessage, json.RawMessage) error { return nil }

// ValidateAddress implements device.Plugins.
func (Permissive) ValidateAddress(string, string) error { return nil }

// ServesSubDevices implements device.Plugins.
func (Permissive) ServesSubDevices(string) (bool, error) { return true, nil }

// Options are the options of a registry with those checks.
func Options() device.Options { return device.Options{Plugins: Permissive{}} }
