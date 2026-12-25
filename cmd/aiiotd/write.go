package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
)

// propertyValues reads "property=value" pairs. A value that is JSON is taken as
// it is, anything else as a string.
func propertyValues(pairs []string) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	for _, pair := range pairs {
		name, value, ok := strings.Cut(pair, "=")
		if !ok || name == "" {
			return nil, fmt.Errorf("--set: %q is not property=value", pair)
		}
		if _, twice := out[name]; twice {
			return nil, fmt.Errorf("--set: %q is given twice", name)
		}
		if !json.Valid([]byte(value)) {
			quoted, err := json.Marshal(value)
			if err != nil {
				return nil, fmt.Errorf("--set: %w", err)
			}
			value = string(quoted)
		}
		out[name] = json.RawMessage(value)
	}
	return out, nil
}

func newDeviceWriteCmd() *cobra.Command {
	o := &operator{}
	var sets []string
	var ttl time.Duration
	cmd := o.tenantCommand("write <id or key>",
		"Queue a write of properties for a device, which may be behind a gateway; prints the command's id and state",
		cobra.ExactArgs(1), func(ctx context.Context, args []string) error {
			values, err := propertyValues(sets)
			if err != nil {
				return err
			}
			if ttl <= 0 {
				return errors.New("--ttl must be positive")
			}
			c := o.store.Client(ctx)
			d, err := findDevice(ctx, c, args[0])
			if err != nil {
				return err
			}
			// Whoever creates a command checks what the thing model allows. A
			// product without one leaves that to the protocol adapter.
			p, err := c.Product.Get(ctx, d.ProductID)
			if err != nil {
				return fmt.Errorf("find the product: %w", err)
			}
			model, err := core.ParseThingModel(p.ThingModel)
			if err != nil {
				return err
			}
			if len(model.Properties) > 0 {
				if refused := device.CheckPropertyWrite(model, values); len(refused) > 0 {
					r := refused[0]
					if r.Reason == device.RefusedUnknown || r.Reason == device.RefusedReadOnly {
						return fmt.Errorf("--set: the thing model has no writable property %q", r.Property)
					}
					return fmt.Errorf("--set: the value of property %q is refused: %s", r.Property, r.Reason)
				}
			}
			id, err := downlink.Enqueue(ctx, o.store, d.ID, downlink.Command{
				Message: core.PropertySet{Values: values}, TTL: ttl, CreatedBy: "operator",
			})
			if err != nil {
				return err
			}
			stored, err := c.PendingCommand.Get(ctx, id)
			if err != nil {
				return fmt.Errorf("read the command: %w", err)
			}
			return o.print(id.String()+"\t"+string(stored.Status),
				map[string]any{"command_id": id, "status": stored.Status, "expires_at": stored.ExpiresAt.UTC()})
		})
	cmd.Flags().StringArrayVar(&sets, "set", nil, "property=value; repeat for more")
	cmd.Flags().DurationVar(&ttl, "ttl", 24*time.Hour, "how long the command may wait to be sent")
	mustSet(cmd, "set")
	return cmd
}
