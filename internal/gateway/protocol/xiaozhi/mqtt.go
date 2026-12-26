package xiaozhi

// MQTT with UDP, the other way the firmware connects (mqtt_protocol.cc). It is
// served when the mqtt section of the configuration has a listener, to the
// products whose protocol_config asks for it.

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/mqtt"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/udp"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
)

// The transports a product can have its devices use.
const (
	transportWebSocket = "websocket"
	transportMQTT      = "mqtt"
)

// broker is what the adapter has for MQTT when the node serves it.
type broker struct {
	cfg           config.MQTT
	gateway       config.Gateway
	advertiseHost string
	key           []byte // signs the credentials
	acceptor      transport.Acceptor
	server        *mqtt.Server
	// ports of the plain and the TLS listener, once started.
	port, tlsPort int
}

var (
	_ protocol.Runner          = (*adapter)(nil)
	_ protocol.ConfigValidator = (*adapter)(nil)
)

func newBroker(c *config.Config) (*broker, error) {
	b := &broker{cfg: c.MQTT, gateway: c.Gateway, advertiseHost: c.Node.AdvertiseHost}
	if !c.MQTT.Enabled() {
		return b, nil
	}
	secret, err := c.Security.JWTSecretBytes()
	if err == nil {
		b.key, err = crypto.DeriveKey(secret, credentialPurpose)
	}
	if err != nil {
		return nil, fmt.Errorf("xiaozhi: MQTT credentials: %w", err)
	}
	return b, nil
}

// Start implements protocol.Runner.
func (a *adapter) Start(ctx context.Context) error {
	b := a.mqtt
	if b == nil || !b.cfg.Enabled() {
		return nil
	}
	var listeners []mqtt.Listener
	if b.cfg.Listen != "" {
		listeners = append(listeners, mqtt.Listener{Address: b.cfg.Listen})
	}
	if t := b.cfg.TLS; t.Listen != "" {
		cert, err := tls.LoadX509KeyPair(t.CertFile, t.KeyFile)
		if err != nil {
			return fmt.Errorf("xiaozhi: mqtt.tls: %w", err)
		}
		listeners = append(listeners, mqtt.Listener{Address: t.Listen,
			TLS: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}})
	}
	host, port := b.advertiseHost, 0
	if p := b.cfg.UDP.PublicAddress; p != "" {
		h, s, err := net.SplitHostPort(p)
		if err == nil {
			host = h
			port, err = strconv.Atoi(s)
		}
		if err != nil {
			return fmt.Errorf("xiaozhi: mqtt.udp.public_address: %w", err)
		}
	}
	media, err := udp.Listen(b.cfg.UDP.Listen, 0)
	if err != nil {
		return fmt.Errorf("xiaozhi: %w", err)
	}
	server, err := mqtt.New(mqtt.Options{
		Listeners: listeners, Acceptor: b.acceptor, Media: media, MediaHost: host, MediaPort: port,
		TrustedProxies: b.cfg.TrustedPrefixes(), MaxPerSource: b.cfg.ConnectionsPerSource, MaxOpening: b.cfg.MaxOpening,
		HandshakeTimeout: b.gateway.HandshakeTimeout, MaxMessageBytes: b.gateway.MaxMessageBytes, Log: a.log,
	})
	if err == nil {
		err = server.Start(ctx)
	}
	if err != nil {
		_ = media.Close()
		return fmt.Errorf("xiaozhi: %w", err)
	}
	b.server = server
	portOf := func(i int) int { return server.Addr(i).(*net.TCPAddr).Port }
	if b.cfg.Listen != "" {
		b.port = portOf(0)
	}
	if b.cfg.TLS.Listen != "" {
		b.tlsPort = portOf(len(listeners) - 1)
	}
	return nil
}

// Stop implements protocol.Runner.
func (a *adapter) Stop(ctx context.Context) error {
	if a.mqtt == nil || a.mqtt.server == nil {
		return nil
	}
	return a.mqtt.server.Stop(ctx)
}

// productConfig is the protocol_config of a product.
type productConfig struct {
	// Transport is how the devices connect: websocket, the default, or mqtt.
	Transport string `json:"transport"`
}

// ValidateProductConfig implements protocol.ConfigValidator.
func (a *adapter) ValidateProductConfig(raw json.RawMessage) error {
	var p productConfig
	if len(raw) > 0 && json.Unmarshal(raw, &p) != nil {
		return errors.New(`protocol_config: "transport" must be "websocket" or "mqtt"`)
	}
	switch p.Transport {
	case "", transportWebSocket:
	case transportMQTT:
		if a.mqtt == nil || !a.mqtt.cfg.Enabled() {
			return errors.New("protocol_config: this platform serves no MQTT; configure mqtt.listen or mqtt.tls.listen")
		}
	default:
		return fmt.Errorf(`protocol_config: "transport" is %q, not "websocket" or "mqtt"`, p.Transport)
	}
	return nil
}

// ValidateDeviceConfig implements protocol.ConfigValidator. Devices have no
// settings of their own.
func (a *adapter) ValidateDeviceConfig(_, _ json.RawMessage) error { return nil }

// mqttSettings is persisted by the device, which is why all of it is sent every
// time (main/ota.cc).
type mqttSettings struct {
	Endpoint     string `json:"endpoint"`
	ClientID     string `json:"client_id"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	PublishTopic string `json:"publish_topic"`
}

// endpoint is the broker address for a device that checked in from o: the one
// with TLS where there is one.
func (a *adapter) endpoint(o origin) (string, bool) {
	b := a.mqtt
	address, port := b.cfg.PublicAddress, b.port
	if b.cfg.TLS.Listen != "" {
		address, port = b.cfg.TLS.PublicAddress, b.tlsPort
	}
	if address != "" {
		return address, true
	}
	host := o.hostname()
	if u, err := url.Parse(a.publicURL); err == nil && u.Host != "" && !isLocal(u.Hostname()) {
		host = u.Hostname()
	}
	host = strings.Trim(host, "[]")
	// The firmware splits at the first colon, so it takes no IPv6 address.
	if host == "" || port == 0 || strings.Contains(host, ":") {
		return "", false
	}
	return net.JoinHostPort(host, strconv.Itoa(port)), true
}

// mqttFor returns the settings for an active device whose product uses MQTT, or
// nil if it is to use the WebSocket.
func (a *adapter) mqttFor(c caller, ref core.DeviceRef, mcp bool) (*mqttSettings, error) {
	var p productConfig
	_ = json.Unmarshal(c.target.product.ProtocolConfig, &p) // validated when stored
	if p.Transport != transportMQTT {
		return nil, nil
	}
	if a.mqtt == nil || a.mqtt.server == nil {
		a.log.Warn("the product uses MQTT, which this node does not serve", "product", ref.ProductID.String())
		return nil, nil
	}
	endpoint, ok := a.endpoint(c.origin)
	if !ok {
		a.log.Warn("no MQTT address to give the device; set mqtt.public_address or mqtt.tls.public_address",
			"product", ref.ProductID.String())
		return nil, nil
	}
	var flags byte
	if mcp {
		flags |= credentialMCP
	}
	password, err := issueCredential(a.mqtt.key, ref, flags, time.Now().Add(a.mqtt.cfg.CredentialTTL))
	if err != nil {
		return nil, err
	}
	// The client id names the connection of one device, so that its next one
	// replaces it.
	clientID := ref.DeviceID.String()
	return &mqttSettings{Endpoint: endpoint, ClientID: clientID, Username: ref.DeviceKey, Password: password,
		PublishTopic: mqtt.UpTopic(clientID)}, nil
}

// authenticateMQTT is Authenticate for a CONNECT of the broker.
func (a *adapter) authenticateMQTT(h transport.Handshake) (core.DeviceRef, error) {
	refuse := func(err error) (core.DeviceRef, error) {
		return core.DeviceRef{}, fmt.Errorf("%w: %w", transport.ErrUnauthenticated, err)
	}
	ref, _, err := a.credential(h)
	if err != nil {
		return refuse(err)
	}
	if id, err := uuid.Parse(h.Header.Get(mqtt.HeaderClientID)); err != nil || id != ref.DeviceID {
		return refuse(errors.New("the credential is for another client id"))
	}
	if h.Header.Get(mqtt.HeaderUsername) != ref.DeviceKey {
		return refuse(errors.New("the credential is for another user name"))
	}
	return ref, nil
}

func (a *adapter) credential(h transport.Handshake) (core.DeviceRef, byte, error) {
	password, ok := strings.CutPrefix(h.Header.Get("Authorization"), "Bearer ")
	if !ok || a.mqtt == nil {
		return core.DeviceRef{}, 0, errCredential
	}
	return readCredential(a.mqtt.key, password, time.Now())
}
