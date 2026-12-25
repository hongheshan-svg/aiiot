package appapi

// Firmware upgrades are not built yet. The operations are answered all the
// same, after the checks that they will keep, so that an app can tell this
// from a route that does not exist.

import (
	"net/http"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
)

const firmwareUnavailable = "firmware.unavailable"

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.User(http.MethodGet, "/devices/{device_id}/firmware", func(c *UserCall) (rest.Response, error) {
			if _, err := d.access(c); err != nil {
				return rest.Response{}, err
			}
			return rest.Response{}, rest.E(http.StatusConflict, firmwareUnavailable)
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
				return rest.Response{}, rest.E(http.StatusConflict, firmwareUnavailable)
			})
		})
	})
}
