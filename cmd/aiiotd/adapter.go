package main

// What the operator commands ask of the protocol adapters. No adapter is named
// here: each says by its optional interfaces what it can do.

import (
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
)

// adapter builds an adapter that serves nobody, for its optional interfaces.
func (o *operator) adapter(name string) (protocol.Adapter, error) {
	return buildAdapter(&infra.Infra{Config: o.cfg, Store: o.store, Log: o.log()}, name)
}

// log is where plugins built for an operator command report.
func (o *operator) log() *slog.Logger {
	return slog.New(slog.NewTextHandler(o.errs, &slog.HandlerOptions{Level: slog.LevelWarn}))
}

func buildAdapter(inf *infra.Infra, name string) (protocol.Adapter, error) {
	return protocol.Registered().BuildOne(name, protocol.Env{Infra: inf, Log: inf.Log})
}

func (o *operator) validator(p *ent.Product) (protocol.ConfigValidator, error) {
	a, err := o.adapter(p.Protocol)
	if err != nil {
		return nil, err
	}
	v, _ := a.(protocol.ConfigValidator)
	return v, nil
}

func (o *operator) checkProductConfig(p *ent.Product, config json.RawMessage) error {
	v, err := o.validator(p)
	if err != nil || v == nil {
		return err
	}
	if err := v.ValidateProductConfig(config); err != nil {
		return fmt.Errorf("the protocol configuration of the product: %w", err)
	}
	return nil
}

// checkDeviceConfig checks the configuration of a device of p; nil means an
// empty one.
func (o *operator) checkDeviceConfig(p *ent.Product, config json.RawMessage) error {
	v, err := o.validator(p)
	if err != nil || v == nil {
		return err
	}
	if config == nil {
		config = json.RawMessage(`{}`)
	}
	if err := v.ValidateDeviceConfig(p.ProtocolConfig, config); err != nil {
		return fmt.Errorf("the protocol configuration of the device: %w", err)
	}
	return nil
}

// checkModel checks that the configuration and the thing model of a product of p
// go together, as they are going to be stored.
func (o *operator) checkModel(p *ent.Product, config, model json.RawMessage) error {
	a, err := o.adapter(p.Protocol)
	if err != nil {
		return err
	}
	v, ok := a.(protocol.ModelValidator)
	if !ok {
		return nil
	}
	m, err := core.ParseThingModel(model)
	if err != nil {
		return fmt.Errorf("the thing model of the product: %w", err)
	}
	if err := v.ValidateProductModel(config, m); err != nil {
		return fmt.Errorf("the protocol configuration and the thing model of the product: %w", err)
	}
	return nil
}
