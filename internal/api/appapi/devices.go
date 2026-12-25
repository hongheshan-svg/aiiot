package appapi

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/devicecontrol"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
)

// Limits of activation attempts from one address; those of one user are the
// device registry's.
const (
	bindsPerAddress = 30
	bindWindow      = 10 * time.Minute
	maxDeviceName   = 32
	voiceCapability = "voice"
	lockOff         = "off"
)

type productSummary struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	Category     string    `json:"category"`
	Capabilities []string  `json:"capabilities"`
}

type agentSummary struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	AvatarURL *string   `json:"avatar_url"`
}

type deviceBody struct {
	ID              uuid.UUID      `json:"id"`
	Name            string         `json:"name"`
	Status          string         `json:"status"`
	Online          bool           `json:"online"`
	LastSeenAt      *time.Time     `json:"last_seen_at"`
	BindingRole     string         `json:"binding_role"`
	Product         productSummary `json:"product"`
	Agent           *agentSummary  `json:"agent"`
	VoiceLock       string         `json:"voice_lock"`
	DeviceKey       *string        `json:"device_key"`
	SerialNumber    *string        `json:"serial_number"`
	FirmwareVersion *string        `json:"firmware_version"`
	BoardType       *string        `json:"board_type"`
	ActivatedAt     *time.Time     `json:"activated_at"`
	CreatedAt       time.Time      `json:"created_at"`
}

type propertyOption struct {
	Value string `json:"value"`
	Name  string `json:"name"`
}

type thingProperty struct {
	ID      string           `json:"id"`
	Name    string           `json:"name"`
	Type    string           `json:"type"`
	Access  string           `json:"access"`
	Min     jsontext.Value   `json:"min,omitzero"`
	Max     jsontext.Value   `json:"max,omitzero"`
	Step    jsontext.Value   `json:"step,omitzero"`
	Unit    *string          `json:"unit"`
	Options []propertyOption `json:"options,omitzero"`
}

type deviceDetail struct {
	deviceBody
	Properties []thingProperty `json:"properties"`
}

type shadowBody struct {
	Reported  map[string]jsontext.Value `json:"reported"`
	Desired   map[string]jsontext.Value `json:"desired"`
	Failed    map[string]failedChange   `json:"failed,omitempty"`
	Version   int64                     `json:"version"`
	UpdatedAt time.Time                 `json:"updated_at"`
}

type failedChange struct {
	Code string    `json:"code"`
	At   time.Time `json:"at"`
}

type thingService struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description *string        `json:"description"`
	InputSchema jsontext.Value `json:"input_schema"`
}

type bindRequest struct {
	ActivationCode *string `json:"activation_code"`
	Name           *string `json:"name"`
}

func (in *bindRequest) Validate(f *rest.Fields) {
	if f.Required("activation_code", in.ActivationCode) {
		c := *in.ActivationCode
		if len(c) != 6 || strings.Trim(c, "0123456789") != "" {
			f.Add("activation_code", iam.InvalidFormat)
		}
	}
	checkDeviceName(f, in.Name)
}

// checkDeviceName trims a name in place and checks it.
func checkDeviceName(f *rest.Fields, name *string) {
	if name == nil {
		return
	}
	*name = strings.TrimSpace(*name)
	f.Length("name", *name, 1, maxDeviceName)
	if strings.ContainsFunc(*name, unicode.IsControl) {
		f.Add("name", iam.InvalidFormat)
	}
}

type deviceUpdate struct {
	Name      *string `json:"name"`
	AgentID   *string `json:"agent_id"`
	VoiceLock *string `json:"voice_lock"`
}

func (in *deviceUpdate) Validate(f *rest.Fields) {
	checkDeviceName(f, in.Name)
	if in.AgentID != nil {
		if _, err := uuid.Parse(*in.AgentID); err != nil {
			f.Add("agent_id", iam.InvalidFormat)
		}
	}
	if in.VoiceLock != nil && !slices.Contains([]string{lockOff, "soft", "strict"}, *in.VoiceLock) {
		f.Add("voice_lock", iam.NotAllowed)
	}
}

// propertyValues is the body of setDeviceProperties: any members.
type propertyValues map[string]jsontext.Value

func (propertyValues) Validate(*rest.Fields) {}

type invokeRequest struct {
	Arguments jsontext.Value `json:"arguments"`
}

func (in *invokeRequest) Validate(f *rest.Fields) {
	switch {
	case len(in.Arguments) == 0 || in.Arguments.Kind() == 'n':
		f.Add("arguments", iam.Required)
	case in.Arguments.Kind() != '{':
		f.Add("arguments", iam.InvalidFormat)
	}
}

type invokeResult struct {
	Result jsontext.Value `json:"result"`
}

// binding is the caller's binding to the device in the path, else 404.
func (d *Deps) binding(c *UserCall) (*ent.DeviceBinding, error) {
	id, err := c.PathID("device_id", "device.not_found")
	if err != nil {
		return nil, err
	}
	b, err := d.svc.devices.Binding(c.Context(), c.User.ID, id)
	return b, rest.Visible(err, "device.not_found")
}

func requireOwner(b *ent.DeviceBinding) error {
	if b.Role != devicebinding.RoleOwner {
		return rest.E(http.StatusForbidden, "device.owner_required")
	}
	return nil
}

// deviceViews renders devices with their characters, loaded in one go.
func (d *Deps) deviceViews(ctx context.Context, bindings []*ent.DeviceBinding) ([]deviceBody, error) {
	devices := make([]*ent.Device, len(bindings))
	for i, b := range bindings {
		devices[i] = b.Edges.Device
	}
	agents, err := d.svc.characters.OfDevices(ctx, devices)
	if err != nil {
		return nil, err
	}
	out := make([]deviceBody, len(bindings))
	for i, b := range bindings {
		dev := b.Edges.Device
		p := dev.Edges.Product
		name := dev.Name
		if name == "" {
			name = p.Name
		}
		capabilities := p.Capabilities
		if capabilities == nil {
			capabilities = []string{}
		}
		view := deviceBody{
			ID: dev.ID, Name: name, Status: string(dev.Status), Online: dev.Online, LastSeenAt: utc(dev.LastSeenAt),
			BindingRole: string(b.Role),
			Product:     productSummary{ID: p.ID, Name: p.Name, Category: p.Category, Capabilities: capabilities},
			VoiceLock:   lockOff, DeviceKey: nullable(dev.DeviceKey), SerialNumber: nullable(dev.SerialNumber),
			FirmwareVersion: nullable(dev.FirmwareVersion), BoardType: nullable(dev.BoardType),
			ActivatedAt: utc(dev.ActivatedAt), CreatedAt: dev.CreatedAt.UTC(),
		}
		if a := agents[dev.ID]; a != nil {
			avatar, err := d.address(ctx, a.AvatarURL)
			if err != nil {
				return nil, err
			}
			view.Agent = &agentSummary{ID: a.ID, Name: a.Name, AvatarURL: avatar}
		}
		out[i] = view
	}
	return out, nil
}

func (d *Deps) deviceView(ctx context.Context, b *ent.DeviceBinding) (deviceBody, error) {
	views, err := d.deviceViews(ctx, []*ent.DeviceBinding{b})
	if err != nil {
		return deviceBody{}, err
	}
	return views[0], nil
}

func number(n json.Number) jsontext.Value {
	if v := jsontext.Value(n); v.IsValid() && v.Kind() == '0' {
		return v
	}
	return nil
}

func properties(list []core.Property) []thingProperty {
	out := []thingProperty{}
	for _, p := range list {
		view := thingProperty{ID: p.ID, Name: p.Name, Type: string(p.Type), Access: string(p.Access),
			Min: number(p.Min), Max: number(p.Max), Step: number(p.Step), Unit: nullable(p.Unit)}
		if view.Name == "" {
			view.Name = p.ID
		}
		for _, o := range p.Options {
			name := o.Name
			if name == "" {
				name = o.Value
			}
			view.Options = append(view.Options, propertyOption{Value: o.Value, Name: name})
		}
		out = append(out, view)
	}
	return out
}

func shadowView(s devicecontrol.Shadow) shadowBody {
	values := func(in map[string]json.RawMessage) map[string]jsontext.Value {
		out := make(map[string]jsontext.Value, len(in))
		for k, v := range in {
			out[k] = jsontext.Value(v)
		}
		return out
	}
	failed := map[string]failedChange{}
	for id, f := range s.Failed {
		failed[id] = failedChange{Code: f.Code, At: f.At}
	}
	return shadowBody{Reported: values(s.Reported), Desired: values(s.Desired), Failed: failed, Version: s.Version,
		UpdatedAt: s.UpdatedAt.UTC()}
}

// bindError is what a refused activation code is to the app.
func bindError(err error) error {
	switch {
	case errors.Is(err, device.ErrCodeNotFound):
		return rest.E(http.StatusNotFound, "device.activation_code_invalid")
	case errors.Is(err, device.ErrCodeExpired):
		return rest.E(http.StatusGone, "device.activation_code_expired")
	case errors.Is(err, device.ErrAlreadyBound):
		return rest.E(http.StatusConflict, "device.already_bound")
	case errors.Is(err, device.ErrDisabled):
		return rest.E(http.StatusConflict, "device.disabled")
	case errors.Is(err, device.ErrProofRequired):
		return rest.E(http.StatusConflict, "device.proof_required")
	case errors.Is(err, device.ErrTooManyAttempts):
		e := rest.E(http.StatusTooManyRequests, "request.rate_limited")
		e.RetryAfter = bindWindow
		return e
	}
	return err
}

// controlError is what a failed change or call of a device is to the app.
func controlError(err error) error {
	switch {
	case errors.Is(err, device.ErrNotBound):
		return rest.E(http.StatusNotFound, "device.not_found")
	case errors.Is(err, devicecontrol.ErrDisabled):
		return rest.E(http.StatusConflict, "device.disabled")
	case errors.Is(err, devicecontrol.ErrServiceNotFound):
		return rest.E(http.StatusNotFound, "device.service_not_found")
	case errors.Is(err, devicecontrol.ErrOffline):
		return rest.E(http.StatusConflict, "device.offline")
	case errors.Is(err, devicecontrol.ErrTimeout):
		return rest.E(http.StatusGatewayTimeout, "device.timeout")
	case errors.Is(err, devicecontrol.ErrBusy):
		e := rest.E(http.StatusTooManyRequests, "request.rate_limited")
		e.RetryAfter = time.Second
		return e
	}
	// A refusal of the device, or of the platform on its behalf, keeps its code.
	if f, ok := errors.AsType[*devicecontrol.Failed](err); ok {
		e := rest.E(http.StatusBadGateway, "device.service_failed")
		e.Detail = f.Code
		return e
	}
	return err
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.User(http.MethodGet, "/devices", func(c *UserCall) (rest.Response, error) {
			p, err := c.Page("devices", c.User.ID.String())
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := d.svc.devices.Bindings(c.Context(), c.User.ID, p.After, p.Fetch())
			if err != nil {
				return rest.Response{}, err
			}
			views, err := d.deviceViews(c.Context(), rows)
			if err != nil {
				return rest.Response{}, err
			}
			byID := make(map[uuid.UUID]deviceBody, len(rows))
			for i, row := range rows {
				byID[row.ID] = views[i]
			}
			id := func(b *ent.DeviceBinding) uuid.UUID { return b.ID }
			out, err := rest.Paginate(p, rows, id, func(b *ent.DeviceBinding) deviceBody { return byID[b.ID] })
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.User(http.MethodPost, "/devices/bind", func(c *UserCall) (rest.Response, error) {
			var in bindRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.User.ID.String(), func() (rest.Response, error) {
				if addr := c.ClientAddr(); addr.IsValid() {
					if err := d.IAM.Limit(c.Context(), "bind", addr.String(), bindsPerAddress, bindWindow); err != nil {
						return rest.Response{}, err
					}
				}
				var name string
				if in.Name != nil {
					name = *in.Name
				}
				dev, err := d.svc.devices.Bind(c.Context(), *in.ActivationCode, c.User.ID, name)
				if err != nil {
					return rest.Response{}, bindError(err)
				}
				b, err := d.svc.devices.Binding(c.Context(), c.User.ID, dev.ID)
				if err != nil {
					return rest.Response{}, err
				}
				view, err := d.deviceView(c.Context(), b)
				if err != nil {
					return rest.Response{}, err
				}
				return rest.Created(view)
			})
		})

		detail := func(c *UserCall, b *ent.DeviceBinding) (rest.Response, error) {
			view, err := d.deviceView(c.Context(), b)
			if err != nil {
				return rest.Response{}, err
			}
			list, err := d.svc.control.Properties(c.Context(), b.Edges.Device)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(deviceDetail{deviceBody: view, Properties: properties(list)})
		}

		rt.User(http.MethodGet, "/devices/{device_id}", func(c *UserCall) (rest.Response, error) {
			b, err := d.binding(c)
			if err != nil {
				return rest.Response{}, err
			}
			return detail(c, b)
		})

		rt.User(http.MethodPatch, "/devices/{device_id}", func(c *UserCall) (rest.Response, error) {
			b, err := d.binding(c)
			if err != nil {
				return rest.Response{}, err
			}
			var in deviceUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.EmptyObject() {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			if err := requireOwner(b); err != nil {
				return rest.Response{}, err
			}
			dev := b.Edges.Device
			// Everything is checked before anything is changed. Turning the
			// voice lock off needs nothing: it is never on yet.
			if in.VoiceLock != nil && *in.VoiceLock != lockOff {
				if !d.enabled(c.Brand, featureVoiceprint) {
					return rest.Response{}, iam.ErrFeatureDisabled
				}
				return rest.Response{}, rest.E(http.StatusConflict, "device.voice_lock_requires_voiceprint")
			}
			if in.AgentID != nil && !slices.Contains(dev.Edges.Product.Capabilities, voiceCapability) {
				return rest.Response{}, rest.Field("agent_id", iam.NotAllowed)
			}
			// Both or neither, and only while the caller still owns the device.
			err = d.svc.devices.WhileBound(c.Context(), c.User.ID, dev.ID, true, func(ctx context.Context) error {
				if in.AgentID != nil {
					id := uuid.MustParse(*in.AgentID) // checked by Validate
					if err := d.svc.characters.Assign(ctx, c.User.ID, dev.ID, id); err != nil {
						return rest.Visible(err, "agent.not_found")
					}
				}
				if in.Name != nil {
					return d.svc.devices.Rename(ctx, dev.ID, *in.Name)
				}
				return nil
			})
			if err != nil {
				return rest.Response{}, controlError(err)
			}
			if b, err = d.svc.devices.Binding(c.Context(), c.User.ID, dev.ID); err != nil {
				return rest.Response{}, rest.Visible(err, "device.not_found")
			}
			return detail(c, b)
		})

		rt.User(http.MethodDelete, "/devices/{device_id}/binding", func(c *UserCall) (rest.Response, error) {
			id, err := c.PathID("device_id", "device.not_found")
			if err != nil {
				return rest.Response{}, err
			}
			done, err := d.svc.devices.Unbind(c.Context(), c.User.ID, id)
			if err != nil {
				return rest.Response{}, rest.Visible(err, "device.not_found")
			}
			if done.Reset {
				d.svc.control.Disconnect(c.Context(), id)
			}
			d.svc.trash.Empty(c.Context(), done.Discarded...)
			return rest.NoContent()
		})

		rt.User(http.MethodGet, "/devices/{device_id}/shadow", func(c *UserCall) (rest.Response, error) {
			b, err := d.binding(c)
			if err != nil {
				return rest.Response{}, err
			}
			shadow, err := d.svc.control.Shadow(c.Context(), b.Edges.Device)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(shadowView(shadow))
		})

		rt.User(http.MethodPut, "/devices/{device_id}/properties", func(c *UserCall) (rest.Response, error) {
			b, err := d.binding(c)
			if err != nil {
				return rest.Response{}, err
			}
			in := propertyValues{}
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if len(in) == 0 {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			values := make(map[string]json.RawMessage, len(in))
			for k, v := range in {
				values[k] = json.RawMessage(v)
			}
			shadow, err := d.svc.control.SetProperties(c.Context(), c.User.ID, b.Edges.Device, values)
			if err != nil {
				return rest.Response{}, controlError(err)
			}
			return rest.OK(shadowView(shadow))
		})

		rt.User(http.MethodGet, "/devices/{device_id}/services", func(c *UserCall) (rest.Response, error) {
			b, err := d.binding(c)
			if err != nil {
				return rest.Response{}, err
			}
			p, err := c.Page("device-services", c.User.ID.String(), b.DeviceID.String())
			if err != nil {
				return rest.Response{}, err
			}
			services, err := d.svc.control.Services(c.Context(), b.Edges.Device)
			if err != nil {
				return rest.Response{}, err
			}
			// The services come in a fixed order; a cursor holds the
			// position, counted from one.
			from := 0
			for i := range 4 {
				from = from<<8 | int(p.After[12+i])
			}
			from = max(0, min(from, len(services)))
			rows := make([]int, 0, p.Fetch())
			for i := from; i < len(services) && len(rows) < p.Fetch(); i++ {
				rows = append(rows, i)
			}
			position := func(i int) (id uuid.UUID) {
				n := i + 1
				id[12], id[13], id[14], id[15] = byte(n>>24), byte(n>>16), byte(n>>8), byte(n)
				return id
			}
			out, err := rest.Paginate(p, rows, position, func(i int) thingService {
				s := services[i]
				name := s.Name
				if name == "" {
					name = s.ID
				}
				return thingService{ID: s.ID, Name: name, Description: nullable(s.Description),
					InputSchema: jsontext.Value(devicecontrol.InputSchema(s))}
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.User(http.MethodPost, "/devices/{device_id}/services/{service_id}/invoke", func(c *UserCall) (rest.Response, error) {
			b, err := d.binding(c)
			if err != nil {
				return rest.Response{}, err
			}
			var in invokeRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			service := c.Param("service_id")
			// The key is per device and service, not only per operation.
			return c.Idempotent(c.User.ID.String()+"/"+b.DeviceID.String()+"/"+service, func() (rest.Response, error) {
				result, err := d.svc.control.Invoke(c.Context(), b.Edges.Device, service, json.RawMessage(in.Arguments))
				if err != nil {
					return rest.Response{}, controlError(err)
				}
				return rest.OK(invokeResult{Result: jsontext.Value(result)})
			})
		})
	})
}
