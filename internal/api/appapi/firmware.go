package appapi

// The firmware of a device, as its users see it. What a device is offered is
// decided in package firmware.

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"maps"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/catalog"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otarecord"
)

const firmwareUnavailable = "firmware.unavailable"

type firmwareRelease struct {
	Version      string  `json:"version"`
	Size         int64   `json:"size"`
	ReleaseNotes *string `json:"release_notes"`
	Force        bool    `json:"force"`
}

type deviceFirmware struct {
	CurrentVersion *string          `json:"current_version"`
	Available      *firmwareRelease `json:"available"`
	UpgradeStatus  *string          `json:"upgrade_status"`
	// UpgradeReason is why the upgrade waits; null when nothing is in its way.
	UpgradeReason *string `json:"upgrade_reason"`
}

// releaseNotes picks the notes in the first language the reader prefers, then
// in the brand's, then in any.
func releaseNotes(notes map[string]string, preferred []string) *string {
	for _, tag := range slices.Concat(preferred, []string{"en"}, slices.Sorted(maps.Keys(notes))) {
		if text := notes[tag]; text != "" {
			return &text
		}
	}
	return nil
}

func (d *Deps) firmwareOf(c *UserCall, deviceID uuid.UUID) (deviceFirmware, error) {
	out := deviceFirmware{}
	if d.Firmware == nil {
		return out, rest.E(http.StatusConflict, firmwareUnavailable)
	}
	state, err := d.Firmware.State(c.Context(), deviceID)
	if err != nil {
		return out, firmwareError(err)
	}
	if state.Current != "" {
		out.CurrentVersion = &state.Current
	}
	if f := state.Available; f != nil {
		preferred := append(catalog.Preferences(c.Header("Accept-Language")), c.Brand.DefaultLocale)
		out.Available = &firmwareRelease{Version: f.Version, Size: f.Size,
			ReleaseNotes: releaseNotes(f.ReleaseNotes, preferred), Force: state.Automatic}
	}
	if r := state.Record; r != nil {
		out.UpgradeStatus = upgradeStatus(r)
		if r.Error == firmware.Insecure && r.Status == otarecord.StatusPending {
			reason := firmware.Insecure
			out.UpgradeReason = &reason
		}
	}
	return out, nil
}

func upgradeStatus(r *ent.OTARecord) *string {
	var s string
	switch r.Status {
	case otarecord.StatusPending:
		s = "pending"
	case otarecord.StatusOffered, otarecord.StatusDownloading:
		s = "downloading"
	case otarecord.StatusSucceeded:
		s = "succeeded"
	case otarecord.StatusFailed:
		s = "failed"
	default:
		return nil
	}
	return &s
}

func firmwareError(err error) error {
	switch {
	case errors.Is(err, firmware.ErrNothing):
		return rest.E(http.StatusConflict, "firmware.nothing_to_upgrade")
	case errors.Is(err, firmware.ErrInProgress):
		return rest.E(http.StatusConflict, "firmware.upgrade_in_progress")
	case errors.Is(err, firmware.ErrDisabled):
		return rest.E(http.StatusConflict, "device.disabled")
	case errors.Is(err, firmware.ErrUnsupported), errors.Is(err, firmware.ErrBehindGateway):
		return rest.E(http.StatusConflict, firmwareUnavailable)
	case errors.Is(err, firmware.ErrUnknownDevice):
		return rest.E(http.StatusNotFound, "device.not_found")
	}
	return err
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.User(http.MethodGet, "/devices/{device_id}/firmware", func(c *UserCall) (rest.Response, error) {
			a, err := d.access(c)
			if err != nil {
				return rest.Response{}, err
			}
			out, err := d.firmwareOf(c, a.Device.ID)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.User(http.MethodPost, "/devices/{device_id}/firmware/upgrade", func(c *UserCall) (rest.Response, error) {
			a, err := d.access(c)
			if err != nil {
				return rest.Response{}, err
			}
			if err := requireOwner(a); err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.User.ID.String()+"/"+a.Device.ID.String(), func() (rest.Response, error) {
				if d.Firmware == nil {
					return rest.Response{}, rest.E(http.StatusConflict, firmwareUnavailable)
				}
				err := d.svc.devices.WhileBound(c.Context(), c.User.ID, a.Device.ID, true, func(ctx context.Context) error {
					_, err := d.Firmware.Start(ctx, a.Device.ID, firmware.Request{Owner: true})
					return err
				})
				if err != nil {
					return rest.Response{}, controlError(firmwareError(err))
				}
				// An online device is told at once; another one asks when it
				// starts.
				if d.Downlink != nil {
					if err := d.Downlink.Send(c.Context(), a.Device.ID, core.FirmwareCheck{}); err != nil {
						d.Infra.Log.Debug("device not told of its upgrade", "device", a.Device.ID.String(), "error", err)
					}
				}
				out, err := d.firmwareOf(c, a.Device.ID)
				if err != nil {
					return rest.Response{}, err
				}
				return rest.Accepted(out)
			})
		})
	})
}
