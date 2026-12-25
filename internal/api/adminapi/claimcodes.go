package adminapi

// Claim codes, with which app users bind devices that were entered beforehand.
// A code is in the answer that makes it and nowhere else: these operations
// keep no answer for an Idempotency-Key, and repeating one makes a new code
// that replaces the one before.

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/iam"
)

type claimRequest struct {
	ExpiresIn *int `json:"expires_in_seconds"`
}

func (b *claimRequest) Validate(f *rest.Fields) {
	if b.ExpiresIn != nil && (*b.ExpiresIn < 60 || *b.ExpiresIn > int(device.MaxClaimTTL/time.Second)) {
		f.Add("expires_in_seconds", outOfRange)
	}
}

func (b *claimRequest) ttl() time.Duration {
	if b.ExpiresIn == nil {
		return 0
	}
	return time.Duration(*b.ExpiresIn) * time.Second
}

type claimBatch struct {
	claimRequest
	DeviceIDs []string `json:"device_ids"`

	devices []uuid.UUID
}

func (b *claimBatch) Validate(f *rest.Fields) {
	b.claimRequest.Validate(f)
	switch {
	case len(b.DeviceIDs) == 0:
		f.Add("device_ids", iam.Required)
	case len(b.DeviceIDs) > device.MaxClaimBatch:
		f.Add("device_ids", iam.TooLong)
	default:
		for i, s := range b.DeviceIDs {
			id, err := uuid.Parse(s)
			if err != nil || id == uuid.Nil {
				f.Add(fmt.Sprintf("device_ids.%d", i), iam.InvalidFormat)
			}
			b.devices = append(b.devices, id)
		}
	}
}

type claimCodeBody struct {
	DeviceID  uuid.UUID  `json:"device_id"`
	DeviceKey string     `json:"device_key"`
	Code      string     `json:"code"`
	ExpiresAt *time.Time `json:"expires_at"`
}

type claimCodeList struct {
	Items []claimCodeBody `json:"items"`
}

// claimRegistry is a registry on the clock of the API, which a code expires by.
func claimRegistry(d *Deps) *device.Registry {
	return device.New(d.Infra.Store, nil, device.Options{Now: d.Now})
}

func newClaims(c *Call, d *Deps, devices []uuid.UUID, ttl time.Duration) (claimCodeList, error) {
	out := claimCodeList{Items: []claimCodeBody{}}
	made, err := claimRegistry(d).NewClaimCodes(c.Context(), devices, ttl, c.Actor())
	for _, m := range made {
		out.Items = append(out.Items, claimCodeBody{m.DeviceID, m.DeviceKey, m.Code, utc(m.ExpiresAt)})
	}
	return out, err
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodPost, "/devices/{device_id}/claim-code", iam.DeviceManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("device_id", deviceNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in claimRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			out, err := newClaims(c, d, []uuid.UUID{id}, in.ttl())
			switch {
			case errors.Is(err, device.ErrUnknownDevice):
				err = rest.E(http.StatusNotFound, deviceNotFound)
			case errors.Is(err, device.ErrBehindGateway):
				err = rest.E(http.StatusConflict, "device.behind_gateway")
			case errors.Is(err, device.ErrAlreadyBound):
				err = rest.E(http.StatusConflict, "device.already_bound")
			}
			if err != nil {
				return rest.Response{}, refuse(err)
			}
			return rest.Created(out.Items[0])
		})

		rt.Tenant(http.MethodPost, "/claim-codes", iam.DeviceManage, func(c *Call) (rest.Response, error) {
			var in claimBatch
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			out, err := newClaims(c, d, in.devices, in.ttl())
			if refused, ok := errors.AsType[*device.ClaimError](err); ok {
				// All or none: the answer names the first device that cannot.
				for i, id := range in.devices {
					if id != refused.DeviceID {
						continue
					}
					code := iam.NotAllowed
					if errors.Is(refused.Err, device.ErrUnknownDevice) {
						code = unknownValue
					}
					return rest.Response{}, rest.Refused(rest.FieldError{Field: fmt.Sprintf("device_ids.%d", i),
						Code: code, Detail: clip(refused.Err.Error())})
				}
			}
			if err != nil {
				return rest.Response{}, refuse(err)
			}
			return rest.Created(out)
		})

		rt.Tenant(http.MethodDelete, "/devices/{device_id}/claim-code", iam.DeviceManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("device_id", deviceNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			_, err = claimRegistry(d).RevokeClaimCode(c.Context(), id, c.Actor())
			if errors.Is(err, device.ErrUnknownDevice) {
				err = rest.E(http.StatusNotFound, deviceNotFound)
			}
			if err != nil {
				return rest.Response{}, refuse(err)
			}
			return rest.NoContent()
		})
	})
}
