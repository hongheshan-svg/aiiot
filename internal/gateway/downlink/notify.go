package downlink

// Messages to a session that are about the platform's own state rather than for
// the device.

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// NotifyPending tells the session that serves a device that commands wait for
// it. It is for commands stored with Enqueue inside a transaction, once that
// has been committed. An error changes nothing: the commands are delivered at
// the next connection.
func (c *Client) NotifyPending(ctx context.Context, device uuid.UUID) error {
	_, err := c.do(ctx, device, OpPending, nil, defaultSendTimeout)
	return err
}

// servedTimeout is long for a request that any gateway node answers at once.
const servedTimeout = time.Second

// Disconnect tells the session of a device to look at whether it is still the
// current one. The caller has already recorded that it is not; a session that
// misses this finds out when it renews. ctx is bound to the tenant.
func (c *Client) Disconnect(ctx context.Context, device uuid.UUID) error {
	scope, err := tenancy.FromContext(ctx)
	if err != nil {
		return err
	}
	tenant, ok := scope.Tenant()
	if !ok {
		return tenancy.ErrNoScope
	}
	data, err := json.Marshal(Request{Op: OpReplaced})
	if err != nil {
		return fmt.Errorf("downlink: %w", err)
	}
	if err := c.bus.Publish(ctx, Subject(tenant, device), data); err != nil {
		return fmt.Errorf("downlink: disconnect: %w", err)
	}
	return nil
}

// RecheckSubject is where every node hears that what some connections were let
// in by has been taken away. No stream may capture it.
const RecheckSubject = "gw.recheck"

// Recheck names the connections that are to look again: those of the devices of
// a product, or without one of a tenant. With Gateway, only what that gateway
// knows of the devices behind it is to be read again.
type Recheck struct {
	Tenant  uuid.UUID `json:"tenant"`
	Product uuid.UUID `json:"product,omitzero"`
	Gateway uuid.UUID `json:"gateway,omitzero"`
}

// Recheck tells every node, which then checks its own connections a few at a
// time. The caller has already recorded the change; a node that misses this
// finds out as its connections renew.
func (c *Client) Recheck(ctx context.Context, what Recheck) error {
	data, err := json.Marshal(what)
	if err == nil {
		err = c.bus.Publish(ctx, RecheckSubject, data)
	}
	if err != nil {
		return fmt.Errorf("downlink: recheck: %w", err)
	}
	return nil
}

// ServesSubject is where a gateway node answers if it serves an optional
// transport of an adapter, so that whoever configures a product can be told
// that none does. No stream may capture it.
func ServesSubject(adapter, transport string) string {
	return "gw.serves." + adapter + "." + transport
}

// Served reports whether any node answers for the transport.
func (c *Client) Served(ctx context.Context, adapter, transport string) bool {
	ctx, cancel := context.WithTimeout(ctx, servedTimeout)
	defer cancel()
	_, err := c.bus.Request(ctx, ServesSubject(adapter, transport), nil)
	return err == nil
}
