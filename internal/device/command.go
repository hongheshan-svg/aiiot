package device

// What the thing model lets the platform ask of a device. Whoever creates a
// command, for the app, the console or an operator, checks it with these.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicemanifest"
)

// The reasons of a refusal; they are the codes of a FieldError of the API.
const (
	RefusedUnknown    = "unknown"
	RefusedReadOnly   = "read_only"
	RefusedRequired   = "required"
	RefusedType       = "invalid_format"
	RefusedOutOfRange = "out_of_range"
	RefusedOption     = "not_allowed"
	RefusedTooLong    = "too_long"
)

const (
	maxString = 4 << 10
	maxJSON   = 16 << 10
	// maxArguments bounds the arguments of a call, in bytes: checking them
	// costs time for each of their elements.
	maxArguments = 16 << 10
	// maxArgumentPath bounds the name of a refused argument.
	maxArgumentPath = 100
)

// Refusal is one value that may not be sent.
type Refusal struct{ Property, Reason string }

// CheckPropertyWrite checks values against the thing model: the property is
// declared and writable, and the value has its type, is within its limits and on
// its step, or is one of its options. Numbers are compared exactly. It returns
// the values in the form in which they are stored and sent, or every refusal, in
// the order of the property ids.
func CheckPropertyWrite(model core.ThingModel, values map[string]json.RawMessage) (map[string]json.RawMessage, []Refusal) {
	out := map[string]json.RawMessage{}
	var refused []Refusal
	for _, id := range slices.Sorted(maps.Keys(values)) {
		p, ok := model.Property(id)
		reason := RefusedUnknown
		var v json.RawMessage
		switch {
		case !ok:
		case p.Access != core.AccessReadWrite:
			reason = RefusedReadOnly
		default:
			v, reason = checkValue(p, values[id])
		}
		if reason != "" {
			refused = append(refused, Refusal{id, reason})
			continue
		}
		out[id] = v
	}
	if len(refused) > 0 {
		return nil, refused
	}
	return out, nil
}

// storable reports whether compact JSON can be stored: PostgreSQL cannot keep a
// NUL in JSON.
func storable(raw []byte) bool { return !bytes.Contains(raw, []byte(`\u0000`)) }

// checkValue returns the value to store, or why it is refused.
func checkValue(p core.Property, raw json.RawMessage) (json.RawMessage, string) {
	var compact bytes.Buffer
	if json.Compact(&compact, raw) != nil {
		return nil, RefusedType
	}
	raw = compact.Bytes()
	if string(raw) == "null" || !storable(raw) {
		return nil, RefusedType
	}
	switch p.Type {
	case core.TypeBool:
		if s := string(raw); s != "true" && s != "false" {
			return nil, RefusedType
		}
	case core.TypeInt, core.TypeFloat:
		return checkNumber(p, string(raw))
	case core.TypeString, core.TypeEnum:
		var s string
		if raw[0] != '"' || json.Unmarshal(raw, &s) != nil {
			return nil, RefusedType
		}
		if len(s) > maxString {
			return nil, RefusedTooLong
		}
		if p.Type == core.TypeEnum && len(p.Options) > 0 &&
			!slices.ContainsFunc(p.Options, func(o core.Option) bool { return o.Value == s }) {
			return nil, RefusedOption
		}
	default:
		if len(raw) > maxJSON {
			return nil, RefusedTooLong
		}
	}
	return raw, ""
}

// rational reads a JSON number exactly. One with an absurd size is refused
// before it is expanded.
func rational(s string) (*big.Rat, bool) {
	if len(s) > 40 {
		return nil, false
	}
	if _, exponent, ok := strings.Cut(strings.ToLower(s), "e"); ok {
		if n, err := strconv.Atoi(exponent); err != nil || n < -300 || n > 300 {
			return nil, false
		}
	}
	if f, err := strconv.ParseFloat(s, 64); err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
		return nil, false
	}
	return new(big.Rat).SetString(s)
}

func checkNumber(p core.Property, s string) (json.RawMessage, string) {
	if s == "" || !(s[0] == '-' || s[0] >= '0' && s[0] <= '9') {
		return nil, RefusedType
	}
	v, ok := rational(s)
	if !ok {
		return nil, RefusedOutOfRange
	}
	if p.Type == core.TypeInt {
		if !v.IsInt() {
			return nil, RefusedType
		}
		s = v.Num().String()
	}
	low, hasLow := rational(string(p.Min))
	if hasLow && v.Cmp(low) < 0 {
		return nil, RefusedOutOfRange
	}
	if high, ok := rational(string(p.Max)); ok && v.Cmp(high) > 0 {
		return nil, RefusedOutOfRange
	}
	if step, ok := rational(string(p.Step)); ok && step.Sign() > 0 {
		if !hasLow {
			low = new(big.Rat)
		}
		if !new(big.Rat).Quo(new(big.Rat).Sub(v, low), step).IsInt() {
			return nil, RefusedOutOfRange
		}
	}
	return json.RawMessage(s), ""
}

// SameValue reports whether two JSON values are equal, numbers by what they are
// worth.
func SameValue(a, b json.RawMessage) bool {
	decode := func(raw json.RawMessage) (any, error) {
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		var v any
		return v, d.Decode(&v)
	}
	x, errX := decode(a)
	y, errY := decode(b)
	return errX == nil && errY == nil && equal(x, y)
}

func equal(x, y any) bool {
	switch a := x.(type) {
	case json.Number:
		b, ok := y.(json.Number)
		if !ok {
			return false
		}
		p, ok1 := rational(string(a))
		q, ok2 := rational(string(b))
		return a == b || ok1 && ok2 && p.Cmp(q) == 0
	case []any:
		b, ok := y.([]any)
		return ok && slices.EqualFunc(a, b, equal)
	case map[string]any:
		b, ok := y.(map[string]any)
		return ok && maps.EqualFunc(a, b, equal)
	}
	return x == y
}

// noLoader refuses to fetch what a schema refers to: schemas come from devices
// and tenants, and may name files and addresses of this server.
type noLoader struct{}

func (noLoader) Load(string) (any, error) { return nil, errors.New("references are not followed") }

// compileInputSchema compiles the input schema of a service. References within
// the schema and the drafts of JSON Schema that are built in are all it may
// use.
func compileInputSchema(raw json.RawMessage) (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	c.UseLoader(noLoader{})
	if err := c.AddResource("mem:///input.json", doc); err != nil {
		return nil, err
	}
	return c.Compile("mem:///input.json")
}

// Limits on an input schema that a device sends. Those of real devices are far
// below.
const (
	maxSchemaBytes = 16 << 10
	maxSchemaDepth = 16
	// maxSchemaNodes counts every value of the JSON.
	maxSchemaNodes = 500
	// maxJSONDepth bounds the nesting of other JSON from a device or a caller.
	maxJSONDepth = 64
)

// CheckDeviceSchema reports why the input schema that a device has given for one
// of its services cannot be used. Beyond CheckInputSchema it is an object
// schema, bounded in size, and without references: with them a small schema can
// take hours to check a value against. What a person has declared in a product
// may refer to itself; see docs/device-tools.md.
func CheckDeviceSchema(raw json.RawMessage) error {
	if noSchema(raw) {
		return nil
	}
	if len(raw) > maxSchemaBytes {
		return fmt.Errorf("device: input schema: larger than %d KiB", maxSchemaBytes>>10)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("device: input schema: %w", err)
	}
	object, ok := doc.(map[string]any)
	if !ok {
		return errors.New("device: input schema: not an object")
	}
	if t, ok := object["type"]; ok && t != "object" {
		return errors.New("device: input schema: the arguments are not an object")
	}
	nodes := 0
	if err := boundSchema(doc, 1, &nodes); err != nil {
		return fmt.Errorf("device: input schema: %w", err)
	}
	if _, err := tame(doc, 0, nil); err != nil {
		return fmt.Errorf("device: input schema: %w", err)
	}
	return CheckInputSchema(raw)
}

func boundSchema(v any, depth int, nodes *int) error {
	if *nodes++; *nodes > maxSchemaNodes {
		return fmt.Errorf("more than %d values", maxSchemaNodes)
	}
	if depth > maxSchemaDepth {
		return fmt.Errorf("nested deeper than %d levels", maxSchemaDepth)
	}
	switch v := v.(type) {
	case []any:
		for _, e := range v {
			if err := boundSchema(e, depth+1, nodes); err != nil {
				return err
			}
		}
	case map[string]any:
		for key, e := range v {
			switch key { // also as the name of an argument: nobody needs these
			case "$ref", "$dynamicRef", "$recursiveRef", "$defs", "definitions":
				return fmt.Errorf("%q is not accepted from a device", key)
			}
			if err := boundSchema(e, depth+1, nodes); err != nil {
				return err
			}
		}
	}
	return nil
}

// ObjectSchema returns the input schema of a service in the form that every
// consumer of tools takes: it names the type object and has properties. It is
// false for one that describes something else than an object.
func ObjectSchema(raw json.RawMessage) (json.RawMessage, bool) {
	members := map[string]json.RawMessage{}
	if !noSchema(raw) && (json.Unmarshal(raw, &members) != nil || members == nil) {
		return nil, false
	}
	var t string
	switch kind, ok := members["type"]; {
	case !ok:
		members["type"] = json.RawMessage(`"object"`)
	case json.Unmarshal(kind, &t) != nil || t != "object":
		return nil, false
	}
	if _, ok := members["properties"]; !ok {
		members["properties"] = json.RawMessage(`{}`)
	}
	out, err := json.Marshal(members)
	return out, err == nil
}

// CleanText makes a text from a device fit to be stored and shown: valid UTF-8
// without NUL.
func CleanText(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
}

// CleanJSON does the same for the texts within JSON from a device, whose escapes
// can stand for a NUL or for half a character, neither of which PostgreSQL
// takes. It refuses JSON that is nested too deep, or has a number beyond what
// can be calculated with.
func CleanJSON(raw json.RawMessage) (json.RawMessage, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	// Decoding has replaced halves of characters.
	if doc, err = tame(doc, 0, CleanText); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	if err := e.Encode(doc); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(out.Bytes()), nil
}

// tame checks decoded JSON for its depth and its numbers, and applies text, if
// set, to every string and member name.
func tame(v any, depth int, text func(string) string) (any, error) {
	if depth > maxJSONDepth {
		return nil, fmt.Errorf("nested deeper than %d levels", maxJSONDepth)
	}
	switch v := v.(type) {
	case json.Number:
		if _, ok := rational(string(v)); !ok {
			return nil, errors.New("a number is out of range")
		}
	case string:
		if text != nil {
			return text(v), nil
		}
	case []any:
		for i := range v {
			e, err := tame(v[i], depth+1, text)
			if err != nil {
				return nil, err
			}
			v[i] = e
		}
	case map[string]any:
		for _, key := range slices.Collect(maps.Keys(v)) {
			e, err := tame(v[key], depth+1, text)
			if err != nil {
				return nil, err
			}
			if text != nil {
				delete(v, key)
				key = text(key)
			}
			v[key] = e
		}
	}
	return v, nil
}

// CheckInputSchema reports why arguments could not be checked against the input
// schema of a service. An absent schema is fine.
func CheckInputSchema(raw json.RawMessage) error {
	if noSchema(raw) {
		return nil
	}
	_, err := compileInputSchema(raw)
	return err
}

func noSchema(raw json.RawMessage) bool { return len(raw) == 0 || string(raw) == "null" }

// ArgumentError is why the arguments of a call may not be sent. It is
// ErrInvalid.
type ArgumentError struct {
	// Field is "arguments", or the path of the refused one below it.
	Field, Reason string
	// SchemaUnusable: the input schema of the service cannot be read, so it
	// takes no call.
	SchemaUnusable bool
	Err            error
}

func (e *ArgumentError) Error() string { return "device: invalid: " + e.Err.Error() }

// Unwrap returns the explanation, and ErrInvalid.
func (e *ArgumentError) Unwrap() []error { return []error{ErrInvalid, e.Err} }

func refusedArguments(reason string, err error) error {
	return &ArgumentError{Field: "arguments", Reason: reason, Err: err}
}

// CheckServiceArguments checks the arguments of a call against the input schema
// of the service; nil means none. They are a JSON object. A service without a
// schema takes only an empty one; one whose schema cannot be used takes nothing.
// The error is an *ArgumentError.
func CheckServiceArguments(spec core.ServiceSpec, arguments json.RawMessage) error {
	if arguments == nil {
		arguments = json.RawMessage(`{}`)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, arguments); err != nil {
		return refusedArguments(RefusedType, fmt.Errorf("arguments: %w", err))
	}
	if !storable(compact.Bytes()) {
		return refusedArguments(RefusedType, errors.New("the arguments hold a NUL character"))
	}
	if compact.Len() > maxArguments {
		return refusedArguments(RefusedTooLong, fmt.Errorf("the arguments are larger than %d KiB", maxArguments>>10))
	}
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(arguments))
	if err != nil {
		return refusedArguments(RefusedType, fmt.Errorf("arguments: %w", err))
	}
	if _, err := tame(value, 0, nil); err != nil {
		return refusedArguments(RefusedOutOfRange, fmt.Errorf("arguments: %w", err))
	}
	object, ok := value.(map[string]any)
	if !ok {
		return refusedArguments(RefusedType, errors.New("the arguments are a JSON object"))
	}
	if noSchema(spec.InputSchema) {
		if len(object) > 0 {
			return refusedArguments(RefusedOption, errors.New("the service takes no arguments"))
		}
		return nil
	}
	schema, err := compileInputSchema(spec.InputSchema)
	if err != nil {
		return &ArgumentError{Field: "arguments", Reason: RefusedOption, SchemaUnusable: true,
			Err: fmt.Errorf("the input schema of the service cannot be used: %w", err)}
	}
	err = schema.Validate(value)
	if err == nil {
		return nil
	}
	out := &ArgumentError{Field: "arguments", Reason: RefusedType, Err: fmt.Errorf("arguments: %w", err)}
	cause, ok := errors.AsType[*jsonschema.ValidationError](err)
	if !ok {
		return out
	}
	for len(cause.Causes) > 0 {
		cause = cause.Causes[0]
	}
	path := append([]string{"arguments"}, cause.InstanceLocation...)
	switch k := cause.ErrorKind.(type) {
	case *kind.Required:
		out.Reason = RefusedRequired
		if len(k.Missing) > 0 {
			path = append(path, k.Missing[0])
		}
	case *kind.Minimum, *kind.Maximum, *kind.ExclusiveMinimum, *kind.ExclusiveMaximum:
		out.Reason = RefusedOutOfRange
	}
	if field := strings.Join(path, "."); len(field) <= maxArgumentPath {
		out.Field = field
	}
	return out
}

// toolsCapability is the capability that asks devices for their tools; it bears
// the name of the source of the services it finds.
const toolsCapability = core.SourceMCP

// Offer is what one device offers.
type Offer struct {
	// Model is what the product declares together with what the device reported.
	Model core.ThingModel
	// Declared is what the product declares.
	Declared core.ThingModel
	// Discovered are the services the device reported when it was last asked.
	Discovered []core.ServiceSpec
	// DiscoveredAt is when that was; zero if the device never has, or if its
	// product does not have the capability that asks.
	DiscoveredAt time.Time
}

// Known reports whether the list of the device is known.
func (o Offer) Known() bool { return !o.DiscoveredAt.IsZero() }

// Backs reports whether the device has what a property needs: the service that
// sets it, or for one that cannot be set the one that reads it. A property
// without either is the protocol's. Until the list of the device is known,
// every property is backed.
func (o Offer) Backs(p core.Property) bool {
	var service string
	switch {
	case p.Write != nil:
		service = p.Write.Service
	case p.Read != nil:
		service = p.Read.Service
	default:
		return true
	}
	if !o.Known() {
		return true
	}
	_, ok := o.Model.Service(service)
	return ok
}

// Describe returns what a device offers. The product of d has to be loaded.
func Describe(ctx context.Context, s *store.Store, d *ent.Device) (Offer, error) {
	out, err := DescribeMany(ctx, s, []*ent.Device{d})
	return out[d.ID], err
}

// DescribeMany is Describe for several devices with one query, by device id.
func DescribeMany(ctx context.Context, s *store.Store, devices []*ent.Device) (map[uuid.UUID]Offer, error) {
	out := map[uuid.UUID]Offer{}
	var reporting []uuid.UUID
	for _, d := range devices {
		if d.Edges.Product == nil {
			return nil, errors.New("device: the product is not loaded")
		}
		model, err := core.ParseThingModel(d.Edges.Product.ThingModel)
		if err != nil {
			return nil, err
		}
		out[d.ID] = Offer{Model: model, Declared: model}
		// What was stored for a product that asks no more says nothing now.
		if slices.Contains(d.Edges.Product.Capabilities, toolsCapability) {
			reporting = append(reporting, d.ID)
		}
	}
	if len(reporting) == 0 {
		return out, nil
	}
	rows, err := s.Client(ctx).DeviceManifest.Query().Where(devicemanifest.DeviceIDIn(reporting...)).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("device: read what the device offers: %w", err)
	}
	for _, row := range rows {
		o := out[row.DeviceID]
		// The list may have been stored before a check that there is now.
		o.Discovered = slices.DeleteFunc(row.Services, func(s core.ServiceSpec) bool { return CheckDeviceSchema(s.InputSchema) != nil })
		o.DiscoveredAt = row.DiscoveredAt
		o.Model = o.Declared.WithDiscovered(o.Discovered)
		out[row.DeviceID] = o
	}
	return out, nil
}

// Model is the thing model of one device: what its product declares together
// with the services that the device reported when it was last connected. The
// product of d has to be loaded.
func Model(ctx context.Context, s *store.Store, d *ent.Device) (core.ThingModel, error) {
	o, err := Describe(ctx, s, d)
	return o.Model, err
}

// ForgetServices deletes the list of a device that does not report one any more.
func ForgetServices(ctx context.Context, s *store.Store, deviceID uuid.UUID) error {
	if _, err := s.Client(ctx).DeviceManifest.Delete().Where(devicemanifest.DeviceID(deviceID)).Exec(ctx); err != nil {
		return fmt.Errorf("device: forget what the device offers: %w", err)
	}
	return nil
}

// SaveServices records the complete list of services that a device reports, and
// when it did. An unchanged list does not count as a change of the row.
func SaveServices(ctx context.Context, s *store.Store, deviceID uuid.UUID, services []core.ServiceSpec) error {
	if services == nil {
		services = []core.ServiceSpec{}
	}
	db := s.Client(ctx)
	fail := func(err error) error { return fmt.Errorf("device: save what the device offers: %w", err) }
	for first := true; ; first = false {
		row, err := db.DeviceManifest.Query().Where(devicemanifest.DeviceID(deviceID)).Only(ctx)
		if ent.IsNotFound(err) {
			err = db.DeviceManifest.Create().SetDeviceID(deviceID).SetServices(services).Exec(ctx)
			if store.IsDuplicate(err) && first {
				continue // another session of the device was faster
			}
			if err != nil {
				return fail(err)
			}
			return nil
		}
		if err != nil {
			return fail(err)
		}
		before, err := json.Marshal(row.Services)
		if err != nil {
			return fail(err)
		}
		after, err := json.Marshal(services)
		if err != nil {
			return fail(err)
		}
		update := db.DeviceManifest.UpdateOneID(row.ID).SetDiscoveredAt(time.Now().UTC().Truncate(time.Microsecond))
		if SameValue(before, after) { // a database may have changed the form of the JSON
			update.SetUpdatedAt(row.UpdatedAt)
		} else {
			update.SetServices(services)
		}
		if err := update.Exec(ctx); err != nil {
			return fail(err)
		}
		return nil
	}
}
