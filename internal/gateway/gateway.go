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
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/app"
	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core/plugin"
	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/session"
	"github.com/hongheshan-svg/aiiot/internal/gateway/token"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/websocket"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

type role struct {
	log     *slog.Logger
	runtime *session.Runtime // nil without adapters
	runners []protocol.Runner

	checkEvery time.Duration // for waiting commands
	tap        *tap.Hub      // the live message streams
	stopCheck  context.CancelFunc
	checked    chan struct{} // closed when the check has ended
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
	// The adapters say what their devices can do once they are built.
	support := map[string]firmware.Support{}
	upgrades, err := firmware.FromInfra(h.Infra, func(name string) (firmware.Support, bool) {
		s, ok := support[name]
		return s, ok
	})
	if err != nil {
		return nil, fmt.Errorf("gateway: %w", err)
	}
	hub, err := tap.NewHub(h.Infra.Bus, r.log)
	if err != nil {
		return nil, fmt.Errorf("gateway: %w", err)
	}
	r.tap = hub
	built := false
	defer func() {
		if !built {
			hub.Close()
		}
	}()
	protos, err := adapters.Build(func(name string) protocol.Env {
		return protocol.Env{Infra: h.Infra, Tokens: tokens, Log: r.log.With("adapter", name), Metrics: h.Metrics,
			Firmware: upgrades, Tap: hub}
	})
	if err != nil {
		return nil, fmt.Errorf("gateway: %w", err)
	}

	c := h.Infra.Config.Gateway
	r.runtime, err = session.New(session.Deps{
		Drain: session.Pace{
			IdleSpread: h.Infra.Config.Shutdown.IdleSpread, ConversationLimit: h.Infra.Config.Shutdown.ConversationLimit,
		},
		Store: h.Infra.Store, Bus: h.Infra.Bus, Metrics: h.Metrics, Log: r.log, Capabilities: caps, Firmware: upgrades, Tap: hub,
		Limits: session.Limits{
			MaxConnections: c.MaxConnections, HandshakeTimeout: c.HandshakeTimeout, IdleTimeout: c.IdleTimeout,
			PresenceInterval: c.PresenceInterval, MaxFrameBytes: c.MaxMessageBytes, WriteTimeout: c.WriteTimeout,
			ControlQueue: c.ControlQueue, MediaQueue: c.MediaQueue,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("gateway: %w", err)
	}
	h.Holdings.Add(r.runtime.Held)
	h.Router.Handle(firmware.DownloadPath, upgrades)
	for _, a := range protos {
		if u, ok := a.(protocol.Upgrader); ok {
			support[a.Name()] = u.Upgrades()
		}
		acceptor := r.runtime.Acceptor(a)
		a.Mount(h.Router, protocol.Endpoints{
			Acceptor: acceptor,
			WebSocket: websocket.Handler(acceptor, websocket.Options{
				MaxFrameBytes: c.MaxMessageBytes, PingInterval: c.PingInterval, Log: r.log,
				// The proxies in front of the node are the same for every
				// adapter; the list is configured with the xiaozhi adapter,
				// which was the first to need it.
				TrustedProxies: h.Infra.Config.Xiaozhi.TrustedPrefixes(),
			}),
		})
		r.log.Info("protocol adapter mounted", "adapter", a.Name())
		if runner, ok := a.(protocol.Runner); ok {
			r.runners = append(r.runners, runner)
		}
	}
	r.checkEvery = c.CommandCheckInterval
	built = true
	return r, nil
}

func (r *role) Name() string { return config.RoleGateway }

// Start opens the listeners of the adapters that have their own, and begins to
// look for commands whose announcement was lost.
func (r *role) Start(ctx context.Context) error {
	r.log.Info("role enabled", "role", r.Name())
	for i, runner := range r.runners {
		if err := runner.Start(ctx); err != nil {
			for _, started := range r.runners[:i] {
				err = errors.Join(err, started.Stop(ctx))
			}
			return fmt.Errorf("gateway: %w", err)
		}
	}
	if r.runtime != nil && r.checkEvery > 0 {
		check, cancel := context.WithCancel(context.Background())
		r.stopCheck, r.checked = cancel, make(chan struct{})
		go r.checkCommands(check)
	}
	return nil
}

func (r *role) checkCommands(ctx context.Context) {
	defer close(r.checked)
	t := time.NewTicker(r.checkEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := r.runtime.DeliverWaiting(ctx); err != nil && ctx.Err() == nil {
			r.log.Warn("could not look for waiting commands", "error", err)
		}
	}
}

// Stop accepts no more connections and closes all device sessions, at the pace
// of the shutdown configuration. The HTTP server has stopped by then, so no new
// ones arrive.
func (r *role) Stop(ctx context.Context) error {
	if r.runtime == nil {
		return nil
	}
	var errs []error
	for _, runner := range r.runners {
		errs = append(errs, runner.Stop(ctx))
	}
	errs = append(errs, r.runtime.Drain(ctx))
	// Until here: a session that waits its turn still gets its commands.
	if r.stopCheck != nil {
		r.stopCheck()
		<-r.checked
	}
	r.tap.Close() // after the sessions have shown their end
	return errors.Join(errs...)
}
