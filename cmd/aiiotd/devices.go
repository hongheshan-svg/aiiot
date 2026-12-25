package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

func newDeviceCmd() *cobra.Command {
	return group("device", "Activate, register, change, reset, write, list and provision devices, make claim codes, and show their data", newDeviceConfirmCmd(),
		newDeviceAddCmd(), newDeviceSetCmd(), newDeviceListCmd(), newDeviceResetCmd(),
		newSerialKeyCmd(), newDeviceWriteCmd(), newDeviceDataCmd(), newDeviceClaimCodeCmd())
}

func newDeviceConfirmCmd() *cobra.Command {
	o := &operator{}
	return o.tenantCommand("confirm <code>", "Activate the device that shows this code, without an owner; prints its id",
		cobra.ExactArgs(1), func(ctx context.Context, args []string) error {
			// Confirming without a user needs no key-value store.
			d, err := device.New(o.store, nil, device.Options{Plugins: o.devicePlugins()}).Confirm(ctx, args[0], nil)
			if err != nil {
				return err
			}
			return o.print(d.ID.String(), map[string]any{"device_id": d.ID, "device_key": d.DeviceKey, "status": d.Status})
		})
}

type deviceRow struct {
	ID       string     `json:"device_id"`
	Product  string     `json:"product_key"`
	Key      string     `json:"device_key"`
	Status   string     `json:"status"`
	Online   bool       `json:"online"`
	LastSeen *time.Time `json:"last_seen_at"`
	Firmware string     `json:"firmware_version"`
	Serial   string     `json:"serial_number"`
	Name     string     `json:"name"`
	Group    *uuid.UUID `json:"group_id"`
	Parent   *uuid.UUID `json:"parent_id"`
	Address  string     `json:"address"`
	// Encrypted is whether the current connection is; null while offline.
	Encrypted *bool `json:"link_encrypted"`
}

// linkEncrypted is what is known about the connection of d: nothing while it is
// offline.
func linkEncrypted(d *ent.Device) *bool {
	if !d.Online {
		return nil
	}
	return &d.LinkEncrypted
}

// listPage is how many devices are read at a time.
const listPage = 500

func newDeviceListCmd() *cobra.Command {
	o := &operator{}
	return o.tenantCommand("list", "List devices: id, product key, device key, status, online, last seen, firmware, serial number, "+
		"and whether an online device's connection is encrypted",
		cobra.NoArgs, func(ctx context.Context, _ []string) error {
			rows := []deviceRow{}
			q := func() *ent.DeviceQuery {
				return o.store.Client(ctx).Device.Query().WithProduct().Order(ent.Asc(entdevice.FieldID)).Limit(listPage)
			}
			page, err := q().All(ctx)
			for err == nil && len(page) > 0 {
				for _, d := range page {
					rows = append(rows, deviceRow{
						ID: d.ID.String(), Product: d.Edges.Product.Key, Key: d.DeviceKey, Status: string(d.Status),
						Online: d.Online, LastSeen: d.LastSeenAt, Firmware: d.FirmwareVersion, Serial: d.SerialNumber,
						Name: d.Name, Group: d.GroupID, Parent: d.ParentID, Address: d.Address, Encrypted: linkEncrypted(d),
					})
				}
				page, err = q().Where(entdevice.IDGT(page[len(page)-1].ID)).All(ctx)
			}
			if err != nil {
				return fmt.Errorf("list devices: %w", err)
			}
			if o.json {
				return o.print("", rows)
			}
			for _, r := range rows {
				seen, online := "-", "offline"
				if r.LastSeen != nil {
					seen = r.LastSeen.UTC().Format(time.RFC3339)
				}
				if r.Online {
					online = "online"
				}
				link := "-"
				switch {
				case r.Encrypted == nil:
				case *r.Encrypted:
					link = "encrypted"
				default:
					link = "unencrypted"
				}
				// A reported value may be empty: a dash keeps the columns.
				_, err := fmt.Fprintf(o.out, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
					r.ID, r.Product, r.Key, r.Status, online, seen, dash(r.Firmware), dash(r.Serial), link)
				if err != nil {
					return err
				}
			}
			return nil
		})
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// findDevice finds a device by its id or, where only one product has it, by its
// device key.
func findDevice(ctx context.Context, c *ent.Client, ref string) (*ent.Device, error) {
	if id, err := uuid.Parse(ref); err == nil {
		d, err := c.Device.Query().Where(entdevice.ID(id)).Only(ctx)
		if err == nil || !ent.IsNotFound(err) {
			return d, err
		}
	}
	found, err := c.Device.Query().Where(entdevice.DeviceKey(ref)).Limit(2).All(ctx)
	switch {
	case err != nil:
		return nil, fmt.Errorf("find the device: %w", err)
	case len(found) == 0:
		return nil, fmt.Errorf("there is no device %q", ref)
	case len(found) > 1:
		return nil, fmt.Errorf("several products have a device %q: use its id", ref)
	}
	return found[0], nil
}

func deviceJSON(d *ent.Device) map[string]any {
	return map[string]any{
		"device_id": d.ID, "device_key": d.DeviceKey, "status": d.Status, "name": d.Name,
		"group_id": d.GroupID, "parent_id": d.ParentID, "address": d.Address, "link_encrypted": linkEncrypted(d),
	}
}

func newDeviceAddCmd() *cobra.Command {
	o := &operator{}
	in := device.Registration{}
	var product, groupID, parent string
	var config protocolConfig
	cmd := o.tenantCommand("add", "Register a device of a preregistered product; prints its id", cobra.NoArgs,
		func(ctx context.Context, _ []string) error {
			var err error
			if in.ProtocolConfig, err = config.read(); err != nil {
				return err
			}
			if in.GroupID, err = parseID("group", groupID); err != nil {
				return err
			}
			c := o.store.Client(ctx)
			p, err := c.Product.Query().Where(entproduct.Key(product)).Only(ctx)
			if ent.IsNotFound(err) {
				return fmt.Errorf("there is no product %q", product)
			}
			if err != nil {
				return fmt.Errorf("find the product: %w", err)
			}
			in.ProductID = p.ID
			if parent != "" {
				gateway, err := findDevice(ctx, c, parent)
				if err != nil {
					return fmt.Errorf("--parent: %w", err)
				}
				in.ParentID = &gateway.ID
			}
			// Registering needs no key-value store.
			d, err := device.New(o.store, nil, device.Options{Plugins: o.devicePlugins()}).Register(ctx, in)
			if err != nil {
				return err
			}
			return o.print(d.ID.String(), deviceJSON(d))
		})
	f := cmd.Flags()
	f.StringVar(&product, "product", "", "product key")
	f.StringVar(&in.Key, "key", "", "device key, unique within the product")
	f.StringVar(&in.SerialNumber, "serial", "", "serial number")
	f.StringVar(&in.Name, "name", "", "name of the device")
	f.StringVar(&groupID, "group", "", "id of its group")
	f.StringVar(&parent, "parent", "", "id or device key of the gateway it sits behind")
	f.StringVar(&in.Address, "address", "", "its address on that gateway")
	config.flags(cmd)
	mustSet(cmd, "product", "key")
	return cmd
}

func newDeviceSetCmd() *cobra.Command {
	o := &operator{}
	var groupID, name string
	var config protocolConfig
	var cmd *cobra.Command
	cmd = o.tenantCommand("set <id or key>", "Change a device's group, name or protocol configuration", cobra.ExactArgs(1),
		func(ctx context.Context, args []string) error {
			protocolJSON, err := config.read()
			if err != nil {
				return err
			}
			id, err := parseID("group", groupID)
			if err != nil {
				return err
			}
			c := o.store.Client(ctx)
			current, err := findDevice(ctx, c, args[0])
			if err != nil {
				return err
			}
			u := c.Device.UpdateOne(current)
			if cmd.Flags().Changed("group") {
				if id == nil {
					u.ClearGroupID()
				} else {
					u.SetGroupID(*id)
				}
			}
			if cmd.Flags().Changed("name") {
				u.SetName(name)
			}
			if protocolJSON != nil {
				p, err := c.Product.Get(ctx, current.ProductID)
				if err != nil {
					return fmt.Errorf("find the product: %w", err)
				}
				if err := o.checkDeviceConfig(p, protocolJSON); err != nil {
					return err
				}
				u.SetProtocolConfig(protocolJSON)
			}
			d, err := u.Save(ctx)
			if err != nil {
				return friendly("change the device", err)
			}
			return o.print(d.ID.String(), deviceJSON(d))
		})
	cmd.Flags().StringVar(&groupID, "group", "", `id of its group; "" takes it out`)
	cmd.Flags().StringVar(&name, "name", "", "name of the device")
	config.flags(cmd)
	return cmd
}

// newSerialKeyCmd is the factory tool. Its output is a secret: it goes to
// standard output only and must never be logged.
func newSerialKeyCmd() *cobra.Command {
	o := &operator{}
	var product, serial string
	cmd := o.command("serial-key", "Print the secret key to burn into the device with a serial number", cobra.NoArgs, false,
		func(ctx context.Context, _ []string) error {
			all := tenancy.Bypass(ctx, tenancy.Background)
			ok, err := o.store.Client(all).Product.Query().Where(entproduct.Key(product)).Exist(all)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("there is no product %q", product)
			}
			if !device.ValidSerial(serial) {
				return errors.New("--serial: 1 to 32 printable ASCII characters")
			}
			master, err := o.cfg.Security.MasterKeyBytes()
			if err != nil {
				return err
			}
			key, err := device.SerialKey(master, product, serial)
			if err != nil {
				return err
			}
			encoded := hex.EncodeToString(key)
			return o.print(encoded, map[string]any{"product_key": product, "serial_number": serial, "key": encoded})
		})
	cmd.Flags().StringVar(&product, "product", "", "product key")
	cmd.Flags().StringVar(&serial, "serial", "", "serial number")
	mustSet(cmd, "product", "serial")
	return cmd
}
