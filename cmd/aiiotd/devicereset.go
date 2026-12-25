package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/iam"
)

func newDeviceResetCmd() *cobra.Command {
	o := &operator{}
	var yes bool
	cmd := o.tenantCommand("reset <id or key>",
		"Forget a device's activation, so that an erased or re-flashed one can be activated again; deletes its bindings and data",
		cobra.ExactArgs(1), func(ctx context.Context, args []string) error {
			d, err := findDevice(ctx, o.store.Client(ctx), args[0])
			if err != nil {
				return err
			}
			// Resetting needs no key-value store.
			out, err := device.New(o.store, nil, device.Options{}).Reset(ctx, d.ID, iam.System, yes)
			counts := fmt.Sprintf("bindings %d, conversations %d, messages %d, recordings %d, waiting commands %d",
				out.Bindings, out.Conversations, out.Messages, out.Recordings, out.Commands)
			if errors.Is(err, device.ErrBound) {
				return fmt.Errorf("the device is bound to a user; resetting it deletes: %s. "+
					"Its character, state and latest values go too. Pass --yes to do it", counts)
			}
			if err != nil {
				return err
			}
			// The recordings are in the trash, which the running server empties.
			return o.print(d.ID.String()+" reset: deleted "+counts, map[string]any{
				"device_id": d.ID, "bindings": out.Bindings, "conversations": out.Conversations,
				"messages": out.Messages, "recordings": out.Recordings, "commands": out.Commands,
			})
		})
	cmd.Flags().BoolVar(&yes, "yes", false, "reset a device that is bound, deleting its owner's data")
	return cmd
}
