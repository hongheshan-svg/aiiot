// Package httpserver holds the two HTTP listeners of a process: the public one
// for devices, apps and the admin UI, on which the enabled roles mount their
// routes, and the private one for operations.
package httpserver

import (
	"fmt"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/version"
)

// Server is the public, device-facing listener.
type Server struct {
	*listener
	router *chi.Mux
	api    huma.API
}

// New builds the public server with its always-present routes. Roles add
// theirs through Router and API before Start.
func New(inf *infra.Infra) (*Server, error) {
	log := inf.Log.With("component", "http")
	s := &Server{router: chi.NewRouter()}
	s.listener = newListener("http", inf.Config.HTTP.Listen, s.router, log)

	s.router.Use(requestID, logRequests(log), recoverPanics(log))
	s.router.Get("/healthz", healthz)
	s.router.Get("/readyz", readyz(inf, log, false))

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
	return s, nil
}

// Router is the root router.
func (s *Server) Router() chi.Router { return s.router }

// API is the OpenAPI-documented API; operation paths are relative to /api.
func (s *Server) API() huma.API { return s.api }
