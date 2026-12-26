package appapi

// The phones that alarms are pushed to, and what their users want. See
// docs/push.md; the sending is in internal/push.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/push"
)

type phoneRequest struct {
	Platform *string `json:"platform"`
	Channel  *string `json:"channel"`
	Token    *string `json:"token"`
	Locale   *string `json:"locale"`
	Timezone *string `json:"timezone"`
}

func (b *phoneRequest) Validate(f *rest.Fields) {
	f.Required("platform", b.Platform)
	f.Required("channel", b.Channel)
	f.Required("token", b.Token)
	f.Required("locale", b.Locale)
	f.Required("timezone", b.Timezone)
}

// phoneBody is a phone without its token, which is never returned.
type phoneBody struct {
	InstallationID string    `json:"installation_id"`
	Platform       string    `json:"platform"`
	Channel        string    `json:"channel"`
	Locale         string    `json:"locale"`
	Timezone       string    `json:"timezone"`
	LastSeenAt     time.Time `json:"last_seen_at"`
}

type quietBody struct {
	Enabled bool   `json:"enabled"`
	Start   string `json:"start"`
	End     string `json:"end"`
}

type preferencesBody struct {
	Enabled        bool        `json:"enabled"`
	MinSeverity    string      `json:"min_severity"`
	QuietHours     quietBody   `json:"quiet_hours"`
	Timezone       *string     `json:"timezone"`
	MutedDeviceIDs []uuid.UUID `json:"muted_device_ids"`
}

type preferencesUpdate struct {
	Enabled     *bool   `json:"enabled"`
	MinSeverity *string `json:"min_severity"`
	QuietHours  *struct {
		Enabled *bool   `json:"enabled"`
		Start   *string `json:"start"`
		End     *string `json:"end"`
	} `json:"quiet_hours"`
	Timezone *string `json:"timezone"`
}

// The values are checked where they are stored.
func (*preferencesUpdate) Validate(*rest.Fields) {}

// pushError words what internal/push refuses.
func pushError(err error) error {
	var bad push.Invalid
	switch {
	case errors.As(err, &bad):
		fields := make([]rest.FieldError, len(bad))
		for i, f := range bad {
			fields[i] = rest.FieldError{Field: f, Code: iam.InvalidFormat}
		}
		return rest.Refused(fields...)
	// The account went while the request was on its way.
	case errors.Is(err, iam.ErrTokenInvalid):
		return iam.ErrTokenInvalid
	}
	return err
}

func (d *Deps) preferences(ctx context.Context, userID uuid.UUID, p push.Preferences) (preferencesBody, error) {
	out := preferencesBody{Enabled: p.Enabled, MinSeverity: p.MinSeverity,
		QuietHours: quietBody{p.QuietEnabled, p.QuietStart, p.QuietEnd}, Timezone: nullable(p.Timezone)}
	reach, err := d.svc.devices.Reach(ctx, userID)
	if err != nil {
		return out, err
	}
	since := map[uuid.UUID]time.Time{}
	for _, a := range reach {
		since[a.Device.ID] = a.Since
	}
	out.MutedDeviceIDs, err = d.svc.push.Muted(ctx, userID, since)
	return out, err
}

// mute silences a device of the caller, or lets it be heard again.
func (d *Deps) mute(c *UserCall, mute bool) (rest.Response, error) {
	a, err := d.access(c)
	if err != nil {
		return rest.Response{}, err
	}
	err = d.svc.devices.WhileBound(c.Context(), c.User.ID, a.Device.ID, false, func(ctx context.Context) error {
		return d.svc.push.Mute(ctx, c.User.ID, a.Device.ID, mute)
	})
	if errors.Is(err, device.ErrNotBound) {
		return rest.Response{}, rest.E(http.StatusNotFound, "device.not_found")
	}
	if err != nil {
		return rest.Response{}, pushError(err)
	}
	return rest.NoContent()
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.User(http.MethodPut, "/me/push/phones/{installation_id}", func(c *UserCall) (rest.Response, error) {
			var in phoneRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			p, err := d.svc.push.Register(c.Context(), c.User.ID, c.Session, push.Phone{
				InstallationID: c.Param("installation_id"), Platform: *in.Platform, Channel: *in.Channel,
				Token: *in.Token, Locale: *in.Locale, Timezone: *in.Timezone})
			if err != nil {
				return rest.Response{}, pushError(err)
			}
			return rest.OK(phoneBody{InstallationID: p.InstallationID, Platform: p.Platform, Channel: p.Channel,
				Locale: p.Locale, Timezone: p.Timezone, LastSeenAt: p.LastSeenAt})
		})

		rt.User(http.MethodDelete, "/me/push/phones/{installation_id}", func(c *UserCall) (rest.Response, error) {
			id := c.Param("installation_id")
			if !push.InstallationID(id) {
				return rest.Response{}, rest.Field("installation_id", iam.InvalidFormat)
			}
			if err := d.svc.push.Remove(c.Context(), c.User.ID, id); err != nil {
				return rest.Response{}, err
			}
			return rest.NoContent()
		})

		rt.User(http.MethodGet, "/me/push/preferences", func(c *UserCall) (rest.Response, error) {
			p, err := d.svc.push.Preferences(c.Context(), c.User.ID)
			if err != nil {
				return rest.Response{}, err
			}
			out, err := d.preferences(c.Context(), c.User.ID, p)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.User(http.MethodPatch, "/me/push/preferences", func(c *UserCall) (rest.Response, error) {
			var in preferencesUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.EmptyObject() {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			change := push.Change{Enabled: in.Enabled, MinSeverity: in.MinSeverity, Timezone: in.Timezone}
			if q := in.QuietHours; q != nil {
				change.QuietEnabled, change.QuietStart, change.QuietEnd = q.Enabled, q.Start, q.End
			}
			p, err := d.svc.push.SetPreferences(c.Context(), c.User.ID, change)
			if err != nil {
				return rest.Response{}, pushError(err)
			}
			out, err := d.preferences(c.Context(), c.User.ID, p)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.User(http.MethodPut, "/devices/{device_id}/push-mute", func(c *UserCall) (rest.Response, error) {
			return d.mute(c, true)
		})
		rt.User(http.MethodDelete, "/devices/{device_id}/push-mute", func(c *UserCall) (rest.Response, error) {
			return d.mute(c, false)
		})
	})
}
