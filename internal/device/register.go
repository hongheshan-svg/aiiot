package device

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicegroup"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
)

// Errors of preregistered devices and gateways.
var (
	// ErrNotRegistered: nobody has entered the device, and its product creates
	// none by itself. It matches ErrUnknownDevice.
	ErrNotRegistered = fmt.Errorf("%w: it has not been registered", ErrUnknownDevice)
	// ErrNotPreregistered: the product's devices come into being by check-in and
	// activation code.
	ErrNotPreregistered = errors.New("device: the product is not preregistered")
	// ErrDisabled: the device has been disabled.
	ErrDisabled = errors.New("device: disabled")
	// ErrInvalid: a value is missing or malformed.
	ErrInvalid = errors.New("device: invalid")
	// ErrExists: the product already has a device with this key.
	ErrExists = errors.New("device: the product already has a device with this key")
	// ErrNoProduct: there is no such product.
	ErrNoProduct = errors.New("device: no such product")
	// ErrNoGroup: there is no such group.
	ErrNoGroup = errors.New("device: no such group")
	// ErrNoParent: there is no such gateway.
	ErrNoParent = errors.New("device: no such parent device")
	// ErrNestedParent: the parent is itself behind a gateway.
	ErrNestedParent = errors.New("device: the parent is itself behind a gateway")
	// ErrHasChildren: a gateway cannot be put behind another one.
	ErrHasChildren = errors.New("device: it has devices behind it and cannot be given a parent")
	// ErrAddressTaken: another device of the gateway has the address.
	ErrAddressTaken = errors.New("device: the gateway already has a device at this address")
)

const (
	maxAddress = 128
)

// Registration is a device that an operator enters. ProductID and Key are
// required, ParentID and Address go together.
type Registration struct {
	ProductID    uuid.UUID
	Key          string // unique within the product
	SerialNumber string
	Name         string
	GroupID      *uuid.UUID
	// ParentID is the gateway the device sits behind, Address where it is on it,
	// such as a Modbus slave number.
	ParentID *uuid.UUID
	Address  string
	// ProtocolConfig is a JSON object for the adapter; nil means an empty one.
	ProtocolConfig json.RawMessage
}

// plain reports whether s is a value to store as it is: at most max bytes of
// text without control characters or space around it.
func plain(s string, max int) bool {
	return len(s) <= max && s == strings.TrimSpace(s) && s == clean(s, max)
}

func (in Registration) check() error {
	switch {
	case in.Key == "" || !plain(in.Key, maxIdentity):
		return fmt.Errorf("%w: device key", ErrInvalid)
	case in.SerialNumber != "" && !ValidSerial(in.SerialNumber):
		return fmt.Errorf("%w: serial number: 1 to 32 printable ASCII characters", ErrInvalid)
	case !ValidName(in.Name):
		return fmt.Errorf("%w: name", ErrInvalid)
	}
	return checkPlace(in.ParentID, in.Address)
}

// checkPlace checks a parent and an address for it.
func checkPlace(parentID *uuid.UUID, address string) error {
	switch {
	case (parentID == nil) != (address == ""):
		return fmt.Errorf("%w: a parent and an address go together", ErrInvalid)
	case !plain(address, maxAddress):
		return fmt.Errorf("%w: address", ErrInvalid)
	}
	return nil
}

// Register enters a device of a preregistered product. It is inactive until
// Activate. The key takes the form of the product's protocol, which also checks
// the device's configuration, so Options.Plugins is needed.
func (r *Registry) Register(ctx context.Context, in Registration) (d *ent.Device, err error) {
	if err := in.check(); err != nil {
		return nil, err
	}
	if r.opts.Plugins == nil {
		return nil, ErrNoPlugins
	}
	err = r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		p, err := c.Product.Query().Where(product.ID(in.ProductID)).Only(ctx)
		if ent.IsNotFound(err) {
			return ErrNoProduct
		}
		if err != nil {
			return err
		}
		if p.Provisioning != category.ProvisioningPreregistered {
			return ErrNotPreregistered
		}
		// A copy: the transaction may run again.
		in := in
		if err := r.adapted(p, &in); err != nil {
			return err
		}
		if in.GroupID != nil {
			ok, err := c.DeviceGroup.Query().Where(devicegroup.ID(*in.GroupID)).Exist(ctx)
			if err != nil {
				return err
			}
			if !ok {
				return ErrNoGroup
			}
		}
		taken, err := c.Device.Query().Where(entdevice.ProductID(in.ProductID), entdevice.DeviceKey(in.Key)).Exist(ctx)
		if err != nil {
			return err
		}
		if taken {
			return ErrExists
		}
		if in.ParentID != nil {
			if err := r.claim(ctx, c, *in.ParentID, in.Address); err != nil {
				return err
			}
			if err := r.behindGateway(ctx, c, *in.ParentID, p, in.Address); err != nil {
				return err
			}
		}
		create := c.Device.Create().SetProductID(in.ProductID).SetDeviceKey(in.Key).SetSerialNumber(in.SerialNumber).
			SetName(in.Name).SetNillableGroupID(in.GroupID).SetNillableParentID(in.ParentID).SetAddress(in.Address)
		if in.ProtocolConfig != nil {
			create.SetProtocolConfig(in.ProtocolConfig)
		}
		if in.ParentID != nil {
			now := time.Now().UTC().Truncate(time.Microsecond)
			create.SetHeldSince(now).SetParentSince(now)
		}
		d, err = create.Save(ctx)
		return err
	})
	if err != nil {
		return nil, wrap("register", err)
	}
	return d, nil
}

// claim checks that a device can be put at address behind parent. It writes the
// parent's row first, which keeps the parent from getting a parent of its own
// until the transaction ends.
func (r *Registry) claim(ctx context.Context, c *ent.Client, parent uuid.UUID, address string) error {
	n, err := c.Device.Update().Where(entdevice.ID(parent), entdevice.ParentIDIsNil()).SetUpdatedAt(r.now()).Save(ctx)
	if err != nil {
		return err
	}
	if n != 1 {
		nested, err := c.Device.Query().Where(entdevice.ID(parent)).Exist(ctx)
		if err != nil {
			return err
		}
		if nested {
			return ErrNestedParent
		}
		return ErrNoParent
	}
	taken, err := c.Device.Query().Where(entdevice.ParentID(parent), entdevice.Address(address)).Exist(ctx)
	if err != nil {
		return err
	}
	if taken {
		return ErrAddressTaken
	}
	return nil
}

// Moved is what moving a device did.
type Moved struct {
	// Taken reports that whoever held the device holds it no longer.
	Taken bool
	// Discarded are the object keys of the recordings of the deleted
	// conversations: empty the trash of them after the move.
	Discarded []string
}

// SetParent is Move for a device that the move takes from nobody.
func (r *Registry) SetParent(ctx context.Context, id uuid.UUID, parentID *uuid.UUID, address string) error {
	_, err := r.Move(ctx, id, parentID, address, false)
	return err
}

// Move puts a device behind a gateway at address, moves it, or with a nil parent
// and an empty address takes it out again. A device that changes its place goes
// offline: nobody has reached it there yet. A new place behind a gateway is
// checked as by Register, which needs Options.Plugins.
//
// A move that takes the device from the user who holds it, ending what was
// theirs as changeHands does, happens only if confirmed is set; otherwise
// nothing changes and the error is ErrBound.
func (r *Registry) Move(ctx context.Context, id uuid.UUID, parentID *uuid.UUID, address string, confirmed bool) (out Moved, err error) {
	if err := checkPlace(parentID, address); err != nil {
		return out, err
	}
	if parentID != nil && *parentID == id {
		return out, fmt.Errorf("%w: a device cannot sit behind itself", ErrInvalid)
	}
	if parentID != nil && r.opts.Plugins == nil {
		return out, ErrNoPlugins
	}
	err = r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		out = Moved{}
		done, err := r.changeHands(ctx, c, id, handing{gateway: parentID}, func() error {
			return r.place(ctx, c, id, parentID, address)
		})
		if err != nil {
			return err
		}
		if done.taken && !confirmed {
			return ErrBound // rolls the move back
		}
		out = Moved{Taken: done.taken, Discarded: done.discarded}
		return nil
	})
	if err != nil {
		return Moved{}, wrap("move", err)
	}
	return out, nil
}

// place writes the new place of a device, which the caller has locked.
func (r *Registry) place(ctx context.Context, c *ent.Client, id uuid.UUID, parentID *uuid.UUID, address string) error {
	current, err := c.Device.Query().Where(entdevice.ID(id)).WithProduct().Only(ctx)
	if err != nil {
		return err
	}
	if parentID == nil {
		u := c.Device.UpdateOne(current).ClearParentID().ClearParentSince().ClearCarried().SetAddress("")
		if current.ParentID != nil {
			u.SetOnline(false).ClearConnectionID().SetLinkEncrypted(false)
		}
		return u.Exec(ctx)
	}
	u := c.Device.UpdateOneID(id).SetParentID(*parentID).SetAddress(address)
	if current.ParentID == nil || *current.ParentID != *parentID || current.Address != address {
		if err := r.claim(ctx, c, *parentID, address); err != nil {
			return err
		}
		if err := r.behindGateway(ctx, c, *parentID, current.Edges.Product, address); err != nil {
			return err
		}
		u.SetOnline(false).ClearConnectionID().SetLinkEncrypted(false)
	}
	if current.ParentID == nil || *current.ParentID != *parentID {
		// Not the registry's clock: see beginHolding.
		u.SetParentSince(time.Now().UTC().Truncate(time.Microsecond))
		// It is the gateway owner's now: a code for it alone must not come back
		// to life when it is moved away again.
		if _, err := revokeClaims(ctx, c, r.now(), id); err != nil {
			return err
		}
	}
	// Written before its children are counted: whoever gives it one writes this
	// row too, and so waits.
	if err := u.Exec(ctx); err != nil {
		return err
	}
	gateway, err := c.Device.Query().Where(entdevice.ParentID(id)).Exist(ctx)
	if err != nil {
		return err
	}
	if gateway {
		return ErrHasChildren
	}
	return nil
}

// Children returns the devices behind a gateway, ordered by address.
func (r *Registry) Children(ctx context.Context, parentID uuid.UUID) ([]*ent.Device, error) {
	list, err := r.store.Client(ctx).Device.Query().Where(entdevice.ParentID(parentID)).
		Order(entdevice.ByAddress()).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("device: children: %w", err)
	}
	return list, nil
}

// Roster is Children for the hot path: the devices have their product loaded,
// and both have only what identifies them and says whether they may be used.
func (r *Registry) Roster(ctx context.Context, parentID uuid.UUID) ([]*ent.Device, error) {
	list, err := r.store.Client(ctx).Device.Query().Where(entdevice.ParentID(parentID)).
		WithProduct(func(q *ent.ProductQuery) {
			q.Select(product.FieldID, product.FieldKey, product.FieldStatus, product.FieldProvisioning)
		}).
		Select(entdevice.FieldID, entdevice.FieldTenantID, entdevice.FieldProductID, entdevice.FieldDeviceKey,
			entdevice.FieldClientID, entdevice.FieldLanguage, entdevice.FieldStatus, entdevice.FieldAddress, entdevice.FieldParentSince).
		All(ctx)
	if err != nil {
		return nil, fmt.Errorf("device: roster: %w", err)
	}
	return list, nil
}

// Child returns the device at address behind a gateway, or ErrUnknownDevice.
func (r *Registry) Child(ctx context.Context, parentID uuid.UUID, address string) (*ent.Device, error) {
	d, err := r.store.Client(ctx).Device.Query().
		Where(entdevice.ParentID(parentID), entdevice.Address(address)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrUnknownDevice
	}
	if err != nil {
		return nil, fmt.Errorf("device: child: %w", err)
	}
	return d, nil
}

// Activate records the first authenticated connection of a preregistered device:
// the caller has verified its credential. clientID is what it showed, and may be
// empty for a protocol without one. A device that is already active is returned
// as it is.
func (r *Registry) Activate(ctx context.Context, id uuid.UUID, clientID string) (*ent.Device, error) {
	return r.activate(ctx, id, clientID)
}

// ActivateBehind is Activate for a device that a gateway has spoken for: only
// while it is at that address behind the gateway, and ErrUnknownDevice once it
// is not.
func (r *Registry) ActivateBehind(ctx context.Context, id, gateway uuid.UUID, address string) (*ent.Device, error) {
	return r.activate(ctx, id, "", entdevice.ParentID(gateway), entdevice.Address(address))
}

func (r *Registry) activate(ctx context.Context, id uuid.UUID, clientID string, at ...predicate.Device) (*ent.Device, error) {
	if !plain(clientID, maxIdentity) {
		return nil, fmt.Errorf("%w: client id", ErrInvalid)
	}
	preregistered := entdevice.HasProductWith(product.Provisioning(category.ProvisioningPreregistered))
	_, err := r.store.Client(ctx).Device.Update().
		Where(entdevice.ID(id), entdevice.StatusEQ(entdevice.StatusInactive), preregistered).Where(at...).
		SetStatus(entdevice.StatusActive).SetActivatedAt(r.now()).SetClientID(clientID).Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("device: activate: %w", err)
	}
	d, err := r.store.Client(ctx).Device.Query().Where(entdevice.ID(id)).Where(at...).WithProduct().Only(ctx)
	switch {
	case ent.IsNotFound(err):
		return nil, ErrUnknownDevice
	case err != nil:
		return nil, fmt.Errorf("device: activate: %w", err)
	case d.Edges.Product.Provisioning != category.ProvisioningPreregistered:
		return nil, ErrNotPreregistered
	case d.Status == entdevice.StatusDisabled:
		return nil, ErrDisabled
	}
	return d, nil
}

// wrap leaves the errors of this package as they are and says what failed for
// the others. A duplicate from a race still matches store.IsDuplicate.
func wrap(what string, err error) error {
	for _, own := range []error{ErrUnknownDevice, ErrNotPreregistered, ErrExists, ErrNoProduct, ErrNoGroup,
		ErrNoParent, ErrNestedParent, ErrHasChildren, ErrAddressTaken, ErrProtocolMismatch, ErrNotBehindGateway, ErrInvalid} {
		if errors.Is(err, own) {
			return err
		}
	}
	return fmt.Errorf("device: %s: %w", what, err)
}
