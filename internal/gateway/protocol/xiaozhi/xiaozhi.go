// Package xiaozhi is the protocol adapter for devices with the xiaozhi-esp32
// firmware: the OTA check-in and activation over HTTP, and the conversation
// over a WebSocket or MQTT with UDP. The wire format follows docs/reference/xiaozhi-esp32.
package xiaozhi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	upgrade "github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/token"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

// Name is the protocol products name to be served by this adapter. It is also
// the audience of its device tokens.
const Name = "xiaozhi"

// Routes. The check-in routes also exist under /d/{productKey}, and activation
// is at the check-in address followed by "activate".
const (
	OTAPath       = "/xiaozhi/ota/"
	ProductPrefix = "/d/{productKey}"
	SocketPath    = "/xiaozhi/v1/"
)

func init() { protocol.Register(Name, New) }

type adapter struct {
	complaints transport.Throttle
	upgrades   *upgrade.Service
	mqtt       *broker

	cfg       config.Xiaozhi
	publicURL string
	trusted   []netip.Prefix
	masterKey []byte
	store     *store.Store
	kv        kv.Store
	// counts limits callers, also while kv is away.
	counts  *kv.Counter
	tokens  *token.Signer
	devices *device.Registry
	log     *slog.Logger
	// foreign counts check-ins of bound devices under another client id.
	foreign prometheus.Counter
	tap     *tap.Hub // nil: nothing is watched
}

var (
	_ protocol.Adapter             = (*adapter)(nil)
	_ protocol.KeyNormalizer       = (*adapter)(nil)
	_ protocol.ConnectionDescriber = (*adapter)(nil)
)

// New is a protocol.Factory.
func New(env protocol.Env) (protocol.Adapter, error) {
	c := env.Infra.Config
	master, err := c.Security.MasterKeyBytes()
	if err != nil {
		return nil, fmt.Errorf("xiaozhi: %w", err)
	}
	foreign := prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: "aiiot", Subsystem: "xiaozhi", Name: "foreign_client_checkins_total",
		Help: "Check-ins refused because a bound device showed another client id, as an erased or re-flashed one does.",
	})
	if env.Metrics != nil {
		if err := env.Metrics.Register(foreign); err != nil {
			return nil, fmt.Errorf("xiaozhi: %w", err)
		}
	}
	mq, err := newBroker(c)
	if err != nil {
		return nil, err
	}
	mq.bus = env.Infra.Bus
	return &adapter{
		mqtt:       mq,
		complaints: transport.Throttle{Every: time.Minute},
		foreign:    foreign, upgrades: env.Firmware, tap: env.Tap,
		cfg: c.Xiaozhi, publicURL: c.HTTP.PublicURL, trusted: c.Xiaozhi.TrustedPrefixes(), masterKey: master,
		store: env.Infra.Store, kv: env.Infra.KV, counts: kv.NewCounter(env.Infra.KV), tokens: env.Tokens, log: env.Log,
		devices: device.New(env.Infra.Store, env.Infra.KV, device.Options{
			CodeTTL: c.Xiaozhi.ActivationCodeTTL, RegistrationsPerHour: c.Xiaozhi.RegistrationsPerHour,
		}),
	}, nil
}

// Name implements protocol.Adapter.
func (a *adapter) Name() string { return Name }

var _ protocol.Describer = (*adapter)(nil)

// Traits implements protocol.Describer.
func (a *adapter) Traits() protocol.Traits {
	return protocol.Traits{Transports: []string{"http", "websocket", "mqtt", "udp"}, Optional: []string{transportMQTT}, ConfigKind: protocol.ConfigNone}
}

// Mount implements protocol.Adapter.
func (a *adapter) Mount(r chi.Router, e protocol.Endpoints) {
	// The firmware takes the address as configured, with or without the slash.
	for _, prefix := range []string{"", ProductPrefix} {
		base := prefix + strings.TrimSuffix(OTAPath, "/")
		r.Post(base, a.checkIn)
		r.Post(base+"/", a.checkIn)
		r.Post(base+"/activate", a.activate)
	}
	a.mqtt.acceptor = e.Acceptor
	r.Method(http.MethodGet, SocketPath, e.WebSocket)
	r.Method(http.MethodGet, strings.TrimSuffix(SocketPath, "/"), e.WebSocket)
}

// Upgrades implements protocol.Upgrader: the firmware asks when it starts,
// installs ESP images, and restarts when told to.
func (a *adapter) Upgrades() upgrade.Support {
	return upgrade.Support{Restart: true, Kinds: []string{upgrade.KindESP}}
}

// NormalizeDeviceKey implements protocol.KeyNormalizer.
func (a *adapter) NormalizeDeviceKey(key string) (string, error) {
	mac, ok := normalizeMAC(key)
	if !ok {
		return "", fmt.Errorf("%q is not a MAC address such as 02:00:00:00:00:01", key)
	}
	return mac, nil
}

// DescribeConnection implements protocol.ConnectionDescriber: the address to set
// as the OTA URL of the firmware.
func (a *adapter) DescribeConnection(p *core.Product) []protocol.ConnectionInfo {
	return []protocol.ConnectionInfo{{
		Name:  "check_in_url",
		Value: strings.TrimRight(a.publicURL, "/") + "/d/" + p.Key + OTAPath,
	}}
}

// Authenticate implements protocol.Adapter: a bearer token from the check-in,
// presented with the identity it was issued to, or the credential of MQTT.
func (a *adapter) Authenticate(ctx context.Context, h transport.Handshake) (core.DeviceRef, error) {
	if h.Kind == transport.KindMQTT {
		return a.authenticateMQTT(ctx, h)
	}
	refuse := func(why string) (core.DeviceRef, error) {
		return core.DeviceRef{}, fmt.Errorf("%w: %s", transport.ErrUnauthenticated, why)
	}
	scheme, t, ok := strings.Cut(h.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || t == "" {
		return refuse("no bearer token")
	}
	ref, err := a.tokens.Verify(Name, t)
	if err != nil {
		if !errors.Is(err, token.ErrExpired) {
			err = token.ErrInvalid
		}
		return refuse(err.Error())
	}
	if mac, ok := normalizeMAC(h.Header.Get("Device-Id")); !ok || mac != ref.DeviceKey {
		return refuse("the token is for another Device-Id")
	}
	if client, ok := normalizeClientID(h.Header.Get("Client-Id")); !ok || client != ref.ClientID {
		return refuse("the token is for another Client-Id")
	}
	return ref, nil
}

// normalizeMAC accepts six colon-separated hex pairs and returns them in lower
// case, the form of device_key.
func normalizeMAC(s string) (string, bool) {
	if len(s) != 17 {
		return "", false
	}
	for i := range len(s) {
		switch c := s[i]; {
		case i%3 == 2:
			if c != ':' {
				return "", false
			}
		case !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'):
			return "", false
		}
	}
	return strings.ToLower(s), true
}

// normalizeClientID accepts a UUID in its usual 36-character form.
func normalizeClientID(s string) (string, bool) {
	if len(s) != 36 {
		return "", false
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return "", false
	}
	return id.String(), true
}
