package session

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/tenant"
)

// presence keeps the online state of a device in the database, as one
// connection sees it. The row is the only arbiter of which connection of a
// device is the current one: the last to claim it. ctx is bound to the tenant.
type presence struct {
	store      *store.Store
	device     uuid.UUID
	connection string
	encrypted  bool  // whether the connection is
	epoch      int64 // of the credential that the connection was let in by
}

// errRevoked: what let the connection in no longer holds.
var errRevoked = fmt.Errorf("%w: access of the device was revoked", transport.ErrUnauthenticated)

// eligible is what a device must be for its connection to go on. Its tenant has
// to be active besides, see tenantActive.
func eligible(epoch int64) []predicate.Device {
	return []predicate.Device{device.StatusEQ(device.StatusActive), device.CredentialEpoch(epoch),
		device.ParentIDIsNil(), device.HasProductWith(product.StatusEQ(product.StatusActive))}
}

func tenantActive(ctx context.Context, c *ent.Client) error {
	ok, err := c.Tenant.Query().Where(tenant.StatusEQ(tenant.StatusActive)).Exist(ctx)
	if err == nil && !ok {
		return errRevoked
	}
	return err
}

// check returns errRevoked unless the device may still be connected.
func (p presence) check(ctx context.Context) error {
	c := p.store.Client(ctx)
	if err := tenantActive(ctx, c); err != nil {
		return err
	}
	ok, err := c.Device.Query().Where(device.ID(p.device)).Where(eligible(p.epoch)...).Exist(ctx)
	if err == nil && !ok {
		return errRevoked
	}
	return err
}

// claim makes this connection the current one, if the device still may connect:
// one statement, so that what was revoked since the handshake is not missed.
func (p presence) claim(ctx context.Context) error {
	c := p.store.Client(ctx)
	if err := tenantActive(ctx, c); err != nil {
		return err
	}
	n, err := c.Device.Update().Where(device.ID(p.device)).Where(eligible(p.epoch)...).
		SetOnline(true).SetConnectionID(p.connection).SetLinkEncrypted(p.encrypted).SetLastSeenAt(time.Now()).Save(ctx)
	if err == nil && n == 0 {
		return errRevoked
	}
	return err
}

// renew refreshes last_seen_at and reports whether this connection is still the
// current one. If a sweep has marked the device offline in the meantime, renew
// takes it back. A device that has been put behind a gateway has no connection of
// its own any more, so none is current. It returns errRevoked if the device may
// not be connected any more.
func (p presence) renew(ctx context.Context) (current bool, err error) {
	client := p.store.Client(ctx)
	if err := tenantActive(ctx, client); err != nil {
		return false, err
	}
	c := client.Device
	refresh := func() *ent.DeviceUpdate {
		return c.Update().Where(device.ID(p.device)).Where(eligible(p.epoch)...).
			SetOnline(true).SetLinkEncrypted(p.encrypted).SetLastSeenAt(time.Now())
	}
	n, err := refresh().Where(device.ConnectionID(p.connection)).Save(ctx)
	if err != nil || n > 0 {
		return n > 0, err
	}
	n, err = refresh().Where(device.ConnectionIDIsNil()).SetConnectionID(p.connection).Save(ctx)
	if err != nil || n > 0 {
		return n > 0, err
	}
	// Replaced, or revoked? Behind a gateway is neither: it is just not current.
	d, err := c.Query().Where(device.ID(p.device)).Only(ctx)
	if ent.IsNotFound(err) || err == nil && d.ParentID != nil {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return false, p.check(ctx)
}

// release marks the device offline, unless a newer connection has claimed it.
func (p presence) release(ctx context.Context) error {
	return p.store.Client(ctx).Device.Update().
		Where(device.ID(p.device), device.ConnectionID(p.connection)).
		SetOnline(false).ClearConnectionID().SetLinkEncrypted(false).SetLastSeenAt(time.Now()).Exec(ctx)
}
