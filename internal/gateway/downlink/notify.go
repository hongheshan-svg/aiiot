package downlink

// Messages to a session that are about the platform's own state rather than for
// the device.

import (
	"context"
	"encoding/json"
	"fmt"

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
