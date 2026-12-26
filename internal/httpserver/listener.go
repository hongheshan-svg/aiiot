package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync"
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

type shutdownKey struct{}

// ShuttingDown is closed when the server that serves the request of ctx begins
// to stop. A handler that answers for as long as its client listens ends then,
// or the server would wait for it. Elsewhere it is nil, which never closes.
func ShuttingDown(ctx context.Context) <-chan struct{} {
	ch, _ := ctx.Value(shutdownKey{}).(chan struct{})
	return ch
}

func newListener(name, addr string, h http.Handler, log *slog.Logger) *listener {
	l := &listener{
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
	stopping := make(chan struct{})
	l.srv.BaseContext = func(net.Listener) context.Context {
		return context.WithValue(context.Background(), shutdownKey{}, stopping)
	}
	l.srv.RegisterOnShutdown(sync.OnceFunc(func() { close(stopping) }))
	return l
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
