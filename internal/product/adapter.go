package product

// What is asked of the protocol adapters. No adapter is named here: each says
// by its optional interfaces what it can do.

import (
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
)

// Checker builds adapters that serve nobody, to use their optional interfaces.
type Checker struct {
	Config *config.Config
	Store  *store.Store
	Log    *slog.Logger
}

func (c Checker) adapter(name string) (protocol.Adapter, error) {
	log := c.Log
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return protocol.Registered().BuildOne(name, protocol.Env{
		Infra: &infra.Infra{Config: c.Config, Store: c.Store, Log: log}, Log: log,
	})
}

func (c Checker) validator(p *ent.Product) (protocol.ConfigValidator, error) {
	a, err := c.adapter(p.Protocol)
	if err != nil {
		return nil, err
	}
	v, _ := a.(protocol.ConfigValidator)
	return v, nil
}

// CheckConfig asks the adapter of p whether config can be the protocol
// configuration of the product. A refusal is an *Invalid.
func (c Checker) CheckConfig(p *ent.Product, config json.RawMessage) error {
	v, err := c.validator(p)
	if err != nil || v == nil {
		return err
	}
	if err := v.ValidateProductConfig(config); err != nil {
		return invalid("protocol_config", NotAllowed, fmt.Errorf("the protocol configuration of the product: %w", err))
	}
	return nil
}

// CheckDeviceConfig checks the configuration of a device of p; nil means an
// empty one.
func (c Checker) CheckDeviceConfig(p *ent.Product, config json.RawMessage) error {
	v, err := c.validator(p)
	if err != nil || v == nil {
		return err
	}
	if config == nil {
		config = json.RawMessage(`{}`)
	}
	if err := v.ValidateDeviceConfig(p.ProtocolConfig, config); err != nil {
		return invalid("protocol_config", NotAllowed, fmt.Errorf("the protocol configuration of the device: %w", err))
	}
	return nil
}

// CheckModel checks that the configuration and the thing model of a product of p
// go together, as they are going to be stored.
func (c Checker) CheckModel(p *ent.Product, config, model json.RawMessage) error {
	a, err := c.adapter(p.Protocol)
	if err != nil {
		return err
	}
	v, ok := a.(protocol.ModelValidator)
	if !ok {
		return nil
	}
	m, err := core.ParseThingModel(model)
	if err != nil {
		return invalid("thing_model", InvalidFormat, fmt.Errorf("the thing model of the product: %w", err))
	}
	if err := v.ValidateProductModel(config, m); err != nil {
		return invalid("protocol_config", NotAllowed,
			fmt.Errorf("the protocol configuration and the thing model of the product: %w", err))
	}
	return nil
}

// DeviceKey returns the key in the form the adapter of p uses.
func (c Checker) DeviceKey(p *ent.Product, key string) (string, error) {
	a, err := c.adapter(p.Protocol)
	if err != nil {
		return "", err
	}
	n, ok := a.(protocol.KeyNormalizer)
	if !ok {
		return key, nil
	}
	out, err := n.NormalizeDeviceKey(key)
	if err != nil {
		return "", invalid("device_key", InvalidFormat, err)
	}
	return out, nil
}

// ConnectionInfo is one line of what to set in the devices of a product.
type ConnectionInfo struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Describe returns what the adapter of p says about how its devices connect. A
// product whose adapter is not part of this server has nothing to say.
func (c Checker) Describe(p *ent.Product) ([]ConnectionInfo, error) {
	out := []ConnectionInfo{}
	if !hasProtocol(p.Protocol) {
		return out, nil
	}
	a, err := c.adapter(p.Protocol)
	if err != nil {
		return nil, err
	}
	d, ok := a.(protocol.ConnectionDescriber)
	if !ok {
		return out, nil
	}
	for _, i := range d.DescribeConnection(&core.Product{
		ID: p.ID, TenantID: p.TenantID, Key: p.Key, Name: p.Name, Category: p.Category, Protocol: p.Protocol,
		Capabilities: p.Capabilities, ProtocolConfig: p.ProtocolConfig,
	}) {
		out = append(out, ConnectionInfo{Name: i.Name, Value: i.Value})
	}
	return out, nil
}

// AdapterInfo is what an adapter can do, as far as its interfaces say.
type AdapterInfo struct {
	Name string
	// ChecksConfig: it validates protocol_config.
	ChecksConfig bool
	// ChecksModel: its protocol_config refers to the thing model.
	ChecksModel bool
	// ChecksAddresses: devices behind its gateways have addresses of a fixed form.
	ChecksAddresses bool
	// NormalizesKeys: its devices identify themselves in a fixed form.
	NormalizesKeys bool
	// DescribesConnection: it says what to set in the devices.
	DescribesConnection bool
}

// Adapters lists the protocol adapters of this server, by name.
func (c Checker) Adapters() ([]AdapterInfo, error) {
	var out []AdapterInfo
	for _, name := range protocol.Registered().Names() {
		a, err := c.adapter(name)
		if err != nil {
			return nil, err
		}
		i := AdapterInfo{Name: name}
		_, i.ChecksConfig = a.(protocol.ConfigValidator)
		_, i.ChecksModel = a.(protocol.ModelValidator)
		_, i.ChecksAddresses = a.(protocol.AddressValidator)
		_, i.NormalizesKeys = a.(protocol.KeyNormalizer)
		_, i.DescribesConnection = a.(protocol.ConnectionDescriber)
		out = append(out, i)
	}
	return out, nil
}

// Capabilities lists the capabilities of this server, by name.
func Capabilities() []string { return capability.Registered().Names() }

func hasProtocol(name string) bool {
	for _, n := range protocol.Registered().Names() {
		if n == name {
			return true
		}
	}
	return false
}
