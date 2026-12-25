package session

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
)

// presence keeps the online state of a device in the database, as one
// connection sees it. The row is the only arbiter of which connection of a
// device is the current one: the last to claim it. ctx is bound to the tenant.
type presence struct {
	store      *store.Store
	device     uuid.UUID
	connection string
	encrypted  bool // whether the connection is
}

// claim makes this connection the current one.
func (p presence) claim(ctx context.Context) error {
	return p.store.Client(ctx).Device.UpdateOneID(p.device).
		SetOnline(true).SetConnectionID(p.connection).SetLinkEncrypted(p.encrypted).SetLastSeenAt(time.Now()).Exec(ctx)
}

// renew refreshes last_seen_at and reports whether this connection is still the
// current one. If a sweep has marked the device offline in the meantime, renew
// takes it back. A device that has been put behind a gateway has no connection of
// its own any more, so none is current.
func (p presence) renew(ctx context.Context) (current bool, err error) {
	c := p.store.Client(ctx).Device
	refresh := func() *ent.DeviceUpdate {
		return c.Update().Where(device.ID(p.device), device.ParentIDIsNil()).
			SetOnline(true).SetLinkEncrypted(p.encrypted).SetLastSeenAt(time.Now())
	}
	n, err := refresh().Where(device.ConnectionID(p.connection)).Save(ctx)
	if err != nil || n > 0 {
		return n > 0, err
	}
	n, err = refresh().Where(device.ConnectionIDIsNil()).SetConnectionID(p.connection).Save(ctx)
	return n > 0, err
}

// release marks the device offline, unless a newer connection has claimed it.
func (p presence) release(ctx context.Context) error {
	return p.store.Client(ctx).Device.Update().
		Where(device.ID(p.device), device.ConnectionID(p.connection)).
		SetOnline(false).ClearConnectionID().SetLinkEncrypted(false).SetLastSeenAt(time.Now()).Exec(ctx)
}
