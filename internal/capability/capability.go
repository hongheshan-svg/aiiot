// Package capability is the contract for what the platform does with a
// connected device: hold a conversation, record telemetry, use its tools. A
// product lists the capabilities its devices get, and each is attached to every
// session. A capability lives in a subpackage, registers itself, and is
// imported in cmd/aiiotd/plugins.go.
package capability

import (
	"context"
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/core/plugin"
	"github.com/hongheshan-svg/aiiot/internal/infra"
)

// Capability creates handlers. It is shared by all sessions of a node.
type Capability interface {
	// Name is what products list, such as "voice".
	Name() string
	// Attach adds the capability to a session. ctx is bound to the tenant and
	// ends the moment the session does, with a *transport.ClosedError as its
	// cause: run all work for the device under it. Attach is part of the
	// handshake, so connect to slow services later. An error ends the session.
	Attach(ctx context.Context, s Session) (Handler, error)
}

// Handler is a capability at work in one session.
type Handler interface {
	// Handle receives every message from the device, media frames included, in
	// the order of arrival. Ignore the types that are not of interest, the media
	// tracks it does not work with, and, unless it serves devices behind a
	// gateway, messages with a Sub (see core.Message). It must
	// return quickly and hand longer work to a goroutine: while it runs, nothing
	// else from the device is seen, not even core.MediaAbort. It is not called
	// after Close.
	Handle(ctx context.Context, m core.Message)
	// Close is called once, after ctx has ended, and waits for the handler's
	// goroutines. Results that must be stored need a context of their own, from
	// context.WithoutCancel, and a short timeout.
	Close()
}

// ServiceHandler is implemented by handlers that carry out services themselves,
// as the MCP capability does by calling a tool on the device. The first handler
// that takes a call answers it; a call nobody takes goes to the device as
// core.ServiceCall.
type ServiceHandler interface {
	// CallService may block until ctx ends and can run several times at once. A
	// failure reported by the device belongs in ServiceReply.Error. A call with a
	// Sub is for a device behind the connected one: a handler that cannot reach
	// that device must not take it.
	CallService(ctx context.Context, call core.ServiceCall) (reply core.ServiceReply, handled bool, err error)
}

// Session is a connected device as a capability sees it. All methods are safe
// for concurrent use.
type Session interface {
	// ID identifies the connection. It is the connection_id in the database.
	ID() string
	Device() core.DeviceRef
	Product() *core.Product
	// Language is the language of the device as a canonical BCP 47 tag, such as
	// "zh-CN"; empty means unknown. The language of the conversation belongs to
	// the agent, not to the device.
	Language() string
	// Media returns the media parameters. They are valid when core.MediaOpen
	// arrives; read them then, since some protocols negotiate them late. It is
	// false while there is no media lane.
	Media() (core.MediaParams, bool)
	// Send queues a message or media frame for the device and never blocks.
	// There is no pacing: send each frame when it is due, because frames that
	// pile up behind a slow network are dropped, oldest first. The payload of a
	// frame must not be reused. The error is core.ErrUnsupported if the protocol
	// cannot express m, or matches transport.ErrClosed when the session ends.
	Send(m core.Message) error
	// DiscardMedia removes frames not yet on the network and returns their
	// number. Use it when the device aborts.
	DiscardMedia() int
	// Call runs a service of the device, wherever it is implemented, and waits
	// until ctx ends. Do not call it from Handle, which would block the reply,
	// or from Attach.
	Call(ctx context.Context, call core.ServiceCall) (core.ServiceReply, error)
	// Close ends the session. It returns at once.
	Close(reason core.CloseReason)
	// Log is a logger that names the session. Never log audio or credentials.
	Log() *slog.Logger
}

// Env is what a capability is built from.
type Env struct {
	Infra   *infra.Infra
	Metrics prometheus.Registerer
	Log     *slog.Logger
}

// Factory builds a capability.
type Factory = func(env Env) (Capability, error)

var registry = plugin.NewRegistry[Env, Capability]("capability")

// Register makes a capability available to products. It panics on a duplicate
// name.
func Register(name string, f Factory) { registry.Register(name, f) }

// Registered returns the registry behind Register.
func Registered() *plugin.Registry[Env, Capability] { return registry }
