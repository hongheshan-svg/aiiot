// Package devicecontrol is how a user sees and controls what a device does,
// through its thing model: the shadow, writable properties and services. Every
// value is checked against the model before anything is sent, and everything
// sent to a device goes through the downlink.
//
// Every method needs a context bound to the tenant, and a device with its
// product loaded that the caller has checked the user may control.
package devicecontrol

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/deviceshadow"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/schema"
)

const (
	// propertyTTL is how long a property change waits for an offline device.
	propertyTTL = 30 * 24 * time.Hour
	// DefaultCallTimeout is how long a service call waits for its answer.
	DefaultCallTimeout = 10 * time.Second
	shadowAttempts     = 10
	// outcomeWait is how long SetProperties waits for a connected device to take
	// the values and report them. The caller gets its answer after it anyway.
	outcomeWait = 2 * time.Second
	outcomePoll = 100 * time.Millisecond
)

// Errors that callers may test with errors.Is.
var (
	ErrDisabled        = errors.New("devicecontrol: the device is disabled")
	ErrServiceNotFound = errors.New("devicecontrol: the device has no such service")
	ErrOffline         = errors.New("devicecontrol: the device is offline")
	ErrTimeout         = errors.New("devicecontrol: the device did not answer in time")
	ErrBusy            = errors.New("devicecontrol: the device has too many calls in progress")
)

// Failed is a call that the device, or the platform on its behalf, refused or
// could not carry out.
type Failed struct {
	// Code is the one the refusal gave, cleaned; it may be empty.
	Code string
}

func (f *Failed) Error() string { return "devicecontrol: the call failed: " + f.Code }

// Control is safe for concurrent use.
type Control struct {
	store   *store.Store
	devices *device.Registry
	client  *downlink.Client
	log     *slog.Logger
	timeout time.Duration
}

// New returns a Control. A zero timeout is DefaultCallTimeout.
func New(s *store.Store, devices *device.Registry, b bus.Bus, log *slog.Logger, timeout time.Duration) *Control {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	if timeout <= 0 {
		timeout = DefaultCallTimeout
	}
	return &Control{store: s, devices: devices, client: downlink.NewClient(b, downlink.WithStore(s)), log: log, timeout: timeout}
}

// Model is the thing model of a device's product.
func Model(d *ent.Device) (core.ThingModel, error) {
	if d.Edges.Product == nil {
		return core.ThingModel{}, errors.New("devicecontrol: the product is not loaded")
	}
	return core.ParseThingModel(d.Edges.Product.ThingModel)
}

// Properties are the properties of a device that its users see: those of its
// product, without the ones backed by a tool that the device is known not to
// have.
func (c *Control) Properties(ctx context.Context, d *ent.Device) ([]core.Property, error) {
	offer, err := device.Describe(ctx, c.store, d)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(offer.Model.Properties), func(p core.Property) bool { return !offer.Backs(p) }), nil
}

// Services are the services of a device that its users have: those of its
// product and those the device reported, without the hidden ones.
func (c *Control) Services(ctx context.Context, d *ent.Device) ([]core.ServiceSpec, error) {
	model, err := device.Model(ctx, c.store, d)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(model.Services), func(s core.ServiceSpec) bool { return s.Hidden }), nil
}

// Shadow is the property values of a device.
type Shadow struct {
	Reported, Desired map[string]json.RawMessage
	// Failed says, by property, why the last change was given up.
	Failed    map[string]downlink.Failure
	Version   int64
	UpdatedAt time.Time
}

// Shadow reads the values of a device. A desired value that the device reports
// is left out: it has been confirmed.
func (c *Control) Shadow(ctx context.Context, d *ent.Device) (Shadow, error) {
	row, err := c.store.Client(ctx).DeviceShadow.Query().Where(deviceshadow.DeviceID(d.ID)).Only(ctx)
	if ent.IsNotFound(err) {
		return Shadow{Reported: map[string]json.RawMessage{}, Desired: map[string]json.RawMessage{},
			Failed: map[string]downlink.Failure{}, UpdatedAt: d.CreatedAt}, nil
	}
	if err != nil {
		return Shadow{}, fmt.Errorf("devicecontrol: read the shadow: %w", err)
	}
	return c.view(ctx, row)
}

func (c *Control) view(ctx context.Context, row *ent.DeviceShadow) (Shadow, error) {
	s := Shadow{Reported: map[string]json.RawMessage{}, Desired: map[string]json.RawMessage{},
		Version: row.Version, UpdatedAt: row.UpdatedAt}
	maps.Copy(s.Reported, row.Reported)
	for id, v := range row.Desired {
		if confirmed, ok := row.Reported[id]; !ok || !device.SameValue(confirmed, v) {
			s.Desired[id] = v
		}
	}
	failed, err := downlink.Failures(ctx, c.store, row)
	if err != nil {
		return Shadow{}, fmt.Errorf("devicecontrol: %w", err)
	}
	s.Failed = failed
	return s, nil
}

// SetProperties stores new desired values and has them sent to the device, now
// or when it connects. Every refused value is an *iam.Invalid in the error, and
// then nothing is stored. If the device is connected, SetProperties waits a
// moment for the outcome: a value that the device has taken is then a reported
// one in the Shadow, and one that could not be set is not desired any more. An
// outcome that comes later shows in Control.Shadow. device.ErrNotBound means that the user has stopped
// being bound to the device meanwhile.
func (c *Control) SetProperties(ctx context.Context, userID uuid.UUID, d *ent.Device, values map[string]json.RawMessage) (Shadow, error) {
	if d.Status == entdevice.StatusDisabled {
		return Shadow{}, ErrDisabled
	}
	model, err := Model(d)
	if err != nil {
		return Shadow{}, err
	}
	values, refused := device.CheckPropertyWrite(model, values)
	if len(refused) > 0 {
		errs := make([]error, len(refused))
		for i, r := range refused {
			errs[i] = &iam.Invalid{Field: r.Property, Reason: r.Reason}
		}
		return Shadow{}, errors.Join(errs...)
	}
	// The shadow and the command are written together, one writer of a device
	// at a time, so that they agree.
	var shadow Shadow
	var command uuid.UUID
	for attempt := 0; ; attempt++ {
		err = c.devices.WhileBound(ctx, userID, d.ID, false, func(ctx context.Context) error {
			var err error
			if shadow, err = c.desire(ctx, d.ID, values); err != nil {
				return err
			}
			command, err = c.queue(ctx, userID, d.ID, values)
			return err
		})
		// Telemetry may have created the shadow in between, which ends the
		// transaction.
		if !store.IsDuplicate(err) || attempt == shadowAttempts {
			break
		}
	}
	if err != nil {
		return Shadow{}, err
	}
	// If the session cannot be told, the command waits for the next connection.
	if c.client.NotifyPending(ctx, d.ID) != nil {
		return shadow, nil
	}
	return c.outcome(ctx, d, command, values, shadow), nil
}

// outcome waits for the end of a command that a session has been told of, and
// for the device to report values if it has taken them, and returns the shadow
// then. After outcomeWait, or if anything fails, it returns the latest it has.
func (c *Control) outcome(ctx context.Context, d *ent.Device, command uuid.UUID, values map[string]json.RawMessage, latest Shadow) Shadow {
	ctx, cancel := context.WithTimeout(ctx, outcomeWait)
	defer cancel()
	tick := time.NewTicker(outcomePoll)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return latest
		case <-tick.C:
		}
		cmd, err := c.store.Client(ctx).PendingCommand.Get(ctx, command)
		if err != nil {
			return latest
		}
		if cmd.Status == pendingcommand.StatusPending || cmd.Status == pendingcommand.StatusDelivered {
			continue
		}
		now, err := c.Shadow(ctx, d)
		if err != nil {
			return latest
		}
		latest = now
		waiting := func(id string) bool { _, ok := latest.Desired[id]; return ok }
		if cmd.Status != pendingcommand.StatusSucceeded || !slices.ContainsFunc(slices.Collect(maps.Keys(values)), waiting) {
			return latest
		}
	}
}

// desire merges values into the desired part of the shadow, taking turns with
// telemetry on its version. It runs inside a transaction.
func (c *Control) desire(ctx context.Context, deviceID uuid.UUID, values map[string]json.RawMessage) (Shadow, error) {
	db := c.store.Client(ctx)
	for range shadowAttempts {
		row, err := db.DeviceShadow.Query().Where(deviceshadow.DeviceID(deviceID)).Only(ctx)
		if ent.IsNotFound(err) {
			row, err = db.DeviceShadow.Create().SetDeviceID(deviceID).SetDesired(values).SetVersion(1).Save(ctx)
			if err != nil {
				return Shadow{}, fmt.Errorf("devicecontrol: create the shadow: %w", err)
			}
			return c.view(ctx, row)
		}
		if err != nil {
			return Shadow{}, fmt.Errorf("devicecontrol: read the shadow: %w", err)
		}
		current, err := c.view(ctx, row)
		if err != nil {
			return Shadow{}, err
		}
		desired := current.Desired
		maps.Copy(desired, values)
		// Writing a property again forgets why it failed before.
		failed := map[string]schema.FailedChange{}
		maps.Copy(failed, row.Failed)
		maps.DeleteFunc(failed, func(id string, _ schema.FailedChange) bool { _, ok := values[id]; return ok })
		n, err := db.DeviceShadow.Update().Where(deviceshadow.ID(row.ID), deviceshadow.Version(row.Version)).
			SetDesired(desired).SetFailed(failed).SetVersion(row.Version + 1).Save(ctx)
		if err != nil {
			return Shadow{}, fmt.Errorf("devicecontrol: write the shadow: %w", err)
		}
		if n == 0 {
			continue
		}
		if row, err = db.DeviceShadow.Get(ctx, row.ID); err != nil {
			return Shadow{}, fmt.Errorf("devicecontrol: read the shadow: %w", err)
		}
		return c.view(ctx, row)
	}
	return Shadow{}, errors.New("devicecontrol: the shadow keeps changing")
}

// queue stores the command that takes values to a device, inside the
// transaction of SetProperties. Property changes that still wait are folded into
// it, newest value first, so that they do not pile up.
func (c *Control) queue(ctx context.Context, userID, deviceID uuid.UUID, values map[string]json.RawMessage) (uuid.UUID, error) {
	db := c.store.Client(ctx)
	waiting, err := db.PendingCommand.Query().Where(pendingcommand.DeviceID(deviceID),
		pendingcommand.KindEQ(pendingcommand.KindPropertySet), pendingcommand.StatusEQ(pendingcommand.StatusPending),
		pendingcommand.ExpiresAtGT(time.Now())).Order(pendingcommand.ByID()).All(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("devicecontrol: read waiting commands: %w", err)
	}
	merged := map[string]json.RawMessage{}
	for _, cmd := range waiting {
		n, err := db.PendingCommand.Update().
			Where(pendingcommand.ID(cmd.ID), pendingcommand.StatusEQ(pendingcommand.StatusPending)).
			SetStatus(pendingcommand.StatusCancelled).SetFinishedAt(time.Now()).Save(ctx)
		if err != nil {
			return uuid.Nil, fmt.Errorf("devicecontrol: replace a waiting command: %w", err)
		}
		var old map[string]json.RawMessage
		// One that a session has just claimed is on its way.
		if n == 1 && json.Unmarshal(cmd.Arguments, &old) == nil {
			maps.Copy(merged, old)
		}
	}
	maps.Copy(merged, values)
	id, err := downlink.Enqueue(ctx, c.store, deviceID, downlink.Command{
		Message: core.PropertySet{Values: merged}, TTL: propertyTTL, CreatedBy: device.AppActor + userID.String(),
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("devicecontrol: queue: %w", err)
	}
	return id, nil
}

// Invoke calls a service of a device and returns its result. A hidden service is
// ErrServiceNotFound, as one that does not exist. Arguments that the
// service's input schema refuses are *iam.Invalid errors.
func (c *Control) Invoke(ctx context.Context, d *ent.Device, service string, arguments json.RawMessage) (json.RawMessage, error) {
	model, err := device.Model(ctx, c.store, d)
	if err != nil {
		return nil, err
	}
	spec, ok := model.Service(service)
	if !ok || spec.Hidden {
		return nil, ErrServiceNotFound
	}
	if err := device.CheckServiceArguments(spec, arguments); err != nil {
		if e, ok := errors.AsType[*device.ArgumentError](err); ok {
			if e.SchemaUnusable {
				c.log.Warn("cannot read the input schema of a service", "service", spec.ID, "error", e.Err)
			}
			return nil, &iam.Invalid{Field: e.Field, Reason: e.Reason}
		}
		return nil, err
	}
	if d.Status == entdevice.StatusDisabled {
		return nil, ErrDisabled
	}
	call, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	reply, err := c.client.Call(call, d.ID, core.ServiceCall{Service: service, Arguments: arguments})
	switch {
	case errors.Is(err, downlink.ErrOffline):
		return nil, ErrOffline
	case errors.Is(err, downlink.ErrTimeout):
		return nil, ErrTimeout
	case errors.Is(err, downlink.ErrBusy):
		return nil, ErrBusy
	case errors.Is(err, core.ErrUnsupported):
		return nil, &Failed{Code: core.CodeUnsupported}
	case errors.Is(err, core.ErrLinkNotEncrypted):
		return nil, &Failed{Code: core.CodeLinkNotEncrypted}
	case err != nil:
		return nil, fmt.Errorf("devicecontrol: call: %w", err)
	case reply.Error != nil:
		return nil, &Failed{Code: cleanCode(reply.Error.Code)}
	}
	return result(spec, reply.Result), nil
}

// result is what the device answered: any JSON value, null for none. The text
// that an MCP tool returns is parsed when it is JSON itself.
func result(spec core.ServiceSpec, raw json.RawMessage) json.RawMessage {
	if !json.Valid(raw) {
		return json.RawMessage("null")
	}
	var text string
	if spec.Source == core.SourceMCP && json.Unmarshal(raw, &text) == nil && json.Valid([]byte(text)) {
		return json.RawMessage(text)
	}
	return raw
}

// cleanCode keeps what a code looks like of the one a device sent.
func cleanCode(s string) string {
	out := make([]byte, 0, 64)
	for i := 0; i < len(s) && len(out) < cap(out); i++ {
		switch b := s[i]; {
		case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9', b == '_', b == '.', b == '-':
			out = append(out, b)
		}
	}
	return string(out)
}

// Disconnect tells the session of a device that has been unbound to end. The
// device row already says that the connection is not current. It is told even
// when ctx has been cancelled.
func (c *Control) Disconnect(ctx context.Context, deviceID uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	if err := c.client.Disconnect(ctx, deviceID); err != nil {
		c.log.Warn("cannot tell the session of an unbound device", "error", err)
	}
}
