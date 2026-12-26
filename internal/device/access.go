package device

// Who may see and control which device as an app user. Every operation of the
// app asks here; nothing else decides it.
//
// The rule: a device is held through one device, itself or, while it sits
// behind a gateway, that gateway. A user has the role of their binding to the
// holding device, if their account is active. A binding of its own that a
// device behind a gateway may still have counts for nothing while it is there.

import (
	"context"
	"fmt"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
)

// Access is what a user has of a device.
type Access struct {
	// Device has its product loaded.
	Device *ent.Device
	Role   devicebinding.Role
	// Since is when the access began, as far as the device goes: what was
	// recorded about it before belongs to whoever had it then.
	Since time.Time
	// Inherited reports that the access comes from the gateway the device sits
	// behind.
	Inherited bool
	// joined is when the binding it rests on was made, and user whose it is.
	joined time.Time
	user   uuid.UUID
}

// Behind is the access to a device behind the gateway of this one. Only the id,
// the parent, held_since, parent_since and carried of child are needed.
func (a Access) Behind(child *ent.Device) Access {
	return accessTo(child, &ent.DeviceBinding{Role: a.Role, CreatedAt: a.joined, UserID: a.user})
}

// User is whose access it is.
func (a Access) User() uuid.UUID { return a.user }

// Watchers are the accesses that the active users have to a device, the
// owner's first; none for a device that nobody holds or that is gone.
func (r *Registry) Watchers(ctx context.Context, deviceID uuid.UUID) ([]Access, error) {
	c := r.store.Client(ctx)
	d, err := c.Device.Query().Where(entdevice.ID(deviceID)).WithProduct().Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("device: watchers: %w", err)
	}
	bindings, err := c.DeviceBinding.Query().Where(devicebinding.DeviceID(holder(d)),
		devicebinding.HasUserWith(enduser.StatusEQ(enduser.StatusActive))).Order(devicebinding.ByID()).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("device: watchers: %w", err)
	}
	var out []Access
	for _, b := range bindings {
		if a := accessTo(d, b); a.Owner() {
			out = append([]Access{a}, out...)
		} else {
			out = append(out, a)
		}
	}
	return out, nil
}

// Owner reports that the user owns the device.
func (a Access) Owner() bool { return a.Role == devicebinding.RoleOwner }

// holder is the device whose bindings decide about d.
func holder(d *ent.Device) uuid.UUID {
	if d.ParentID != nil {
		return *d.ParentID
	}
	return d.ID
}

// accessTo is the access that binding b gives to d. It begins at the latest of:
// the binding, the holding and, for a device behind a gateway, when it came
// behind it, unless the user had access to it before that move and has had it
// ever since.
func accessTo(d *ent.Device, b *ent.DeviceBinding) Access {
	a := Access{Device: d, Role: b.Role, Since: b.CreatedAt, Inherited: d.ParentID != nil,
		joined: b.CreatedAt, user: b.UserID}
	later := func(t *time.Time) {
		if t != nil && t.After(a.Since) {
			a.Since = *t
		}
	}
	later(d.HeldSince)
	if d.ParentID != nil {
		later(d.ParentSince)
		if since, ok := d.Carried[b.UserID.String()]; ok && d.ParentSince != nil && !b.CreatedAt.After(*d.ParentSince) {
			a.Since = since
		}
	}
	return a
}

// Holder says which account holds a device that a user has access to, the
// user's own for an owner, and since when the user has had access; ErrNotBound if the user has no access. It is the
// rule of Access for those that have no Registry.
func Holder(ctx context.Context, c *ent.Client, userID, deviceID uuid.UUID) (uuid.UUID, time.Time, error) {
	none := func(err error) (uuid.UUID, time.Time, error) { return uuid.Nil, time.Time{}, err }
	d, err := c.Device.Query().Where(entdevice.ID(deviceID)).Only(ctx)
	if ent.IsNotFound(err) {
		return none(ErrNotBound)
	}
	if err != nil {
		return none(err)
	}
	b, err := bindingOf(ctx, c, userID, holder(d))
	if ent.IsNotFound(err) {
		return none(ErrNotBound)
	}
	if err != nil {
		return none(err)
	}
	owner, err := ownerOf(ctx, c, deviceID)
	return owner, accessTo(d, b).Since, err
}

// bindingOf is the binding of an active user to a device.
func bindingOf(ctx context.Context, c *ent.Client, userID, deviceID uuid.UUID) (*ent.DeviceBinding, error) {
	return c.DeviceBinding.Query().Where(devicebinding.UserID(userID), devicebinding.DeviceID(deviceID),
		devicebinding.HasUserWith(enduser.StatusEQ(enduser.StatusActive))).Only(ctx)
}

// Access says what a user has of a device; ErrNotBound if nothing, which is
// also the answer for a device that does not exist.
func (r *Registry) Access(ctx context.Context, userID, deviceID uuid.UUID) (Access, error) {
	c := r.store.Client(ctx)
	d, err := c.Device.Query().Where(entdevice.ID(deviceID)).WithProduct().Only(ctx)
	if ent.IsNotFound(err) {
		return Access{}, ErrNotBound
	}
	if err != nil {
		return Access{}, fmt.Errorf("device: access: %w", err)
	}
	b, err := bindingOf(ctx, c, userID, holder(d))
	if ent.IsNotFound(err) {
		return Access{}, ErrNotBound
	}
	if err != nil {
		return Access{}, fmt.Errorf("device: access: %w", err)
	}
	return accessTo(d, b), nil
}

// Held is one device of a user's home list: bound by the user and not behind a
// gateway. Binding is the id that pages the list.
type Held struct {
	Access
	Binding uuid.UUID
}

// Holdings lists the home list of a user, most recently bound first, from the
// one after the binding id after. A device behind a gateway is not in it: it is
// listed with the gateway.
func (r *Registry) Holdings(ctx context.Context, userID, after uuid.UUID, limit int) ([]Held, error) {
	var out []Held
	for len(out) < limit {
		q := r.store.Client(ctx).DeviceBinding.Query().Where(devicebinding.UserID(userID),
			devicebinding.HasUserWith(enduser.StatusEQ(enduser.StatusActive)))
		if after != uuid.Nil {
			q.Where(devicebinding.IDLT(after))
		}
		rows, err := q.WithDevice(func(d *ent.DeviceQuery) { d.WithProduct() }).
			Order(devicebinding.ByID(sql.OrderDesc())).Limit(limit).All(ctx)
		if err != nil {
			return nil, fmt.Errorf("device: holdings: %w", err)
		}
		for _, b := range rows {
			if b.Edges.Device.ParentID == nil && len(out) < limit {
				out = append(out, Held{Access: accessTo(b.Edges.Device, b), Binding: b.ID})
			}
		}
		if len(rows) < limit {
			break
		}
		after = rows[len(rows)-1].ID
	}
	return out, nil
}

// BehindGateway lists the devices that a user reaches through the gateway of
// an access, in order of id, from the one after after. A limit of zero means
// all of them.
func (r *Registry) BehindGateway(ctx context.Context, userID uuid.UUID, gateway Access, after uuid.UUID, limit int) ([]Access, error) {
	if gateway.Inherited {
		return nil, nil
	}
	b, err := bindingOf(ctx, r.store.Client(ctx), userID, gateway.Device.ID)
	if ent.IsNotFound(err) {
		return nil, ErrNotBound
	}
	if err != nil {
		return nil, fmt.Errorf("device: behind gateway: %w", err)
	}
	q := r.store.Client(ctx).Device.Query().Where(entdevice.ParentID(gateway.Device.ID)).WithProduct().
		Order(entdevice.ByID())
	if after != uuid.Nil {
		q.Where(entdevice.IDGT(after))
	}
	if limit > 0 {
		q.Limit(limit)
	}
	rows, err := q.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("device: behind gateway: %w", err)
	}
	out := make([]Access, len(rows))
	for i, d := range rows {
		out[i] = accessTo(d, b)
	}
	return out, nil
}

// Reach is every device a user has access to: the home list and what is behind
// its gateways. The devices have no product loaded.
func (r *Registry) Reach(ctx context.Context, userID uuid.UUID) ([]Access, error) {
	c := r.store.Client(ctx)
	bindings, err := c.DeviceBinding.Query().Where(devicebinding.UserID(userID),
		devicebinding.HasUserWith(enduser.StatusEQ(enduser.StatusActive))).WithDevice().All(ctx)
	if err != nil {
		return nil, fmt.Errorf("device: reach: %w", err)
	}
	var out []Access
	held := map[uuid.UUID]*ent.DeviceBinding{}
	for _, b := range bindings {
		if d := b.Edges.Device; d.ParentID == nil {
			out = append(out, accessTo(d, b))
			held[d.ID] = b
		}
	}
	ids := make([]uuid.UUID, 0, len(held))
	for id := range held {
		ids = append(ids, id)
	}
	children, err := c.Device.Query().Where(entdevice.ParentIDIn(ids...)).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("device: reach: %w", err)
	}
	for _, d := range children {
		out = append(out, accessTo(d, held[*d.ParentID]))
	}
	return out, nil
}
