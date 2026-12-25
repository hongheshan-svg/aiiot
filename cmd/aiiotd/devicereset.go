package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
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
			// An open session is told to end, where this process can reach it.
			note, within := "", ""
			if !o.disconnect(ctx, d.ID) {
				within = o.cfg.Gateway.PresenceInterval.String()
				note = ". A session that is open ends at its next presence renewal, within " + within + " at the latest"
			}
			return o.print(d.ID.String()+" reset: deleted "+counts+note, map[string]any{
				"session_ends_within": within,
				"device_id":           d.ID, "bindings": out.Bindings, "conversations": out.Conversations,
				"messages": out.Messages, "recordings": out.Recordings, "commands": out.Commands,
			})
		})
	cmd.Flags().BoolVar(&yes, "yes", false, "reset a device that is bound, deleting its owner's data")
	return cmd
}

// disconnect ends a session of a device at once, which takes the server's
// message bus. The embedded one is inside the server's process.
func (o *operator) disconnect(ctx context.Context, device uuid.UUID) bool {
	if o.cfg.Bus.Driver != config.BusNATS {
		return false
	}
	err := func() (err error) {
		b, err := bus.Open(ctx, o.cfg.Bus, bus.Env{NodeID: o.cfg.Node.ID, DataDir: o.cfg.DataDir, Logger: o.log()})
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, b.Close()) }()
		return downlink.NewClient(b).Disconnect(ctx, device)
	}()
	if err != nil {
		o.log().Warn("could not tell the session to end", "error", err)
	}
	return err == nil
}
