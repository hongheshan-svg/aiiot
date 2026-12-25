package main

// The checks of the device registry that need the protocol adapters and the
// capabilities. The operator commands and the server roles (app.Host) pass them
// to device.Options.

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

// devicePlugins implements device.Plugins with adapters and capabilities that
// serve nobody.
type devicePlugins struct {
	infra *infra.Infra
	// serves remembers, by capability, whether it serves sub-devices, so that
	// a long-running server does not build one for every registration.
	serves sync.Map
}

var _ device.Plugins = (*devicePlugins)(nil)

func newDevicePlugins(inf *infra.Infra) *devicePlugins { return &devicePlugins{infra: inf} }

// devicePlugins checks what an operator command enters.
func (o *operator) devicePlugins() device.Plugins {
	return newDevicePlugins(&infra.Infra{Config: o.cfg, Store: o.store, Log: o.log()})
}

// NormalizeKey implements device.Plugins.
func (p *devicePlugins) NormalizeKey(name, key string) (string, error) {
	a, err := buildAdapter(p.infra, name)
	if err != nil {
		return "", err
	}
	if n, ok := a.(protocol.KeyNormalizer); ok {
		return n.NormalizeDeviceKey(key)
	}
	return key, nil
}

// ValidateDeviceConfig implements device.Plugins.
func (p *devicePlugins) ValidateDeviceConfig(name string, product, config json.RawMessage) error {
	a, err := buildAdapter(p.infra, name)
	if err != nil {
		return err
	}
	if v, ok := a.(protocol.ConfigValidator); ok {
		return v.ValidateDeviceConfig(product, config)
	}
	return nil
}

// ValidateAddress implements device.Plugins.
func (p *devicePlugins) ValidateAddress(name, address string) error {
	a, err := buildAdapter(p.infra, name)
	if err != nil {
		return err
	}
	if v, ok := a.(protocol.AddressValidator); ok {
		return v.ValidateAddress(address)
	}
	return nil
}

// ServesSubDevices implements device.Plugins.
func (p *devicePlugins) ServesSubDevices(name string) (bool, error) {
	if v, ok := p.serves.Load(name); ok {
		return v.(bool), nil
	}
	c, err := capability.Registered().BuildOne(name, capability.Env{
		Infra: p.infra, Metrics: prometheus.NewRegistry(), Log: p.infra.Log,
	})
	if err != nil {
		return false, fmt.Errorf("ask the capability: %w", err)
	}
	serves := capability.ServesSubDevices(c)
	p.serves.Store(name, serves)
	return serves, nil
}
