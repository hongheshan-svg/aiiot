// Package capability is the contract for what the platform does with a
// connected device: hold a conversation, record telemetry, use its tools. A
// product lists the capabilities its devices get. A capability lives in a
// subpackage, registers itself, and is imported in cmd/aiiotd/plugins.go.
//
// A device's own product decides what it gets, also behind a gateway, where the
// session of the gateway speaks for it. There only capabilities that declare
// with SubDeviceCapability that they can serve such a device take part. The capabilities of the connected
// device's product are attached when its session starts and see its messages
// and calls, those without a Sub. A message or call with a Sub goes only to the
// capabilities that the product of that device behind the gateway lists, in its
// order; one that the gateway's product does not list is attached to the
// session when the first such device is seen.
package capability

import (
	"context"
	"errors"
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
	//
	// For a capability that only devices behind the connected one have, Attach is
	// called later, at most once per session, between two calls of Handle. An
	// error then does not end the session: it is logged, and Attach is tried
	// again when the list of those devices is next read. Device and Product of
	// the session are still those of the connected device.
	Attach(ctx context.Context, s Session) (Handler, error)
}

// SubDeviceCapability is a Capability that can serve devices behind a gateway:
// its handler looks at the Sub of messages and calls and keeps the devices
// apart. A capability that does not implement it is never attached for such a
// device and sees nothing about it, and a device whose product lists it cannot
// be put behind a gateway.
type SubDeviceCapability interface {
	Capability
	// ServesSubDevices always returns the same answer.
	ServesSubDevices() bool
}

// ServesSubDevices reports whether c can serve devices behind a gateway.
func ServesSubDevices(c Capability) bool {
	s, ok := c.(SubDeviceCapability)
	return ok && s.ServesSubDevices()
}

// Handler is a capability at work in one session.
type Handler interface {
	// Handle receives, in the order of arrival, every message from the connected
	// device, media frames included, if its product lists the capability, and,
	// if the capability is a SubDeviceCapability, those about the devices behind
	// it whose products list it, with their Sub. Ignore the types that are not
	// of interest and the media tracks it does not work with. It must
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
	// failure reported by the device belongs in ServiceReply.Error. A handler
	// of a SubDeviceCapability is also offered the calls with a Sub, for the
	// devices behind the connected one whose products list the capability; no
	// other handler sees such a call. The runtime fills in the ID of the reply,
	// and its Sub if empty. A call that the runtime refuses, such as over an
	// unencrypted link, is offered to nobody.
	CallService(ctx context.Context, call core.ServiceCall) (reply core.ServiceReply, handled bool, err error)
}

// PropertyHandler is implemented by handlers that set properties themselves, as
// the MCP capability does for those that the thing model backs with a tool. A
// property goes to the first handler that backs it, and to the protocol, in the
// core.PropertySet, if none does.
type PropertyHandler interface {
	// Backs reports whether the handler sets the property of the device at
	// address sub, or of the connected device if sub is empty. It answers from
	// memory.
	Backs(sub, property string) bool
	// SetProperties sets the values, all of which Backs has claimed, with the
	// rules of ServiceHandler.CallService. The Result of the reply is
	// a core.SetResult, also beside an Error.
	SetProperties(ctx context.Context, set core.PropertySet) (core.ServiceReply, error)
}

// ServiceSource is implemented by handlers that find out from the connected
// device what services it offers.
type ServiceSource interface {
	// DiscoveredServices returns the complete list; known is false until there is
	// one. It answers from memory. The handler has checked every input schema
	// with device.CheckDeviceSchema.
	DiscoveredServices() (list []core.ServiceSpec, known bool)
}

// ErrBusy is returned by Session.Report when too many reports wait.
var ErrBusy = errors.New("capability: too many reports are waiting")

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
	// Send queues a message or media frame for the device and never blocks. Over
	// a link that is not encrypted, whatever may control the device, such as a
	// core.ServiceCall or an MCP tool call, returns core.ErrLinkNotEncrypted
	// unless the product allows it; checking that may read the database. What a
	// conversation needs is never checked.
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
	// Services returns the services of the connected device as far as they are
	// known at the moment: those its product declares together with those it has
	// reported, see core.ThingModel.WithDiscovered. Hidden and user-only ones are
	// among them; leave them out where they do not belong. The list is shared:
	// treat it as read-only.
	Services() []core.ServiceSpec
	// SetProperties asks the device to change properties and waits for its
	// answer, with the rules of Call. A PropertyHandler, or else the protocol,
	// sets them. Whether the thing model lets them be written is for the caller
	// to check.
	SetProperties(ctx context.Context, set core.PropertySet) (core.ServiceReply, error)
	// Sub returns the device behind this one at address, as in the Sub of a
	// message. It is false for an address without a usable device. Messages whose
	// Sub is not one never reach a handler. The answer comes from memory, except
	// that now and then it is read from the database; it may be a minute old.
	Sub(address string) (core.DeviceRef, bool)
	// SubDevice is Sub together with the product of that device, from the same
	// reading of the list. The product is shared: treat it as read-only.
	SubDevice(address string) (core.DeviceRef, *core.Product, bool)
	// Report hands the session a fact that the capability has found out in place
	// of the device: a core.Presence with a Sub, saying whether a device behind
	// this one answers, or a core.PropertyReport with values it has read.
	// Handlers, its own included, then see it as if the device had sent it. It
	// does not block. The error is core.ErrUnsupported for any other message,
	// ErrBusy, or matches transport.ErrClosed when the session ends.
	Report(m core.Message) error
	// Close ends the session. It returns at once.
	Close(reason core.CloseReason)
	// Log is a logger that names the session. Never log audio or credentials.
	Log() *slog.Logger
}

// PersistentSession is an optional interface of a Session. Persistent reports
// that the connection stays open between conversations: each one ends with a
// core.MediaClose that has End set, and the connection may be idle for weeks.
type PersistentSession interface {
	Persistent() bool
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
