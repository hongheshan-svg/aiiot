// Package dtu is the protocol adapter for transparent DTUs: the platform's own
// gateway hardware, which opens a TCP connection, proves who it is in one line
// and from then on passes bytes to and from an RS-485 bus. The platform is the
// Modbus RTU master on that bus and the meters on it are devices behind the
// gateway. docs/protocol-dtu.md is the specification.
package dtu

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

// Name is the protocol products name to be served by this adapter.
const Name = "dtu"

func init() { protocol.Register(Name, New) }

type adapter struct {
	cfg         config.DTU
	idleTimeout time.Duration
	publicURL   string
	masterKey   []byte
	store       *store.Store
	kv          kv.Store
	devices     *device.Registry
	upgrades    *firmware.Service // nil: nothing is upgraded
	log         *slog.Logger
	tap         *tap.Hub // nil: nothing is watched
	metrics     *metrics
	now         func() time.Time

	acceptor transport.Acceptor // set by Mount

	mu       sync.Mutex
	listener net.Listener          // without TLS
	secure   net.Listener          // with
	opening  map[net.Conn]struct{} // not yet served
	sources  map[string]int        // connections by source address
	stopped  bool
	accept   sync.WaitGroup
}

var (
	_ protocol.Adapter             = (*adapter)(nil)
	_ protocol.Runner              = (*adapter)(nil)
	_ protocol.ConfigValidator     = (*adapter)(nil)
	_ protocol.ModelValidator      = (*adapter)(nil)
	_ protocol.AddressValidator    = (*adapter)(nil)
	_ protocol.ConnectionDescriber = (*adapter)(nil)
)

// New is a protocol.Factory.
func New(env protocol.Env) (protocol.Adapter, error) {
	c := env.Infra.Config
	master, err := c.Security.MasterKeyBytes()
	// Operator commands validate configurations without any secret.
	if err != nil && c.Security.MasterKey != "" {
		return nil, fmt.Errorf("dtu: %w", err)
	}
	m, err := newMetrics(env.Metrics)
	if err != nil {
		return nil, fmt.Errorf("dtu: metrics: %w", err)
	}
	return &adapter{
		cfg: c.DTU, idleTimeout: c.Gateway.IdleTimeout, publicURL: c.HTTP.PublicURL, masterKey: master,
		store: env.Infra.Store, kv: env.Infra.KV, log: env.Log, metrics: m, now: time.Now,
		devices:  device.New(env.Infra.Store, env.Infra.KV, device.Options{}),
		upgrades: env.Firmware, tap: env.Tap,
		opening: map[net.Conn]struct{}{}, sources: map[string]int{},
	}, nil
}

// Name implements protocol.Adapter.
func (a *adapter) Name() string { return Name }

var _ protocol.Describer = (*adapter)(nil)

// Traits implements protocol.Describer.
func (a *adapter) Traits() protocol.Traits {
	return protocol.Traits{Transports: []string{"tcp", "tls"}, BehindGateway: true, ConfigKind: protocol.ConfigPointTable}
}

// Mount implements protocol.Adapter. There is nothing on the HTTP router: the
// adapter runs a listener of its own, from Start.
func (a *adapter) Mount(_ chi.Router, e protocol.Endpoints) { a.acceptor = e.Acceptor }

// DescribeConnection implements protocol.ConnectionDescriber: what to set in
// the DTU.
func (a *adapter) DescribeConnection(p *core.Product) []protocol.ConnectionInfo {
	if cfg, err := parseProduct(p.ProtocolConfig); err == nil && len(cfg.points) > 0 {
		return nil // a meter connects to its gateway, not to us
	}
	if !a.cfg.Enabled() && a.cfg.PublicAddress == "" {
		return []protocol.ConnectionInfo{{Name: "dtu_server", Value: "disabled: set dtu.tls.listen or dtu.listen"}}
	}
	var out []protocol.ConnectionInfo
	add := func(name, listen, public string) {
		if public == "" && listen != "" {
			host := "127.0.0.1"
			if u, err := url.Parse(a.publicURL); err == nil && u.Hostname() != "" {
				host = u.Hostname()
			}
			if _, port, err := net.SplitHostPort(listen); err == nil {
				public = net.JoinHostPort(host, port)
			}
		}
		if public != "" {
			out = append(out, protocol.ConnectionInfo{Name: name, Value: public})
		}
	}
	add("dtu_tls_server", a.cfg.TLS.Listen, a.cfg.TLS.PublicAddress)
	add("dtu_server", a.cfg.Listen, a.cfg.PublicAddress)
	return out
}

// Authenticate implements protocol.Adapter: the proof of the opening line, which
// the listener puts into the handshake.
func (a *adapter) Authenticate(ctx context.Context, h transport.Handshake) (core.DeviceRef, error) {
	return a.authenticate(ctx, helloFromHeader(h.Header))
}
