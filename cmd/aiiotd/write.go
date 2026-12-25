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
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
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

// checkLink tells the operator at once what the runtime would answer: a write
// is refused over a connection that is not encrypted, unless the product of the
// connected device allows it. A device that is away is only warned about: how it
// will connect is not known.
func (o *operator) checkLink(ctx context.Context, c *ent.Client, d *ent.Device) error {
	if d.ParentID != nil {
		var err error
		if d, err = c.Device.Get(ctx, *d.ParentID); err != nil {
			return fmt.Errorf("find the gateway: %w", err)
		}
	}
	p, err := c.Product.Get(ctx, d.ProductID)
	if err != nil {
		return fmt.Errorf("find the product of the connected device: %w", err)
	}
	if p.AllowPlaintextControl || d.Online && d.LinkEncrypted {
		return nil
	}
	remedy := "Connect it with TLS, or, if a private network or a VPN protects the link, " +
		"run `aiiotd product set " + p.Key + " --allow-plaintext-control`."
	if d.Online {
		return fmt.Errorf("the connection of this device is not encrypted, so writing to it is refused (%s). %s",
			core.CodeLinkNotEncrypted, remedy)
	}
	_, err = fmt.Fprintf(o.errs, "note: the device is offline. If it connects without encryption, the write fails (%s). %s\n",
		core.CodeLinkNotEncrypted, remedy)
	return err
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
				checked, refused := device.CheckPropertyWrite(model, values)
				if len(refused) > 0 {
					r := refused[0]
					if r.Reason == device.RefusedUnknown || r.Reason == device.RefusedReadOnly {
						return fmt.Errorf("--set: the thing model has no writable property %q", r.Property)
					}
					return fmt.Errorf("--set: the value of property %q is refused: %s", r.Property, r.Reason)
				}
				values = checked
			}
			if err := o.checkLink(ctx, c, d); err != nil {
				return err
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
