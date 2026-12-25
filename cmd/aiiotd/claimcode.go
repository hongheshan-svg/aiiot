package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/iam"
)

// newDeviceClaimCodeCmd makes and withdraws claim codes. A code is a secret:
// it goes to standard output only and must never be logged.
func newDeviceClaimCodeCmd() *cobra.Command {
	o := &operator{}
	var expires time.Duration
	var revoke bool
	cmd := o.tenantCommand("claim-code <id or key>...",
		"Make claim codes, with which app users bind devices that were registered beforehand; prints each device's id, key and code once",
		cobra.RangeArgs(1, device.MaxClaimBatch), func(ctx context.Context, args []string) error {
			ids := make([]uuid.UUID, len(args))
			for i, ref := range args {
				d, err := findDevice(ctx, o.store.Client(ctx), ref)
				if err != nil {
					return err
				}
				ids[i] = d.ID
			}
			// Claim codes need no key-value store.
			registry := device.New(o.store, nil, device.Options{})
			if revoke {
				var lines []string
				result := []map[string]any{}
				for _, id := range ids {
					had, err := registry.RevokeClaimCode(ctx, id, iam.System)
					if err != nil {
						return err
					}
					state := "no unused code"
					if had {
						state = "revoked"
					}
					lines = append(lines, id.String()+"\t"+state)
					result = append(result, map[string]any{"device_id": id, "revoked": had})
				}
				return o.print(strings.Join(lines, "\n"), result)
			}
			codes, err := registry.NewClaimCodes(ctx, ids, expires, iam.System)
			if refused, ok := errors.AsType[*device.ClaimError](err); ok {
				return fmt.Errorf("no code was made: %w", refused)
			}
			if err != nil {
				return err
			}
			var lines []string
			result := []map[string]any{}
			for _, c := range codes {
				lines = append(lines, fmt.Sprintf("%s\t%s\t%s", c.DeviceID, c.DeviceKey, c.Code))
				result = append(result, map[string]any{"device_id": c.DeviceID, "device_key": c.DeviceKey,
					"code": c.Code, "expires_at": c.ExpiresAt})
			}
			return o.print(strings.Join(lines, "\n"), result)
		})
	cmd.Flags().DurationVar(&expires, "expires", 0, "how long the codes last, such as 720h; 0 until used or revoked")
	cmd.Flags().BoolVar(&revoke, "revoke", false, "withdraw the unused codes instead")
	return cmd
}
