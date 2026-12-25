// Package gateway is the gateway role: it terminates device connections and
// runs their sessions. Its parts, from the network upwards:
//
//	transport   connections: bytes on a control and a media lane
//	protocol    adapters: a device protocol to and from the messages of core
//	session     the runtime that joins both with the capabilities of a product
//	downlink    the client with which any node reaches a connected device
//	token       the credentials that adapters hand to devices
package gateway

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/hongheshan-svg/aiiot/internal/app"
	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core/plugin"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/session"
	"github.com/hongheshan-svg/aiiot/internal/gateway/token"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/websocket"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
)

type role struct {
	log     *slog.Logger
	runtime *session.Runtime // nil without adapters
}

// New builds the gateway role with all registered adapters and capabilities,
// and mounts the routes of the adapters.
func New(h app.Host) (app.Component, error) {
	return build(h, protocol.Registered(), capability.Registered())
}

func build(h app.Host, adapters *plugin.Registry[protocol.Env, protocol.Adapter], capabilities *plugin.Registry[capability.Env, capability.Capability]) (*role, error) {
	r := &role{log: h.Infra.Log.With("component", "gateway")}
	if adapters.Len() == 0 {
		return r, nil // nothing can connect, so nothing else is needed
	}

	secret, err := h.Infra.Config.Security.JWTSecretBytes()
	if err != nil {
		return nil, fmt.Errorf("gateway: device tokens: %w", err)
	}
	tokens, err := token.NewSigner(secret)
	if err != nil {
		return nil, fmt.Errorf("gateway: %w", err)
	}
	caps, err := capabilities.Build(func(name string) capability.Env {
		return capability.Env{Infra: h.Infra, Metrics: h.Metrics, Log: r.log.With("capability", name)}
	})
	if err != nil {
		return nil, fmt.Errorf("gateway: %w", err)
	}
	protos, err := adapters.Build(func(name string) protocol.Env {
		return protocol.Env{Infra: h.Infra, Tokens: tokens, Log: r.log.With("adapter", name)}
	})
	if err != nil {
		return nil, fmt.Errorf("gateway: %w", err)
	}

	c := h.Infra.Config.Gateway
	r.runtime, err = session.New(session.Deps{
		Store: h.Infra.Store, Bus: h.Infra.Bus, Metrics: h.Metrics, Log: r.log, Capabilities: caps,
		Limits: session.Limits{
			MaxConnections: c.MaxConnections, HandshakeTimeout: c.HandshakeTimeout, IdleTimeout: c.IdleTimeout,
			PresenceInterval: c.PresenceInterval, MaxFrameBytes: c.MaxMessageBytes, WriteTimeout: c.WriteTimeout,
			ControlQueue: c.ControlQueue, MediaQueue: c.MediaQueue,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("gateway: %w", err)
	}
	for _, a := range protos {
		acceptor := r.runtime.Acceptor(a)
		a.Mount(h.Router, protocol.Endpoints{
			Acceptor: acceptor,
			WebSocket: websocket.Handler(acceptor, websocket.Options{
				MaxFrameBytes: c.MaxMessageBytes, PingInterval: c.PingInterval, Log: r.log,
			}),
		})
		r.log.Info("protocol adapter mounted", "adapter", a.Name())
	}
	return r, nil
}

func (r *role) Name() string { return config.RoleGateway }

func (r *role) Start(context.Context) error {
	r.log.Info("role enabled", "role", r.Name())
	return nil
}

// Stop closes all device sessions. The HTTP server has stopped by then, so no
// new ones arrive.
func (r *role) Stop(ctx context.Context) error {
	if r.runtime == nil {
		return nil
	}
	return r.runtime.Drain(ctx)
}
