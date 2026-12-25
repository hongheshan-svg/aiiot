package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// listener runs an http.Server as an app.Component and app.Failer.
type listener struct {
	name   string
	log    *slog.Logger
	srv    *http.Server
	bound  net.Listener
	failed chan error
}

func newListener(name, addr string, h http.Handler, log *slog.Logger) *listener {
	return &listener{
		name: name,
		log:  log,
		srv: &http.Server{
			Addr:    addr,
			Handler: h,
			// No read or write timeout: WebSockets and firmware downloads are long.
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       2 * time.Minute,
			ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
		},
		failed: make(chan error, 1),
	}
}

// Name implements app.Component.
func (l *listener) Name() string { return l.name }

// Start implements app.Component: it binds the port and serves in the
// background.
func (l *listener) Start(ctx context.Context) error {
	var lc net.ListenConfig
	bound, err := lc.Listen(ctx, "tcp", l.srv.Addr)
	if err != nil {
		return err
	}
	l.bound = bound
	l.log.Info("listening", "addr", bound.Addr().String())
	go func() {
		if err := l.srv.Serve(bound); !errors.Is(err, http.ErrServerClosed) {
			l.failed <- err
		}
	}()
	return nil
}

// Addr is the bound address; it is only valid after Start.
func (l *listener) Addr() net.Addr { return l.bound.Addr() }

// Failed implements app.Failer.
func (l *listener) Failed() <-chan error { return l.failed }

// Stop implements app.Component. It waits for active requests; hijacked
// connections such as WebSockets belong to the role that accepted them.
func (l *listener) Stop(ctx context.Context) error {
	if err := l.srv.Shutdown(ctx); err != nil {
		return errors.Join(err, l.srv.Close())
	}
	return nil
}
