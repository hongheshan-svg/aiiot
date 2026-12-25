// Package worker is the worker role: it runs asynchronous and scheduled jobs.
package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/app"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// sweepInterval is how often queued commands are swept. Every worker node does
// it: the sweep is made of conditional updates.
const sweepInterval = time.Minute

type role struct {
	log      *slog.Logger
	store    *store.Store // nil in tests that need no database
	interval time.Duration

	stop context.CancelFunc
	done chan struct{}
}

// New builds the worker role.
func New(h app.Host) (app.Component, error) {
	return &role{log: h.Infra.Log, store: h.Infra.Store, interval: sweepInterval}, nil
}

func (r *role) Name() string { return config.RoleWorker }

func (r *role) Start(context.Context) error {
	r.log.Info("role enabled", "role", r.Name())
	if r.store == nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.stop, r.done = cancel, make(chan struct{})
	go r.run(ctx)
	return nil
}

func (r *role) run(ctx context.Context) {
	defer close(r.done)
	t := time.NewTicker(r.interval)
	defer t.Stop()
	for {
		r.sweep(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// sweep expires commands that waited too long and fails those of nodes that
// died while delivering them.
func (r *role) sweep(ctx context.Context) {
	n, err := downlink.SweepCommands(tenancy.Bypass(ctx, tenancy.Background), r.store)
	switch {
	case err != nil && ctx.Err() == nil:
		r.log.Warn("could not sweep the queued commands", "error", err)
	case n > 0:
		r.log.Info("swept queued commands", "count", n)
	}
}

func (r *role) Stop(ctx context.Context) error {
	if r.stop == nil {
		return nil
	}
	r.stop()
	select {
	case <-r.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
