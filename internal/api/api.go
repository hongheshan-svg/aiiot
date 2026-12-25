// Package api is the api role: it serves the admin and app REST API.
package api

import (
	"context"
	"log/slog"

	"github.com/hongheshan-svg/aiiot/internal/app"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
)

type role struct{ log *slog.Logger }

// New builds the api role. So far it only logs that the role is enabled.
func New(h app.Host) (app.Component, error) {
	return &role{log: h.Infra.Log}, nil
}

func (r *role) Name() string { return config.RoleAPI }

func (r *role) Start(context.Context) error {
	r.log.Info("role enabled", "role", r.Name())
	return nil
}

func (r *role) Stop(context.Context) error { return nil }
