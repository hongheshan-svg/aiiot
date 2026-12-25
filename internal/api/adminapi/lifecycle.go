package adminapi

// Ending a device's use: returning it to "never activated", and removing it.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/iam"
)

// seriesTimeout bounds removing the time series of a deleted device.
const seriesTimeout = time.Minute

type confirmation struct {
	// Confirm is the key of the device, typed again.
	Confirm *string `json:"confirm"`
}

func (b *confirmation) Validate(f *rest.Fields) {
	if b.Confirm != nil {
		f.Length("confirm", *b.Confirm, 0, 128)
	}
}

type removedBody struct {
	Bindings      int `json:"bindings"`
	Conversations int `json:"conversations"`
	Messages      int `json:"messages"`
	Recordings    int `json:"recordings"`
	Commands      int `json:"commands"`
}

// endUse serves reset and delete, which are confirmed and answered alike. then
// runs after the change has been committed.
func endUse(c *Call, d *Deps, do func(context.Context, uuid.UUID, iam.Actor, bool) (device.ResetResult, error),
	then func(context.Context, uuid.UUID)) (rest.Response, error) {
	id, err := c.PathID("device_id", deviceNotFound)
	if err != nil {
		return rest.Response{}, err
	}
	var in confirmation
	if err := c.Decode(&in); err != nil {
		return rest.Response{}, err
	}
	// What has been asked for is finished even if the client goes away: what
	// follows the commit must happen.
	c.Bind(context.WithoutCancel(c.Context()))
	return c.Idempotent(c.Account.ID.String()+"/"+id.String(), func() (rest.Response, error) {
		row, err := findDevice(c.Context(), d, id)
		if err != nil {
			return rest.Response{}, err
		}
		typed := value(in.Confirm)
		if typed != "" && typed != row.DeviceKey {
			return rest.Response{}, rest.Field("confirm", iam.NotAllowed)
		}
		out, err := do(c.Context(), id, c.Actor(), typed != "")
		if errors.Is(err, device.ErrBound) {
			return rest.Response{}, rest.E(http.StatusConflict, "device.bound")
		}
		if err != nil {
			return rest.Response{}, refuse(err)
		}
		// An open session ends now, not at its next renewal of presence.
		if err := d.Downlink.Disconnect(c.Context(), id); err != nil {
			d.Infra.Log.Warn("could not tell a session to end", "device", id.String(), "error", err)
		}
		blobtrash.Bin{Store: d.Infra.Store, Blob: d.Infra.Blob, Log: d.Infra.Log}.Empty(c.Context(), out.Discarded...)
		if then != nil {
			then(c.Context(), id)
		}
		return rest.OK(removedBody{Bindings: out.Bindings, Conversations: out.Conversations, Messages: out.Messages,
			Recordings: out.Recordings, Commands: out.Commands})
	})
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodPost, "/devices/{device_id}/reset", iam.DeviceReset, func(c *Call) (rest.Response, error) {
			return endUse(c, d, registry(d).Reset, nil)
		})

		rt.Tenant(http.MethodPost, "/devices/{device_id}/delete", iam.DeviceDelete, func(c *Call) (rest.Response, error) {
			return endUse(c, d, registry(d).Delete, func(ctx context.Context, id uuid.UUID) {
				ctx, cancel := context.WithTimeout(ctx, seriesTimeout)
				defer cancel()
				// The time series are not in the database, so nothing else
				// removes them.
				if _, err := d.TSDB.DeleteDevice(ctx, id); err != nil {
					d.Infra.Log.Error("the time series of a deleted device were not all removed", "device", id.String(), "error", err)
				}
			})
		})
	})
}
