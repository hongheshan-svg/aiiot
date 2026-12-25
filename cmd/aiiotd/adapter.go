package main

// What the operator commands ask of the protocol adapters. No adapter is named
// here: each says by its optional interfaces what it can do.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/product"
)

// adapter builds an adapter that serves nobody, for its optional interfaces.
func (o *operator) adapter(name string) (protocol.Adapter, error) {
	log := slog.New(slog.NewTextHandler(o.errs, &slog.HandlerOptions{Level: slog.LevelWarn}))
	return protocol.Registered().BuildOne(name, protocol.Env{
		Infra: &infra.Infra{Config: o.cfg, Store: o.store, Log: log}, Log: log,
	})
}

func (o *operator) checker() product.Checker {
	log := slog.New(slog.NewTextHandler(o.errs, &slog.HandlerOptions{Level: slog.LevelWarn}))
	return product.Checker{Config: o.cfg, Store: o.store, Log: log}
}

func (o *operator) checkProductConfig(p *ent.Product, config json.RawMessage) error {
	return o.checker().CheckConfig(p, config)
}

// checkDeviceConfig checks the configuration of a device of p; nil means an
// empty one.
func (o *operator) checkDeviceConfig(p *ent.Product, config json.RawMessage) error {
	return o.checker().CheckDeviceConfig(p, config)
}

// checkModel checks that the configuration and the thing model of a product of p
// go together, as they are going to be stored.
func (o *operator) checkModel(p *ent.Product, config, model json.RawMessage) error {
	return o.checker().CheckModel(p, config, model)
}

// checkAddress checks the address of a device behind a gateway of the product p.
func (o *operator) checkAddress(p *ent.Product, address string) error {
	a, err := o.adapter(p.Protocol)
	if err != nil {
		return err
	}
	if v, ok := a.(protocol.AddressValidator); ok {
		if err := v.ValidateAddress(address); err != nil {
			return fmt.Errorf("--address: %w", err)
		}
	}
	return nil
}

// deviceKey returns the key in the form the product's adapter uses.
func (o *operator) deviceKey(p *ent.Product, key string) (string, error) {
	key, err := o.checker().DeviceKey(p, key)
	if _, refused := errors.AsType[*product.Invalid](err); refused {
		return "", fmt.Errorf("--key: %w", err)
	}
	return key, err
}
