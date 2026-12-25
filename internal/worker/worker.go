// Package worker is the worker role: it runs asynchronous and scheduled jobs.
package worker

import (
	"context"
	"log/slog"

	"github.com/hongheshan-svg/aiiot/internal/app"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
)

type role struct{ log *slog.Logger }

// New builds the worker role. So far it only logs that the role is enabled.
func New(h app.Host) (app.Component, error) {
	return &role{log: h.Infra.Log}, nil
}

func (r *role) Name() string { return config.RoleWorker }

func (r *role) Start(context.Context) error {
	r.log.Info("role enabled", "role", r.Name())
	return nil
}

func (r *role) Stop(context.Context) error { return nil }
