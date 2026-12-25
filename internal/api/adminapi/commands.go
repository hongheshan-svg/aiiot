package adminapi

// Commands for devices. Every command is stored before it is sent, is sent at
// most once by the session that serves the device (see package downlink), and
// is reported as it went.

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
)

// The outcomes of a command.
const (
	// outcomeQueued: not sent yet; it waits for the device until expires_at.
	outcomeQueued = "queued"
	// outcomeUnknown: sent, or possibly sent, and nobody can say whether the
	// device has carried it out. It is not sent again.
	outcomeUnknown = "unknown"
	outcomeApplied = "applied"
	// outcomeMismatch: written, and the value read back differs.
	outcomeMismatch  = "mismatch"
	outcomeRefused   = "refused"
	outcomeExpired   = "expired"
	outcomeCancelled = "cancelled"
)

const (
	defaultTTL  = 5 * 60
	maxTTL      = 7 * 24 * 60 * 60
	defaultWait = 10
	maxWait     = 10
)

type commandBody struct {
	ID       uuid.UUID `json:"id"`
	DeviceID uuid.UUID `json:"device_id"`
	// Kind is property_set or service.
	Kind      string         `json:"kind"`
	Service   string         `json:"service,omitempty"`
	Arguments jsontext.Value `json:"arguments"`
	Outcome   string         `json:"outcome"`
	// ErrorCode is what the device named its refusal, and Error what went wrong
	// in words, in English.
	ErrorCode  string         `json:"error_code,omitempty"`
	Error      string         `json:"error,omitempty"`
	Result     jsontext.Value `json:"result,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
	ExpiresAt  time.Time      `json:"expires_at"`
	SentAt     *time.Time     `json:"sent_at"`
	FinishedAt *time.Time     `json:"finished_at"`
	CreatedBy  string         `json:"created_by"`
}

// errorCodeRE is the form of the code that a device puts before its message.
var errorCodeRE = regexp.MustCompile(`^[a-z][a-z0-9_.]{0,63}$`)

// The errors that the session runtime records when it is the platform that
// could not get an answer; it has no codes for them.
const (
	uncertainText = "may or may not"
	platformText  = "the platform failed to run the command"
	cannotText    = "the device cannot take this command"
)

// outcome reads what became of a command. A refusal of the device is recorded as
// "code: message", with whatever code the device's adapter gave.
func outcome(cmd *ent.PendingCommand, now time.Time) (state, code, message string) {
	switch cmd.Status {
	case pendingcommand.StatusPending:
		if !cmd.ExpiresAt.After(now) {
			return outcomeExpired, "", ""
		}
		return outcomeQueued, "", ""
	case pendingcommand.StatusDelivered:
		return outcomeUnknown, "", ""
	case pendingcommand.StatusSucceeded:
		return outcomeApplied, "", cmd.Error
	case pendingcommand.StatusExpired:
		return outcomeExpired, "", ""
	case pendingcommand.StatusCancelled:
		return outcomeCancelled, "", ""
	}
	message = cmd.Error
	if strings.Contains(message, uncertainText) || message == platformText {
		if c, _, ok := strings.Cut(message, ": "); ok && errorCodeRE.MatchString(c) {
			code = c
		}
		return outcomeUnknown, code, message
	}
	if message == cannotText {
		return outcomeRefused, "unsupported", message
	}
	if c, _, ok := strings.Cut(message, ": "); ok && errorCodeRE.MatchString(c) {
		code = c
	}
	if code == "mismatch" {
		return outcomeMismatch, code, message
	}
	return outcomeRefused, code, message
}

func commandView(cmd *ent.PendingCommand) commandBody {
	out := commandBody{ID: cmd.ID, DeviceID: cmd.DeviceID, Kind: string(cmd.Kind), Service: cmd.Service,
		Arguments: deviceJSON(cmd.Arguments), Result: deviceJSON(cmd.Result),
		CreatedAt: cmd.CreatedAt.UTC(), ExpiresAt: cmd.ExpiresAt.UTC(), SentAt: utc(cmd.DeliveredAt),
		FinishedAt: utc(cmd.FinishedAt), CreatedBy: cmd.CreatedBy}
	out.Outcome, out.ErrorCode, out.Error = outcome(cmd, time.Now())
	if cmd.Kind == pendingcommand.KindService {
		out.Arguments = redacted(cmd.Arguments)
	}
	if len(out.Arguments) == 0 {
		out.Arguments = jsontext.Value(`{}`)
	}
	return out
}

// What an argument of a service call was is not shown: it may be a secret, and
// nothing says which. Only the session reads it, to send it.
const hidden = "[redacted]"

// argumentNames are the names of the arguments of a call, sorted.
func argumentNames(arguments []byte) []string {
	var m map[string]json.RawMessage
	if json.Unmarshal(arguments, &m) != nil {
		return []string{}
	}
	return append([]string{}, slices.Sorted(maps.Keys(m))...)
}

// redacted is the arguments of a call with every value hidden.
func redacted(arguments []byte) jsontext.Value {
	out := map[string]string{}
	for _, name := range argumentNames(arguments) {
		out[name] = hidden
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil
	}
	return b
}

type commandOptions struct {
	// TTL is how long the command may wait for its device, in seconds.
	TTL *int `json:"ttl_seconds"`
	// Wait is how long to wait for the outcome before answering, in seconds.
	Wait *int `json:"wait_seconds"`
}

func (o *commandOptions) check(f *rest.Fields) {
	if o.TTL != nil && (*o.TTL < 1 || *o.TTL > maxTTL) {
		f.Add("ttl_seconds", outOfRange)
	}
	if o.Wait != nil && (*o.Wait < 0 || *o.Wait > maxWait) {
		f.Add("wait_seconds", outOfRange)
	}
}

func (o *commandOptions) ttl() time.Duration {
	if o.TTL == nil {
		return defaultTTL * time.Second
	}
	return time.Duration(*o.TTL) * time.Second
}

func (o *commandOptions) wait() time.Duration {
	if o.Wait == nil {
		return defaultWait * time.Second
	}
	return time.Duration(*o.Wait) * time.Second
}

type propertyWrite struct {
	Values map[string]jsontext.Value `json:"values"`
	commandOptions
}

func (b *propertyWrite) Validate(f *rest.Fields) {
	if len(b.Values) == 0 {
		f.Add("values", iam.Required)
	}
	b.check(f)
}

type serviceInvocation struct {
	Arguments jsontext.Value `json:"arguments"`
	commandOptions
}

func (b *serviceInvocation) Validate(f *rest.Fields) {
	object(f, "arguments", b.Arguments)
	b.check(f)
}

// target is a device that a command is for.
type target struct {
	device *ent.Device
	// reachable: the connection that would carry the command is up.
	reachable bool
	model     core.ThingModel
}

func commandTarget(ctx context.Context, d *Deps, id uuid.UUID) (target, error) {
	dev, err := findDevice(ctx, d, id)
	if err != nil {
		return target{}, err
	}
	t := target{device: dev, reachable: dev.Online}
	disabled := dev.Status == entdevice.StatusDisabled
	if dev.ParentID != nil {
		gateway, err := d.Infra.Store.Client(ctx).Device.Query().Where(entdevice.ID(*dev.ParentID)).Only(ctx)
		if err != nil {
			return t, err
		}
		// A meter that does not answer is still written through its gateway.
		t.reachable, disabled = gateway.Online, disabled || gateway.Status == entdevice.StatusDisabled
	}
	if disabled {
		return t, rest.E(http.StatusConflict, "device.disabled")
	}
	t.model, err = modelOf(dev.Edges.Product)
	return t, err
}

// send audits and queues a command, and waits a while for what becomes of it.
func send(c *Call, d *Deps, t target, o *commandOptions, m core.Message, detail map[string]any) (rest.Response, error) {
	ctx := c.Context()
	// The entry comes first: a command that cannot be recorded is not sent. A
	// second one, tied to it by the attempt, then names the command or says that
	// there is none. Audit entries cannot be changed.
	action := "device.write"
	if _, ok := m.(core.ServiceCall); ok {
		action = "device.call"
	}
	attempt := uuid.NewString()
	detail["attempt"] = attempt
	if err := d.IAM.Audit(ctx, event(c, action, "device", t.device.ID, detail)); err != nil {
		return rest.Response{}, err
	}
	id, err := d.Downlink.Queue(ctx, t.device.ID, downlink.Command{Message: m, TTL: o.ttl(),
		CreatedBy: "admin:" + c.Account.Username})
	result := event(c, action+".queued", "device", t.device.ID, map[string]any{"attempt": attempt})
	if err != nil {
		result.Failed = true
	} else {
		result.Detail["command_id"] = id.String()
	}
	if aerr := d.IAM.Audit(ctx, result); aerr != nil {
		d.Infra.Log.Warn("could not record what became of a command", "command", id.String(), "error", aerr)
	}
	if err != nil {
		return rest.Response{}, err
	}
	// The command is stored from here on: what fails now must not make the
	// client send it again, so the answer says what is known.
	cmd, err := await(ctx, d, id, t.reachable, o.wait())
	if err != nil {
		d.Infra.Log.Warn("could not read a command that has been queued", "command", id.String(), "error", err)
		now := time.Now().UTC()
		return rest.OK(commandBody{ID: id, DeviceID: t.device.ID, Kind: kindOf(m), Arguments: jsontext.Value(`{}`),
			Outcome: outcomeUnknown, CreatedAt: now, ExpiresAt: now.Add(o.ttl())})
	}
	return rest.OK(commandView(cmd))
}

func kindOf(m core.Message) string {
	if _, ok := m.(core.ServiceCall); ok {
		return string(pendingcommand.KindService)
	}
	return string(pendingcommand.KindPropertySet)
}

// await reads a command until it is over, the wait is up, or, when its device
// cannot be reached, at once.
func await(ctx context.Context, d *Deps, id uuid.UUID, reachable bool, wait time.Duration) (*ent.PendingCommand, error) {
	ctx, cancel := context.WithTimeout(ctx, wait+5*time.Second)
	defer cancel()
	until := time.Now().Add(wait)
	for delay := 10 * time.Millisecond; ; delay = min(2*delay, 200*time.Millisecond) {
		cmd, err := d.Infra.Store.Client(ctx).PendingCommand.Query().Where(pendingcommand.ID(id)).Only(ctx)
		if err != nil {
			return nil, err
		}
		over := cmd.Status != pendingcommand.StatusPending && cmd.Status != pendingcommand.StatusDelivered
		if over || (!reachable && cmd.Status == pendingcommand.StatusPending) || !time.Now().Before(until) {
			return cmd, nil
		}
		time.Sleep(min(delay, time.Until(until)))
	}
}

// command serves an operation that sends one. The idempotency key is required:
// a repeated request must never act twice.
func command(c *Call, do func() (rest.Response, error), of ...string) (rest.Response, error) {
	if c.Header("Idempotency-Key") == "" {
		return rest.Response{}, rest.Field("Idempotency-Key", iam.Required)
	}
	// What has been asked for is finished and its answer kept even if the client
	// goes away, so that its retry finds it.
	c.Bind(context.WithoutCancel(c.Context()))
	return c.Idempotent(c.Account.ID.String()+"/"+strings.Join(of, "/"), do)
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodPost, "/devices/{device_id}/properties", iam.DeviceControl, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("device_id", deviceNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in propertyWrite
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return command(c, func() (rest.Response, error) {
				t, err := commandTarget(c.Context(), d, id)
				if err != nil {
					return rest.Response{}, err
				}
				values := map[string]json.RawMessage{}
				for k, v := range in.Values {
					values[k] = json.RawMessage(v)
				}
				var fields []rest.FieldError
				for _, r := range device.CheckPropertyWrite(t.model, values) {
					fields = append(fields, rest.FieldError{Field: "values." + r.Property, Code: r.Reason})
				}
				if len(fields) > 0 {
					return rest.Response{}, rest.Refused(fields...)
				}
				return send(c, d, t, &in.commandOptions, core.PropertySet{Values: values}, map[string]any{"values": values})
			}, id.String())
		})

		rt.Tenant(http.MethodPost, "/devices/{device_id}/services/{service_id}", iam.DeviceControl, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("device_id", deviceNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			service := c.PathValue("service_id")
			var in serviceInvocation
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return command(c, func() (rest.Response, error) {
				t, err := commandTarget(c.Context(), d, id)
				if err != nil {
					return rest.Response{}, err
				}
				spec, ok := t.model.Service(service)
				if !ok {
					return rest.Response{}, rest.E(http.StatusNotFound, serviceNotFound)
				}
				arguments := json.RawMessage(given(in.Arguments))
				if err := device.CheckServiceArguments(spec, arguments); err != nil {
					return rest.Response{}, rest.Refused(rest.FieldError{Field: "arguments", Code: iam.InvalidFormat, Detail: clip(err.Error())})
				}
				return send(c, d, t, &in.commandOptions, core.ServiceCall{Service: service, Arguments: arguments},
					map[string]any{"service": service, "arguments": argumentNames(arguments)})
			}, id.String(), service)
		})

		rt.Tenant(http.MethodGet, "/devices/{device_id}/commands", iam.DeviceRead, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("device_id", deviceNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var waiting *bool
			if err := parameters(func(f *rest.Fields) { waiting = queryBool(c, f, "waiting") }); err != nil {
				return rest.Response{}, err
			}
			page, err := c.Page("commands", id.String(), c.Query("waiting"))
			if err != nil {
				return rest.Response{}, err
			}
			if _, err := findDevice(c.Context(), d, id); err != nil {
				return rest.Response{}, err
			}
			q := d.Infra.Store.Client(c.Context()).PendingCommand.Query().Where(pendingcommand.DeviceID(id)).
				Order(ent.Desc(pendingcommand.FieldID)).Limit(page.Fetch())
			if page.After != uuid.Nil {
				q.Where(pendingcommand.IDLT(page.After))
			}
			if set(waiting) {
				// Waiting to be sent or for an answer.
				q.Where(pendingcommand.Or(
					pendingcommand.And(pendingcommand.StatusEQ(pendingcommand.StatusPending), pendingcommand.ExpiresAtGT(time.Now())),
					pendingcommand.StatusEQ(pendingcommand.StatusDelivered)))
			}
			rows, err := q.All(c.Context())
			if err != nil {
				return rest.Response{}, err
			}
			list, err := rest.Paginate(page, rows, func(r *ent.PendingCommand) uuid.UUID { return r.ID }, commandView)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})

		rt.Tenant(http.MethodDelete, "/devices/{device_id}/commands/{command_id}", iam.DeviceControl, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("device_id", deviceNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			commandID, err := c.PathID("command_id", commandNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			if _, err := findDevice(c.Context(), d, id); err != nil {
				return rest.Response{}, err
			}
			err = change(c, d, "device.command_cancel", "device", func(ctx context.Context) (uuid.UUID, map[string]any, error) {
				client := d.Infra.Store.Client(ctx)
				// Only what nobody has claimed can be taken back.
				n, err := client.PendingCommand.Update().Where(pendingcommand.ID(commandID), pendingcommand.DeviceID(id),
					pendingcommand.StatusEQ(pendingcommand.StatusPending)).
					SetStatus(pendingcommand.StatusCancelled).SetFinishedAt(time.Now().UTC()).Save(ctx)
				if err != nil || n == 1 {
					return id, map[string]any{"command_id": commandID.String()}, err
				}
				exists, err := client.PendingCommand.Query().
					Where(pendingcommand.ID(commandID), pendingcommand.DeviceID(id)).Exist(ctx)
				switch {
				case err != nil:
					return id, nil, err
				case !exists:
					return id, nil, rest.E(http.StatusNotFound, commandNotFound)
				}
				return id, nil, rest.E(http.StatusConflict, "command.not_cancellable")
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.NoContent()
		})
	})
}
