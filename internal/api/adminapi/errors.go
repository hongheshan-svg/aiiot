package adminapi

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/product"
	"github.com/hongheshan-svg/aiiot/internal/telemetry"
	"github.com/hongheshan-svg/aiiot/internal/wakeword"
)

// The codes of what does not exist.
const (
	productNotFound  = "product.not_found"
	deviceNotFound   = "device.not_found"
	groupNotFound    = "group.not_found"
	alarmNotFound    = "alarm.not_found"
	ruleNotFound     = "alarm_rule.not_found"
	commandNotFound  = "command.not_found"
	serviceNotFound  = "device.service_not_found"
	categoryNotFound = "category.not_found"
	maxDetail        = 500
	outOfRange       = "out_of_range"
	unknownValue     = "unknown"
	maxSearch        = 100
)

var domainRefusals = []struct {
	err    error
	status int
	code   string
}{
	{product.ErrKeyTaken, http.StatusConflict, "product.key_taken"},
	{product.ErrUnknownCategory, http.StatusNotFound, categoryNotFound},
	{product.ErrCategoryTaken, http.StatusConflict, "category.key_taken"},
	{product.ErrCategoryInUse, http.StatusConflict, "category.in_use"},
	{product.ErrTooManyCategories, http.StatusConflict, "category.limit_reached"},
	{device.ErrDevicesBehind, http.StatusConflict, "device.has_devices_behind"},
	{device.ErrUnknownDevice, http.StatusNotFound, deviceNotFound},
	{device.ErrExists, http.StatusConflict, "device.already_exists"},
	{device.ErrNotPreregistered, http.StatusConflict, "product.not_preregistered"},
	{device.ErrNestedParent, http.StatusConflict, "device.nested_parent"},
	{device.ErrHasChildren, http.StatusConflict, "device.has_children"},
	{device.ErrAddressTaken, http.StatusConflict, "device.address_taken"},
	{device.ErrProtocolMismatch, http.StatusConflict, "device.protocol_mismatch"},
	{device.ErrNotBehindGateway, http.StatusConflict, "device.not_behind_gateway"},
	{device.ErrUnknownGroup, http.StatusNotFound, groupNotFound},
	{device.ErrGroupNotEmpty, http.StatusConflict, "group.not_empty"},
	{device.ErrGroupCycle, http.StatusConflict, "group.cycle"},
	{device.ErrGroupTooDeep, http.StatusConflict, "group.too_deep"},
	{firmware.ErrNotFound, http.StatusNotFound, firmwareNotFound},
	{firmware.ErrCampaignNotFound, http.StatusNotFound, campaignNotFound},
	{firmware.ErrExists, http.StatusConflict, "firmware.already_exists"},
	{firmware.ErrTooLarge, http.StatusRequestEntityTooLarge, firmwareTooLarge},
	{firmware.ErrState, http.StatusConflict, "firmware.wrong_status"},
	{firmware.ErrUnsupported, http.StatusConflict, "firmware.unsupported"},
	{firmware.ErrBehindGateway, http.StatusConflict, "firmware.behind_gateway"},
	{firmware.ErrDisabled, http.StatusConflict, "device.disabled"},
	{firmware.ErrUnknownDevice, http.StatusNotFound, deviceNotFound},
	{firmware.ErrNothing, http.StatusConflict, "firmware.nothing_to_upgrade"},
	{firmware.ErrInProgress, http.StatusConflict, "firmware.upgrade_in_progress"},
	{firmware.ErrNotNewer, http.StatusConflict, "firmware.not_newer"},
	{firmware.ErrMismatch, http.StatusConflict, "firmware.wrong_device"},
	{wakeword.ErrNoProduct, http.StatusNotFound, productNotFound},
	{wakeword.ErrNoVoice, http.StatusConflict, "wake_word.unsupported"},
	{wakeword.ErrNoWord, http.StatusNotFound, "wake_word.not_found"},
	{wakeword.ErrWordExists, http.StatusConflict, "wake_word.exists"},
	{wakeword.ErrNoModel, http.StatusNotFound, "wake_model.not_found"},
	{wakeword.ErrModelExists, http.StatusConflict, "wake_model.exists"},
	{wakeword.ErrState, http.StatusConflict, "wake_model.wrong_state"},
	{wakeword.ErrNoFile, http.StatusConflict, "wake_model.no_file"},
	{wakeword.ErrInUse, http.StatusConflict, "wake_model.in_use"},
	{wakeword.ErrNoSample, http.StatusNotFound, "wake_recording.not_found"},
}

// refuse turns a refusal of a domain package into what the client is told.
// Other errors are returned unchanged.
func refuse(err error) error {
	if err == nil {
		return nil
	}
	if e, ok := errors.AsType[*product.Invalid](err); ok {
		return rest.Refused(rest.FieldError{Field: e.Field, Code: e.Reason, Detail: clip(e.Error())})
	}
	if e, ok := errors.AsType[*telemetry.RuleError](err); ok {
		return rest.Refused(rest.FieldError{Field: e.Field, Code: e.Reason, Detail: clip(e.Error())})
	}
	if e, ok := errors.AsType[*firmware.Invalid](err); ok {
		return rest.Refused(rest.FieldError{Field: e.Field, Code: e.Reason, Detail: clip(e.Error())})
	}
	switch {
	// References in a body to what is not there.
	case errors.Is(err, device.ErrNoProduct):
		return rest.Field("product_id", iam.NotAllowed)
	case errors.Is(err, device.ErrNoGroup):
		return rest.Field("group_id", iam.NotAllowed)
	case errors.Is(err, device.ErrNoParent):
		return rest.Field("parent_id", iam.NotAllowed)
	case errors.Is(err, wakeword.ErrNotSelectable):
		return rest.Field("model_id", iam.NotAllowed)
	// What the adapter of the product refuses.
	case errors.Is(err, device.ErrDeviceKey):
		return refusedMember("device_key", iam.InvalidFormat, err)
	case errors.Is(err, device.ErrAddress):
		return refusedMember("address", iam.InvalidFormat, err)
	case errors.Is(err, device.ErrProtocolConfig):
		return refusedMember("protocol_config", iam.NotAllowed, err)
	}
	for _, r := range domainRefusals {
		if errors.Is(err, r.err) {
			return rest.E(r.status, r.code)
		}
	}
	if errors.Is(err, device.ErrInvalid) {
		return rest.Refused(rest.FieldError{Field: "body", Code: iam.InvalidFormat, Detail: clip(err.Error())})
	}
	return err
}

func refusedMember(field, code string, err error) error {
	return rest.Refused(rest.FieldError{Field: field, Code: code, Detail: clip(err.Error())})
}

func clip(s string) string {
	if len(s) > maxDetail {
		s = strings.ToValidUTF8(s[:maxDetail], "")
	}
	return s
}

// attempts bounds how often a change is repeated that another one got in the
// way of. Of changes that all clash, one gets through each time.
const attempts = 20

// retried repeats a change, which is a whole transaction, while it fails for a
// reason that again recognizes.
func retried(again func(error) bool, do func() error) (err error) {
	for range attempts {
		if err = do(); !again(err) {
			break
		}
	}
	return err
}

// change makes a change and writes its audit entry in one transaction. do
// returns the id of what it has changed and the detail of the entry.
func change(c *Call, d *Deps, action, target string, do func(context.Context) (uuid.UUID, map[string]any, error)) error {
	return refuse(d.Infra.Store.WithTx(c.Context(), func(ctx context.Context, _ *ent.Client) error {
		id, detail, err := do(ctx)
		if err != nil {
			return err
		}
		return d.IAM.Audit(ctx, event(c, action, target, id, detail))
	}))
}

func event(c *Call, action, target string, id uuid.UUID, detail map[string]any) iam.Event {
	a := c.Actor()
	return iam.Event{ActorType: iam.ActorAdmin, ActorID: a.ID, Action: action, TargetType: target, TargetID: id,
		IP: a.IP, Detail: detail}
}

// checkName checks a name of at least lowest characters.
func checkName(f *rest.Fields, field, v string, lowest int) {
	switch n := utf8.RuneCountInString(v); {
	case n < lowest:
		f.Add(field, iam.TooShort)
	case n > device.MaxName:
		f.Add(field, iam.TooLong)
	case !device.ValidName(v):
		f.Add(field, iam.InvalidFormat)
	}
}

// queryID reads an id from a query parameter; uuid.Nil means none.
func queryID(c *Call, f *rest.Fields, name string) uuid.UUID {
	v := c.Query(name)
	if v == "" {
		return uuid.Nil
	}
	id, err := uuid.Parse(v)
	if err != nil || id == uuid.Nil {
		f.Add(name, iam.InvalidFormat)
	}
	return id
}

func queryBool(c *Call, f *rest.Fields, name string) *bool {
	switch v := c.Query(name); v {
	case "":
		return nil
	case "true", "false":
		b := v == "true"
		return &b
	}
	f.Add(name, iam.InvalidFormat)
	return nil
}

// queryOne reads a parameter that takes one of a few values.
func queryOne(c *Call, f *rest.Fields, name string, allowed ...string) string {
	v := c.Query(name)
	if v == "" {
		return ""
	}
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	f.Add(name, iam.NotAllowed)
	return ""
}

func queryText(c *Call, f *rest.Fields, name string) string {
	v := c.Query(name)
	f.Length(name, v, 0, maxSearch)
	return v
}

func queryTime(c *Call, f *rest.Fields, name string, unset time.Time) time.Time {
	v := c.Query(name)
	if v == "" {
		return unset
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil || t.Year() < 1970 || t.Year() > 9999 {
		f.Add(name, iam.InvalidFormat)
	}
	return t.UTC()
}

func queryInt(c *Call, f *rest.Fields, name string, unset, lowest, highest int) int {
	v := c.Query(name)
	if v == "" {
		return unset
	}
	n, err := strconv.Atoi(v)
	switch {
	case err != nil:
		f.Add(name, iam.InvalidFormat)
	case n < lowest || n > highest:
		f.Add(name, outOfRange)
	}
	return n
}

// parameters checks the query of an operation.
func parameters(read func(*rest.Fields)) error {
	var f rest.Fields
	read(&f)
	if list := f.List(); len(list) > 0 {
		return rest.Refused(list...)
	}
	return nil
}

// object checks that a member of a body is a JSON object, and returns it; nil
// when it is absent or null.
func object(f *rest.Fields, field string, v jsontext.Value) []byte {
	switch {
	case len(v) == 0 || v.Kind() == 'n':
		return nil
	case v.Kind() != '{':
		f.Add(field, iam.InvalidFormat)
	}
	return v
}

// bodyID reads an id of a body; nil and "" mean none.
func bodyID(f *rest.Fields, field string, v *string) *uuid.UUID {
	if v == nil || *v == "" {
		return nil
	}
	id, err := uuid.Parse(*v)
	if err != nil || id == uuid.Nil {
		f.Add(field, iam.InvalidFormat)
		return nil
	}
	return &id
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}
