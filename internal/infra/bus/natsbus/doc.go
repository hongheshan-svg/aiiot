// Package natsbus will implement the bus on NATS, embedded or external.
package natsbus

import (
	"context"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

func init() {
	bus.Register(config.BusEmbedded, open)
	bus.Register(config.BusNATS, open)
}

func open(context.Context, config.Bus, bus.Env) (bus.Bus, error) {
	return nil, driver.ErrNotImplemented
}
