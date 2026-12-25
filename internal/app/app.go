// Package app runs the components of a process: ordered start, reverse stop.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/signal"
	"slices"
	"syscall"
	"time"
)

// DefaultShutdownTimeout bounds the whole shutdown, not each component.
const DefaultShutdownTimeout = 20 * time.Second

// Component is a part of the process with a lifecycle.
type Component interface {
	Name() string
	// Start returns once the component is running. ctx covers only the start:
	// background work needs its own context, ended by Stop. A failed Start
	// cleans up after itself, since Stop is not called then.
	Start(ctx context.Context) error
	// Stop ends the component and returns early if ctx ends.
	Stop(ctx context.Context) error
}

// Failer is implemented by components that can fail after a successful Start.
type Failer interface {
	// Failed returns a channel that yields an error when the component can no
	// longer work, which shuts the process down.
	Failed() <-chan error
}

// App runs a fixed list of components.
type App struct {
	log        *slog.Logger
	timeout    time.Duration
	components []Component
}

// New returns an App that starts components in the given order.
func New(log *slog.Logger, shutdownTimeout time.Duration, components ...Component) *App {
	return &App{log: log, timeout: shutdownTimeout, components: components}
}

// Run starts all components, waits for SIGINT, SIGTERM, the end of ctx or a
// component failure, then stops what was started in reverse order. It returns
// nil after a requested shutdown without errors. A second signal during the
// shutdown kills the process.
func (a *App) Run(ctx context.Context) error {
	ctx, stopSignals := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	watch, endWatch := context.WithCancel(context.Background())
	defer endWatch()
	failures := make(chan error, len(a.components))

	started := make([]Component, 0, len(a.components))
	var cause error
	for _, c := range a.components {
		if ctx.Err() != nil {
			break
		}
		if err := c.Start(ctx); err != nil {
			// A start interrupted by the shutdown request is not a failure.
			if ctx.Err() == nil || !errors.Is(err, ctx.Err()) {
				cause = fmt.Errorf("start %s: %w", c.Name(), err)
			}
			break
		}
		a.log.Info("component started", "name", c.Name())
		started = append(started, c)
		if f, ok := c.(Failer); ok {
			go func() {
				select {
				case err := <-f.Failed():
					if err != nil {
						failures <- fmt.Errorf("component %s failed: %w", c.Name(), err)
					}
				case <-watch.Done():
				}
			}()
		}
	}

	if cause == nil {
		select {
		case <-ctx.Done():
			a.log.Info("shutdown requested")
		case cause = <-failures:
		}
	}
	if cause != nil {
		a.log.Error("shutting down after a failure", "error", cause)
	}
	stopSignals()
	return errors.Join(cause, a.stop(started))
}

func (a *App) stop(started []Component) error {
	ctx, cancel := context.WithTimeout(context.Background(), a.timeout)
	defer cancel()
	var errs []error
	for _, c := range slices.Backward(started) {
		done := make(chan error, 1)
		go func() { done <- c.Stop(ctx) }()
		var err error
		select {
		case err = <-done:
		case <-ctx.Done(): // do not let a stuck component block the exit
			err = ctx.Err()
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("stop %s: %w", c.Name(), err))
			continue
		}
		a.log.Info("component stopped", "name", c.Name())
	}
	return errors.Join(errs...)
}
