package main

// What the operator commands ask of the protocol adapters. No adapter is named
// here: each says by its optional interfaces what it can do.

import (
	"encoding/json"
	"log/slog"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/product"
)

// adapter builds an adapter that serves nobody, for its optional interfaces.
func (o *operator) adapter(name string) (protocol.Adapter, error) {
	inf := &infra.Infra{Config: o.cfg, Store: o.store, Log: o.log()}
	return protocol.Registered().BuildOne(name, protocol.Env{Infra: inf, Log: inf.Log})
}

// log is where plugins built for an operator command report.
func (o *operator) log() *slog.Logger {
	return slog.New(slog.NewTextHandler(o.errs, &slog.HandlerOptions{Level: slog.LevelWarn}))
}

func (o *operator) checker() product.Checker {
	return product.Checker{Config: o.cfg, Store: o.store, Log: o.log()}
}

// devicePlugins checks what an operator command enters, as the server does.
func (o *operator) devicePlugins() device.Plugins { return product.NewPlugins(o.checker()) }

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
