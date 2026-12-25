package device

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
)

// Plugins is what the registry asks of the protocol adapters and capabilities,
// which it does not import. Whoever enters devices for an operator passes it in
// Options, so that the operator commands and the APIs check the same things.
type Plugins interface {
	// NormalizeKey returns a device key in the form under which the adapter of
	// the named protocol looks a device up, or says what a key must look like.
	// An adapter without a fixed form returns it unchanged.
	NormalizeKey(protocol, key string) (string, error)
	// ValidateDeviceConfig checks the protocol configuration of a device
	// against that of its product. It gets an empty object for a device
	// without one.
	ValidateDeviceConfig(protocol string, product, device json.RawMessage) error
	// ValidateAddress checks the address of a device on a gateway that the
	// named protocol serves.
	ValidateAddress(protocol, address string) error
	// ServesSubDevices reports whether the named capability can serve a device
	// behind a gateway. An unknown capability is an error.
	ServesSubDevices(capability string) (bool, error)
}

// What an adapter refuses of what an operator enters; all are ErrInvalid.
var (
	ErrDeviceKey      = fmt.Errorf("%w: device key", ErrInvalid)
	ErrAddress        = fmt.Errorf("%w: address", ErrInvalid)
	ErrProtocolConfig = fmt.Errorf("%w: protocol configuration", ErrInvalid)
)

// refused marks a refusal of a plugin as that of kind; a check that could not
// be made stays a failure.
func refused(kind, err error) error {
	if errors.Is(err, ErrUnchecked) {
		return err
	}
	return fmt.Errorf("%w: %w", kind, err)
}

// Errors of Register and SetParent.
var (
	// ErrNoPlugins: the Registry was built without Options.Plugins and so
	// cannot check what an operator enters.
	ErrNoPlugins = errors.New("device: nothing can check what is entered: Options.Plugins is not set")
	// ErrUnchecked is wrapped by a Plugins that cannot make a check, which is
	// not a refusal of what was entered.
	ErrUnchecked = errors.New("device: the check cannot be made")
	// ErrProtocolMismatch: a device behind a gateway is spoken to by the
	// gateway's adapter.
	ErrProtocolMismatch = errors.New("device: its product uses another protocol than the gateway's")
	// ErrNotBehindGateway: a capability of the device's product serves only
	// devices with a connection of their own.
	ErrNotBehindGateway = errors.New("device: its product has a capability that cannot serve a device behind a gateway")
)

// behindGateway checks that a device of product p can sit behind parent at
// address.
func (r *Registry) behindGateway(ctx context.Context, c *ent.Client, parent uuid.UUID, p *ent.Product, address string) error {
	gateway, err := c.Device.Query().Where(entdevice.ID(parent)).
		WithProduct(func(q *ent.ProductQuery) { q.Select(product.FieldID, product.FieldProtocol) }).Only(ctx)
	if err != nil {
		return err
	}
	over := gateway.Edges.Product.Protocol
	if p.Protocol != over {
		return fmt.Errorf("%w: %s, and the gateway's is %s", ErrProtocolMismatch, p.Protocol, over)
	}
	for _, name := range p.Capabilities {
		serves, err := r.opts.Plugins.ServesSubDevices(name)
		if err != nil {
			return fmt.Errorf("capability %q: %w", name, err)
		}
		if !serves {
			return fmt.Errorf("%w: %q", ErrNotBehindGateway, name)
		}
	}
	if err := r.opts.Plugins.ValidateAddress(over, address); err != nil {
		return refused(ErrAddress, err)
	}
	return nil
}

// adapted checks what the adapter of the product says about a registration and
// puts the key into its form.
func (r *Registry) adapted(p *ent.Product, in *Registration) error {
	key, err := r.opts.Plugins.NormalizeKey(p.Protocol, in.Key)
	if err != nil {
		return refused(ErrDeviceKey, err)
	}
	in.Key = key
	config := in.ProtocolConfig
	if config == nil {
		config = json.RawMessage(`{}`)
	}
	if err := r.opts.Plugins.ValidateDeviceConfig(p.Protocol, p.ProtocolConfig, config); err != nil {
		return refused(ErrProtocolConfig, err)
	}
	return nil
}
