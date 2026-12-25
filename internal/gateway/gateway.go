// Package gateway is the gateway role: it terminates device connections and runs their sessions.
package gateway

import (
	"context"
	"log/slog"

	"github.com/hongheshan-svg/aiiot/internal/app"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
)

type role struct{ log *slog.Logger }

// New builds the gateway role. So far it only logs that the role is enabled.
func New(h app.Host) (app.Component, error) {
	return &role{log: h.Infra.Log}, nil
}

func (r *role) Name() string { return config.RoleGateway }

func (r *role) Start(context.Context) error {
	r.log.Info("role enabled", "role", r.Name())
	return nil
}

func (r *role) Stop(context.Context) error { return nil }
