// Package worker is the worker role: it runs asynchronous and scheduled jobs.
package worker

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/hongheshan-svg/aiiot/internal/app"
	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb"
	"github.com/hongheshan-svg/aiiot/internal/wakeword"
)

// sweepInterval is how often queued commands are swept. Every worker node does
// it: the sweep is made of conditional updates.
const sweepInterval = time.Minute

// retentionInterval is how often old samples are removed. Every worker node does
// it: removing what another has removed does nothing.
const retentionInterval = time.Hour

type role struct {
	log      *slog.Logger
	store    *store.Store // nil in tests that need no database
	interval time.Duration

	objects   blob.Store    // nil without an object store
	samples   tsdb.Store    // nil without a time series store
	retention time.Duration // 0 keeps samples for ever
	presence  time.Duration // how often nodes renew presence; 0 marks nothing offline
	every     time.Duration // between two removals
	removed   prometheus.Counter

	silent   device.PresenceSweeper
	upgrades *firmware.Service // nil without a database and a configuration

	stop context.CancelFunc
	jobs sync.WaitGroup
}

// New builds the worker role.
func New(h app.Host) (app.Component, error) {
	r := &role{log: h.Infra.Log, store: h.Infra.Store, interval: sweepInterval, objects: h.Infra.Blob, samples: h.Infra.TSDB,
		every: retentionInterval,
		removed: prometheus.NewCounter(prometheus.CounterOpts{Namespace: "aiiot", Subsystem: "telemetry",
			Name: "samples_expired_total", Help: "Samples removed because they were older than the retention."}),
	}
	r.silent.Held = h.Holdings.Held
	if h.Infra.Config != nil {
		r.retention = h.Infra.Config.TSDB.Retention
		r.presence = h.Infra.Config.Gateway.PresenceInterval
		if c := h.Infra.Config.Firmware; r.store != nil {
			// Sweeping needs no link secret and serves no file.
			r.upgrades = firmware.New(r.store, h.Infra.KV, h.Infra.Blob, firmware.Options{
				AttemptTimeout: c.AttemptTimeout, PendingTimeout: c.PendingTimeout, Log: r.log,
			})
		}
	}
	if h.Metrics != nil {
		if err := h.Metrics.Register(r.removed); err != nil {
			return nil, fmt.Errorf("worker: metrics: %w", err)
		}
	}
	return r, nil
}

func (r *role) Name() string { return config.RoleWorker }

func (r *role) Start(context.Context) error {
	r.log.Info("role enabled", "role", r.Name())
	ctx, cancel := context.WithCancel(context.Background())
	r.stop = cancel
	if r.store != nil {
		r.jobs.Go(func() { repeat(ctx, r.interval, r.sweep) })
	}
	if r.store != nil && r.presence > 0 {
		r.jobs.Go(func() { repeat(ctx, min(r.interval, r.presence), r.forget) })
	}
	if r.store != nil && r.objects != nil {
		r.jobs.Go(func() { repeat(ctx, r.interval, r.empty) })
		r.jobs.Go(func() { repeat(ctx, r.interval, r.expireRecordings) })
	}
	if r.upgrades != nil {
		r.jobs.Go(func() { repeat(ctx, r.upgrades.SweepInterval(r.interval), r.overdue) })
	}
	if r.samples != nil && r.retention > 0 {
		// On its own: the first removal after the retention is set may take long.
		r.jobs.Go(func() { repeat(ctx, r.every, r.expire) })
	}
	return nil
}

// repeat runs a job now and then every interval, until ctx ends.
func repeat(ctx context.Context, interval time.Duration, job func(context.Context)) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		job(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// overdue fails the firmware upgrades that have run out of time.
func (r *role) overdue(ctx context.Context) {
	n, err := r.upgrades.Sweep(tenancy.Bypass(ctx, tenancy.Background))
	if n > 0 {
		r.log.Info("failed overdue firmware upgrades", "count", n)
	}
	if err != nil && ctx.Err() == nil {
		r.log.Warn("could not sweep the firmware upgrades", "error", err)
	}
}

// forget marks offline the devices whose node no longer renews them. Every
// worker node does it: the sweep is made of conditional updates.
func (r *role) forget(ctx context.Context) {
	n, err := r.silent.Sweep(tenancy.Bypass(ctx, tenancy.Background), r.store, time.Now(), r.presence)
	if n > 0 {
		r.log.Info("marked silent devices offline", "count", n)
	}
	if err != nil && ctx.Err() == nil {
		r.log.Warn("could not mark silent devices offline", "error", err)
	}
}

// expire removes the samples that are older than the retention.
func (r *role) expire(ctx context.Context) {
	n, err := r.samples.DeleteBefore(tenancy.Bypass(ctx, tenancy.Background), time.Now().Add(-r.retention))
	r.removed.Add(float64(n))
	if n > 0 {
		r.log.Info("removed old samples", "count", n)
	}
	if err != nil && ctx.Err() == nil {
		r.log.Warn("could not remove old samples", "error", err)
	}
}

// expireRecordings removes the recordings of wake words past their time. Every
// worker node does it.
func (r *role) expireRecordings(ctx context.Context) {
	wakes := wakeword.New(r.store, r.objects, nil, nil, r.log, wakeword.Options{})
	n, err := wakes.Expire(tenancy.Bypass(ctx, tenancy.Background))
	if n > 0 {
		r.log.Info("removed expired wake word recordings", "count", n)
	}
	if err != nil && ctx.Err() == nil {
		r.log.Warn("could not remove expired wake word recordings", "error", err)
	}
}

// empty removes the objects that could not be removed when their records were.
// Every worker node does it: removing what another has removed does nothing.
func (r *role) empty(ctx context.Context) {
	n, err := blobtrash.Sweep(tenancy.Bypass(ctx, tenancy.Background), r.store, r.objects)
	if n > 0 {
		r.log.Info("removed discarded objects", "count", n)
	}
	if err != nil && ctx.Err() == nil {
		r.log.Warn("could not remove discarded objects", "error", err)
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
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.jobs.Wait()
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
