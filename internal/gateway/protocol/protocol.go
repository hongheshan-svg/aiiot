// Package protocol is the contract between the gateway and its protocol
// adapters. An adapter translates one device protocol into the messages of
// package core. It lives in a subpackage, registers itself, and is imported in
// cmd/aiiotd/plugins.go.
package protocol

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/core/plugin"
	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/gateway/token"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

// Adapter serves the devices of all products whose protocol is its name. Its
// methods are called concurrently, except Mount.
//
// A connection passes through it in two steps, so that a device is refused
// before the transport commits resources, and so that everything after
// Authenticate runs with the product loaded and the tenant bound:
//
//	Authenticate -> (runtime loads device and product) -> Open -> Session
type Adapter interface {
	Name() string
	// Mount adds the adapter's routes to the public router: device-facing HTTP
	// such as OTA and activation, and the endpoints its devices connect to. It
	// is called once, before the server starts. Handlers bind the tenant
	// themselves.
	Mount(r chi.Router, e Endpoints)
	// Authenticate identifies the device from what it presents. The result needs
	// TenantID, DeviceID and Epoch. A set ProductID must match the device's,
	// ClientID and Language are kept, and the runtime fills in the rest. The
	// runtime checks that the device exists, is active and belongs to a product
	// of this adapter. Refuse with an error that wraps
	// transport.ErrUnauthenticated or transport.ErrForbidden.
	//
	// Epoch is the generation at which the presented credential was issued; a
	// device token carries it. The runtime refuses a result without one, so an
	// adapter with another kind of credential must record the generation with
	// it and report that, not the device's current one, or unbinding the device
	// would not revoke the credential.
	Authenticate(ctx context.Context, h transport.Handshake) (core.DeviceRef, error)
	// Open runs the opening exchange, such as a hello, and returns the session.
	// ctx is bound to the tenant and lives as long as the session, so the
	// session may keep it. If Open takes longer than the handshake timeout, the
	// runtime closes c, which makes c.Recv and Open fail.
	Open(ctx context.Context, c *transport.Conn, p Peer) (Session, error)
}

// Peer is who is at the other end of a connection.
type Peer struct {
	Device  core.DeviceRef
	Product *core.Product
	// ProtocolConfig is the device's own configuration for the adapter, a JSON
	// object; the product's is Product.ProtocolConfig. Both are as they were when
	// the device connected.
	ProtocolConfig json.RawMessage
}

// The following interfaces are optional. The operator commands use them, on an
// adapter that serves nobody: it was built without bus, key-value store, blob
// store and tokens (see Env), and is never mounted.

// ConfigValidator is implemented by an adapter that interprets protocol_config.
// It is asked before a configuration is stored; the error is shown to the
// operator.
type ConfigValidator interface {
	ValidateProductConfig(config json.RawMessage) error
	// ValidateDeviceConfig checks the configuration of a device against that of
	// its product. It also sees the empty object of a device added without one.
	ValidateDeviceConfig(product, device json.RawMessage) error
}

// ModelValidator is implemented by an adapter whose protocol_config refers to
// the thing model, as a point table does. It is asked whenever either of the two
// of a product is stored, with the pair as it is going to be, after
// ValidateProductConfig if the configuration is the new one.
type ModelValidator interface {
	ValidateProductModel(config json.RawMessage, model core.ThingModel) error
}

// AddressValidator is implemented by an adapter whose gateways address the
// devices behind them in a fixed form. It is asked, of the adapter that serves
// the gateway, before an operator puts a device at an address; the error is
// shown to the operator. Without it any address is accepted.
type AddressValidator interface {
	ValidateAddress(address string) error
}

// KeyNormalizer is implemented by an adapter whose devices identify themselves
// in a fixed form.
type KeyNormalizer interface {
	// NormalizeDeviceKey returns the form of key under which the adapter looks a
	// device up, or an error that says what a key must look like.
	NormalizeDeviceKey(key string) (string, error)
}

// The kinds of protocol configuration.
const (
	// ConfigNone: the adapter reads none.
	ConfigNone = "none"
	// ConfigPointTable: a table of the points to read, by property of the
	// thing model.
	ConfigPointTable = "point_table"
)

// Traits describes a protocol to whoever chooses one for a product.
type Traits struct {
	// Transports are what a device's connection uses, such as "websocket".
	Transports []string
	// Optional are those of them that a node serves only when configured to. A
	// node that does answers on downlink.ServesSubject.
	Optional []string
	// BehindGateway: devices can sit behind a gateway of this protocol.
	BehindGateway bool
	// ConfigKind is what protocol_config holds.
	ConfigKind string
}

// Describer is implemented by an adapter that says what its protocol is like.
type Describer interface {
	Traits() Traits
}

// ConnectionDescriber is implemented by an adapter that can tell an operator
// what to configure in the devices of a product.
type ConnectionDescriber interface {
	DescribeConnection(p *core.Product) []ConnectionInfo
}

// ConnectionInfo is one line of such a description. It must not hold secrets.
type ConnectionInfo struct {
	Name  string // in snake_case, such as "check_in_url"
	Value string
}

// Runner is implemented by an adapter that runs a transport of its own, such
// as a TCP listener, and offers its connections to Endpoints.Acceptor.
type Runner interface {
	// Start begins to accept connections and returns. It is called after Mount;
	// an error stops the node from starting.
	Start(ctx context.Context) error
	// Stop accepts no more connections. Sessions are closed by the runtime
	// afterwards, so it does not wait for them.
	Stop(ctx context.Context) error
}

// Session translates for one connection. The runtime calls Recv from a single
// goroutine and the other methods from any.
type Session interface {
	// Media returns the negotiated media parameters. It is false while there is
	// no media lane. Protocols that open the lane later, such as MQTT with UDP,
	// must have it ready before they report core.MediaOpen.
	Media() (core.MediaParams, bool)
	// Language is what the device speaks, as a BCP 47 tag; empty means unknown.
	// Return Peer.Device.Language unless the opening exchange said otherwise. The
	// runtime reads it once, after Open.
	Language() string
	// Recv returns the next message from the device, never nil. An adapter that
	// serves devices behind the connected one sets Sub, and reports with a
	// core.Presence with a Sub when one of them begins or ceases to answer: until
	// then the platform shows it offline. The runtime drops messages whose Sub is
	// no device registered behind this one. Frames that are
	// no message, or malformed but harmless, are skipped. It returns the error of
	// transport.Conn.Recv when the connection ends; any other error ends the
	// session as a protocol error.
	Recv() (core.Message, error)
	// Send encodes m and queues it with transport.Conn.Send, so it does not
	// block. It returns core.ErrUnsupported for a message the protocol cannot
	// express, and takes over the payload of a core.MediaFrame. That includes a
	// track it cannot carry, a core.PropertySet when it cannot write
	// properties, and anything with a Sub when it cannot address devices behind
	// the connected one.
	Send(m core.Message) error
	// Close says goodbye, if the protocol can, and closes the connection with
	// the reason. It does not block, may be called repeatedly, and is also called
	// after the connection was lost.
	Close(reason core.CloseReason)
}

// NativeClassifier is an optional interface of a Session. Over a connection
// that is not encrypted the runtime refuses, without the product's consent,
// every core.Native toward the device, unless the session says it is harmless.
type NativeClassifier interface {
	// HarmlessNative reports whether m cannot change what the device, or
	// anything it drives, does.
	HarmlessNative(m core.Native) bool
}

// Endpoints is what an adapter can mount to receive connections. More fields
// follow with more transports; an adapter ignores those it has no use for.
type Endpoints struct {
	// WebSocket accepts connections for the adapter. Mount it with GET on any
	// number of paths.
	WebSocket http.Handler
	// Acceptor admits connections of a transport the adapter runs itself.
	Acceptor transport.Acceptor
}

// Env is what an adapter is built from. A factory keeps what it needs and does
// not use it yet: operator commands build adapters where only Infra.Config,
// Infra.Store, Infra.Log and Log are set.
//
// Metrics is where an adapter registers counters of its own; it is nil there
// too.
type Env struct {
	Infra   *infra.Infra
	Tokens  *token.Signer
	Log     *slog.Logger
	Metrics prometheus.Registerer
	// Firmware decides what a device is to install. It may be nil, as for
	// operator commands: nothing is offered then.
	Firmware *firmware.Service
	// Tap is where an adapter shows what it receives and sends outside a
	// connection, such as a check-in over HTTP. It may be nil.
	Tap *tap.Hub
}

// FrameDescriber is implemented by an adapter that says what the frames of its
// connections mean, for the live message stream of a device. Without it only
// their size is shown.
type FrameDescriber interface {
	// Describer is asked for one per watched connection, when the first frame is
	// to be shown. ctx is that of the session.
	Describer(ctx context.Context, p Peer) tap.Describer
}

// Upgrader is an optional interface of an Adapter whose devices can have their
// firmware upgraded. Such an adapter encodes core.FirmwareCheck if it says
// Restart, and core.FirmwareUpgrade if it says Push.
type Upgrader interface {
	Upgrades() firmware.Support
}

// UpgradeSession is an optional interface of a Session of a Push adapter whose
// devices differ: false keeps the device from being offered anything.
type UpgradeSession interface {
	TakesUpgrades() bool
}

// Factory builds an adapter.
type Factory = func(env Env) (Adapter, error)

var registry = plugin.NewRegistry[Env, Adapter]("protocol")

// Register makes an adapter part of the gateway. It panics on a duplicate name.
func Register(name string, f Factory) { registry.Register(name, f) }

// Registered returns the registry behind Register.
func Registered() *plugin.Registry[Env, Adapter] { return registry }
