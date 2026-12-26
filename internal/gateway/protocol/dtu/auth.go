package dtu

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/tenant"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

var (
	errClock  = errors.New("the clock is outside the allowed window")
	errReplay = errors.New("the opening was used before")
)

// authenticate checks the proof of an opening line and activates a device that
// connects for the first time.
func (a *adapter) authenticate(ctx context.Context, h hello) (core.DeviceRef, error) {
	none := core.DeviceRef{}
	// Set once the opening line names a device, so that whoever watches it sees
	// why it is turned away. The reason holds nothing of the line.
	var named core.DeviceRef
	refused := func(why string) {
		if w := a.tap.Watched(named.TenantID, named.DeviceID); w != nil {
			w.Emit(tap.Entry{Direction: tap.Up, Transport: transportTCP, Kind: tap.KindError, Name: "connection refused",
				Body: map[string]any{"error": why}})
		}
	}
	refuse := func(why string) (core.DeviceRef, error) {
		refused(why)
		return none, fmt.Errorf("%w: %s", transport.ErrUnauthenticated, why)
	}
	// Checked first: it needs no secret and tells nothing.
	if skew := a.now().Unix() - h.Time; skew > int64(a.cfg.ClockWindow.Seconds()) || -skew > int64(a.cfg.ClockWindow.Seconds()) {
		if a.tap.Any() { // only then is the device looked up
			named = a.name(ctx, h)
			refused("the clock of the DTU is wrong by " + strconv.FormatInt(skew, 10) + "s")
		}
		return none, fmt.Errorf("%w: %w by %ss", transport.ErrUnauthenticated, errClock, strconv.FormatInt(skew, 10))
	}
	boot := tenancy.Bypass(ctx, tenancy.DeviceBootstrap)
	p, err := a.store.Client(boot).Product.Query().Where(product.Key(h.Product)).Only(boot)
	if ent.IsNotFound(err) {
		return refuse("unknown product")
	}
	if err != nil {
		return none, fmt.Errorf("dtu: find the product: %w", err)
	}
	if p.Protocol != Name || p.Provisioning != category.ProvisioningPreregistered {
		return refuse("the product does not take DTUs")
	}
	ctx = tenancy.WithTenant(ctx, p.TenantID)
	c := a.store.Client(ctx)
	// The device key of a DTU is its serial number.
	d, err := c.Device.Query().Where(entdevice.ProductID(p.ID), entdevice.DeviceKey(h.Serial)).Only(ctx)
	if ent.IsNotFound(err) {
		return refuse("the device is not registered")
	}
	if err != nil {
		return none, fmt.Errorf("dtu: find the device: %w", err)
	}
	named = core.DeviceRef{TenantID: p.TenantID, DeviceID: d.ID}
	if d.SerialNumber != "" && d.SerialNumber != h.Serial {
		return refuse("the registered serial number is another")
	}
	key, err := device.SerialKey(a.masterKey, p.Key, h.Serial)
	if err != nil {
		return none, fmt.Errorf("dtu: derive the key: %w", err)
	}
	if !device.VerifyProof(key, h.challenge(), h.MAC) {
		return refuse("the proof does not fit")
	}
	// Only after the proof: nobody without the key can use up a nonce. It is
	// kept for as long as its timestamp can be accepted.
	fresh, err := a.kv.SetNX(ctx, "dtu:nonce:"+d.ID.String()+":"+h.Nonce, []byte{1}, 2*a.cfg.ClockWindow)
	if err != nil {
		return none, fmt.Errorf("dtu: remember the nonce: %w", err)
	}
	if !fresh {
		refused("the opening was used before")
		return none, fmt.Errorf("%w: %w", transport.ErrUnauthenticated, errReplay)
	}
	// The runtime checks these too, but a device that it would refuse must not
	// be activated.
	active, err := c.Tenant.Query().Where(tenant.ID(p.TenantID), tenant.StatusEQ(tenant.StatusActive)).Exist(ctx)
	if err != nil {
		return none, fmt.Errorf("dtu: read the tenant: %w", err)
	}
	switch {
	case !active || p.Status != product.StatusActive:
		return none, fmt.Errorf("%w: tenant or product is not active", transport.ErrForbidden)
	case d.ParentID != nil:
		return none, fmt.Errorf("%w: device sits behind a gateway", transport.ErrForbidden)
	}
	if _, err := a.devices.Activate(ctx, d.ID, ""); errors.Is(err, device.ErrDisabled) {
		return none, fmt.Errorf("%w: device is disabled", transport.ErrForbidden)
	} else if err != nil {
		return none, fmt.Errorf("dtu: activate: %w", err)
	}
	return core.DeviceRef{
		TenantID: p.TenantID, ProductID: p.ID, DeviceID: d.ID, ProductKey: p.Key, DeviceKey: d.DeviceKey,
		// The key is derived from the serial number and was never issued for a
		// later generation: raising the device's epoch revokes it for good.
		Epoch: core.Epoch(0),
	}, nil
}

// name finds the device an opening line claims to be, or nothing.
func (a *adapter) name(ctx context.Context, h hello) core.DeviceRef {
	boot := tenancy.Bypass(ctx, tenancy.DeviceBootstrap)
	p, err := a.store.Client(boot).Product.Query().Where(product.Key(h.Product), product.Protocol(Name)).Only(boot)
	if err != nil {
		return core.DeviceRef{}
	}
	ctx = tenancy.WithTenant(ctx, p.TenantID)
	d, err := a.store.Client(ctx).Device.Query().Where(entdevice.ProductID(p.ID), entdevice.DeviceKey(h.Serial)).Only(ctx)
	if err != nil {
		return core.DeviceRef{}
	}
	return core.DeviceRef{TenantID: p.TenantID, DeviceID: d.ID}
}
