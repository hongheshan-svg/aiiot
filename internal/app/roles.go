package app

import (
	"fmt"
	"slices"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
)

// Host is what a role builds on. Roles add their routes while being
// constructed; the HTTP server starts after all roles and stops before them.
type Host struct {
	Infra *infra.Infra
	// Router is the root of the public HTTP server.
	Router chi.Router
	// API is the OpenAPI-documented API; its paths are relative to /api.
	API huma.API
	// Metrics is the registry behind /metrics on the ops listener.
	Metrics prometheus.Registerer
	// Downlink reaches connected devices and queues commands for those that are
	// away.
	Downlink *downlink.Client
	// DevicePlugins goes into device.Options wherever a role registers devices
	// or moves them behind a gateway.
	DevicePlugins device.Plugins
	// Holdings is filled by the roles that hold device connections.
	Holdings *Holdings
}

// RoleConstructor builds the component that runs a role.
type RoleConstructor func(h Host) (Component, error)

// allRoles is what config.RoleAll expands to, in start order.
var allRoles = []string{config.RoleGateway, config.RoleAPI, config.RoleWorker}

// RoleRegistry maps role names to constructors.
type RoleRegistry map[string]RoleConstructor

// Build constructs the components for roles, each at most once and in the
// fixed order gateway, api, worker.
func (r RoleRegistry) Build(roles []string, h Host) ([]Component, error) {
	for _, role := range roles {
		if role != config.RoleAll && !slices.Contains(allRoles, role) {
			return nil, fmt.Errorf("app: unknown role %q", role)
		}
	}
	var out []Component
	for _, role := range allRoles {
		if !slices.Contains(roles, role) && !slices.Contains(roles, config.RoleAll) {
			continue
		}
		construct, ok := r[role]
		if !ok {
			return nil, fmt.Errorf("app: role %q is not registered", role)
		}
		c, err := construct(h)
		if err != nil {
			return nil, fmt.Errorf("app: build role %s: %w", role, err)
		}
		out = append(out, c)
	}
	return out, nil
}
