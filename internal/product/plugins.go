package product

// The checks of the device registry that need the protocol adapters and the
// capabilities. The server roles (app.Host) and the operator commands pass the
// same implementation to device.Options.

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/infra"
)

// plugins implements device.Plugins with adapters and capabilities that serve
// nobody.
type plugins struct {
	checker Checker
	// serves remembers, by capability, whether it serves sub-devices, so that
	// a long-running server does not build one for every registration.
	serves sync.Map
}

var _ device.Plugins = (*plugins)(nil)

// NewPlugins returns what the device registry asks of the adapters and
// capabilities of this server.
func NewPlugins(c Checker) device.Plugins { return &plugins{checker: c} }

// ask builds the adapter of the named protocol. A failure is not a refusal of
// what was entered.
func (p *plugins) ask(name string) (protocol.Adapter, error) {
	a, err := p.checker.adapter(name)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", device.ErrUnchecked, err)
	}
	return a, nil
}

// NormalizeKey implements device.Plugins.
func (p *plugins) NormalizeKey(name, key string) (string, error) {
	a, err := p.ask(name)
	if err != nil {
		return "", err
	}
	if n, ok := a.(protocol.KeyNormalizer); ok {
		return n.NormalizeDeviceKey(key)
	}
	return key, nil
}

// ValidateDeviceConfig implements device.Plugins.
func (p *plugins) ValidateDeviceConfig(name string, product, config json.RawMessage) error {
	a, err := p.ask(name)
	if err != nil {
		return err
	}
	if v, ok := a.(protocol.ConfigValidator); ok {
		return v.ValidateDeviceConfig(product, config)
	}
	return nil
}

// ValidateAddress implements device.Plugins.
func (p *plugins) ValidateAddress(name, address string) error {
	a, err := p.ask(name)
	if err != nil {
		return err
	}
	if v, ok := a.(protocol.AddressValidator); ok {
		return v.ValidateAddress(address)
	}
	return nil
}

// ServesSubDevices implements device.Plugins.
func (p *plugins) ServesSubDevices(name string) (bool, error) {
	if v, ok := p.serves.Load(name); ok {
		return v.(bool), nil
	}
	log := p.checker.log()
	c, err := capability.Registered().BuildOne(name, capability.Env{
		Infra:   &infra.Infra{Config: p.checker.Config, Store: p.checker.Store, Log: log},
		Metrics: prometheus.NewRegistry(), Log: log,
	})
	if err != nil {
		return false, fmt.Errorf("%w: ask the capability: %w", device.ErrUnchecked, err)
	}
	serves := capability.ServesSubDevices(c)
	p.serves.Store(name, serves)
	return serves, nil
}
