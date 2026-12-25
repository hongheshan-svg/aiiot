package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

func newDeviceCmd() *cobra.Command {
	return group("device", "Activate, list and provision devices", newDeviceConfirmCmd(), newDeviceListCmd(), newSerialKeyCmd())
}

func newDeviceConfirmCmd() *cobra.Command {
	o := &operator{}
	return o.tenantCommand("confirm <code>", "Activate the device that shows this code, without an owner; prints its id",
		cobra.ExactArgs(1), func(ctx context.Context, args []string) error {
			// Confirming without a user needs no key-value store.
			d, err := device.New(o.store, nil, device.Options{}).Confirm(ctx, args[0], nil)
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
}

// listPage is how many devices are read at a time.
const listPage = 500

func newDeviceListCmd() *cobra.Command {
	o := &operator{}
	return o.tenantCommand("list", "List devices: id, product key, device key, status, online, last seen, firmware, serial number",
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
				// A reported value may be empty: a dash keeps the columns.
				_, err := fmt.Fprintf(o.out, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
					r.ID, r.Product, r.Key, r.Status, online, seen, dash(r.Firmware), dash(r.Serial))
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
