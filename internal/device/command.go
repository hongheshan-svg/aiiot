package device

// What the thing model lets the platform ask of a device. Whoever creates a
// command, for the app, the console or an operator, checks it with these.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"

	"github.com/hongheshan-svg/aiiot/internal/core"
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
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(arguments))
	if err != nil {
		return refusedArguments(RefusedType, fmt.Errorf("arguments: %w", err))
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
