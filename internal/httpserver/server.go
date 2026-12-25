// Package httpserver is the single HTTP listener of a process: operational
// endpoints, the /api root, and whatever the enabled roles mount.
package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/version"
)

const readyTimeout = 3 * time.Second

// Server implements app.Component and app.Failer.
type Server struct {
	inf      *infra.Infra
	log      *slog.Logger
	router   *chi.Mux
	api      huma.API
	metrics  *prometheus.Registry
	srv      *http.Server
	listener net.Listener
	failed   chan error
}

// New builds the server with its always-present routes. Roles add theirs
// through Router and API before Start.
func New(inf *infra.Infra) (*Server, error) {
	s := &Server{
		inf:     inf,
		log:     inf.Log.With("component", "http"),
		router:  chi.NewRouter(),
		metrics: prometheus.NewRegistry(),
		failed:  make(chan error, 1),
	}
	s.srv = &http.Server{
		Addr:    inf.Config.HTTP.Listen,
		Handler: s.router,
		// No read or write timeout: WebSockets and firmware downloads are long.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(s.log.Handler(), slog.LevelWarn),
	}

	buildInfo := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "aiiot_build_info",
		Help: "Always 1; the labels describe the running build.",
		ConstLabels: prometheus.Labels{
			"version":   version.Version,
			"commit":    version.Commit,
			"date":      version.Date,
			"goversion": runtime.Version(),
		},
	})
	buildInfo.Set(1)
	s.metrics.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		buildInfo,
	)

	s.router.Use(requestID, logRequests(s.log), recoverPanics(s.log))
	s.router.Get("/healthz", s.healthz)
	s.router.Get("/readyz", s.readyz)
	s.router.Method(http.MethodGet, "/metrics", promhttp.HandlerFor(s.metrics, promhttp.HandlerOpts{Registry: s.metrics}))

	if hs, ok := inf.Blob.(blob.HTTPServing); ok {
		prefix := hs.RoutePrefix()
		if len(prefix) < 3 || !strings.HasPrefix(prefix, "/") || !strings.HasSuffix(prefix, "/") {
			return nil, fmt.Errorf("httpserver: blob route prefix %q must look like \"/name/\"", prefix)
		}
		s.router.Handle(prefix+"*", hs.Handler())
	}

	s.router.Route("/api", func(r chi.Router) {
		cfg := huma.DefaultConfig("AIIoT API", version.Version)
		cfg.Servers = []*huma.Server{{URL: "/api"}}
		cfg.OpenAPIPath = "/openapi"
		cfg.DocsPath = ""     // the built-in page loads scripts from a CDN
		cfg.SchemasPath = ""  // schemas are part of the OpenAPI document
		cfg.CreateHooks = nil // would add a "$schema" link to every response
		s.api = humachi.New(r, cfg)
	})
	s.registerSystem()
	return s, nil
}

// Router is the root router.
func (s *Server) Router() chi.Router { return s.router }

// API is the OpenAPI-documented API; operation paths are relative to /api.
func (s *Server) API() huma.API { return s.api }

// Metrics is the registry behind /metrics.
func (s *Server) Metrics() prometheus.Registerer { return s.metrics }

// Name implements app.Component.
func (s *Server) Name() string { return "http" }

// Start implements app.Component: it binds the port and serves in the
// background.
func (s *Server) Start(ctx context.Context) error {
	var lc net.ListenConfig
	l, err := lc.Listen(ctx, "tcp", s.srv.Addr)
	if err != nil {
		return err
	}
	s.listener = l
	s.log.Info("http server listening", "addr", l.Addr().String())
	go func() {
		if err := s.srv.Serve(l); !errors.Is(err, http.ErrServerClosed) {
			s.failed <- err
		}
	}()
	return nil
}

// Addr is the bound address; it is only valid after Start.
func (s *Server) Addr() net.Addr { return s.listener.Addr() }

// Failed implements app.Failer.
func (s *Server) Failed() <-chan error { return s.failed }

// Stop implements app.Component. It waits for active requests; hijacked
// connections such as WebSockets belong to the role that accepted them.
func (s *Server) Stop(ctx context.Context) error {
	if err := s.srv.Shutdown(ctx); err != nil {
		return errors.Join(err, s.srv.Close())
	}
	return nil
}

func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type readyBody struct {
	Status  string   `json:"status"`
	Failing []string `json:"failing,omitempty"`
}

// readyz names the failing components but logs the reasons, which may contain
// addresses that an unauthenticated caller should not see.
func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
	defer cancel()
	err := s.inf.Ready(ctx)
	if err == nil {
		writeJSON(w, http.StatusOK, readyBody{Status: "ok"})
		return
	}
	s.log.Warn("not ready", "error", err)
	body := readyBody{Status: "unavailable"}
	if re, ok := errors.AsType[*infra.ReadyError](err); ok {
		body.Failing = re.Components()
	}
	writeJSON(w, http.StatusServiceUnavailable, body)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // the client is gone if this fails
}
