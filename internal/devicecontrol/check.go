package devicecontrol

// Checking values and arguments against the thing model.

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
	"github.com/hongheshan-svg/aiiot/internal/iam"
)

const (
	maxString = 4 << 10
	maxJSON   = 16 << 10
)

// checkValues returns the values in the form in which they are stored, or every
// refusal.
func checkValues(model core.ThingModel, values map[string]json.RawMessage) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	var refused []error
	for _, id := range slices.Sorted(maps.Keys(values)) {
		p, ok := model.Property(id)
		reason := "unknown"
		var v json.RawMessage
		switch {
		case !ok:
		case p.Access != core.AccessReadWrite:
			reason = "read_only"
		default:
			v, reason = checkValue(p, values[id])
		}
		if reason != "" {
			refused = append(refused, &iam.Invalid{Field: id, Reason: reason})
			continue
		}
		out[id] = v
	}
	return out, errors.Join(refused...)
}

// checkValue returns the value to store, or why it is refused.
func checkValue(p core.Property, raw json.RawMessage) (json.RawMessage, string) {
	var compact bytes.Buffer
	if json.Compact(&compact, raw) != nil {
		return nil, iam.InvalidFormat
	}
	raw = compact.Bytes()
	// PostgreSQL cannot store a NUL in JSON.
	if string(raw) == "null" || bytes.Contains(raw, []byte(`\u0000`)) {
		return nil, iam.InvalidFormat
	}
	switch p.Type {
	case core.TypeBool:
		if s := string(raw); s != "true" && s != "false" {
			return nil, iam.InvalidFormat
		}
	case core.TypeInt, core.TypeFloat:
		return checkNumber(p, string(raw))
	case core.TypeString, core.TypeEnum:
		var s string
		if raw[0] != '"' || json.Unmarshal(raw, &s) != nil {
			return nil, iam.InvalidFormat
		}
		if len(s) > maxString {
			return nil, iam.TooLong
		}
		if p.Type == core.TypeEnum && len(p.Options) > 0 &&
			!slices.ContainsFunc(p.Options, func(o core.Option) bool { return o.Value == s }) {
			return nil, iam.NotAllowed
		}
	default:
		if len(raw) > maxJSON {
			return nil, iam.TooLong
		}
	}
	return raw, ""
}

const outOfRange = "out_of_range"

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
		return nil, iam.InvalidFormat
	}
	v, ok := rational(s)
	if !ok {
		return nil, outOfRange
	}
	if p.Type == core.TypeInt {
		if !v.IsInt() {
			return nil, iam.InvalidFormat
		}
		s = v.Num().String()
	}
	low, hasLow := rational(string(p.Min))
	if hasLow && v.Cmp(low) < 0 {
		return nil, outOfRange
	}
	if high, ok := rational(string(p.Max)); ok && v.Cmp(high) > 0 {
		return nil, outOfRange
	}
	if step, ok := rational(string(p.Step)); ok && step.Sign() > 0 {
		if !hasLow {
			low = new(big.Rat)
		}
		if !new(big.Rat).Quo(new(big.Rat).Sub(v, low), step).IsInt() {
			return nil, outOfRange
		}
	}
	return json.RawMessage(s), ""
}

// sameValue compares two JSON values, numbers by what they are worth.
func sameValue(a, b json.RawMessage) bool {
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

// noLoader refuses every reference out of a schema: schemas come from devices,
// and must not make the server read files or fetch addresses.
type noLoader struct{}

func (noLoader) Load(string) (any, error) { return nil, errors.New("references are not followed") }

// InputSchema is the schema of a service's arguments; a service without a
// usable one takes an object.
func InputSchema(spec core.ServiceSpec) json.RawMessage {
	var object map[string]any
	if json.Unmarshal(spec.InputSchema, &object) != nil || object == nil {
		return json.RawMessage(`{"type":"object","properties":{}}`)
	}
	return spec.InputSchema
}

func compile(raw json.RawMessage) (*jsonschema.Schema, error) {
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

func (c *Control) checkArguments(spec core.ServiceSpec, raw json.RawMessage) error {
	args, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	object, ok := args.(map[string]any)
	if err != nil || !ok {
		return &iam.Invalid{Field: "arguments", Reason: iam.InvalidFormat}
	}
	if len(spec.InputSchema) == 0 {
		if len(object) > 0 {
			return &iam.Invalid{Field: "arguments", Reason: iam.NotAllowed}
		}
		return nil
	}
	schema, err := compile(InputSchema(spec))
	if err != nil {
		// The device checks its arguments itself; a schema that cannot be read
		// must not make the service unusable.
		c.log.Warn("cannot read the input schema of a service", "service", spec.ID, "error", err)
		return nil
	}
	err = schema.Validate(args)
	if err == nil {
		return nil
	}
	invalid, ok := errors.AsType[*jsonschema.ValidationError](err)
	if !ok {
		return fmt.Errorf("devicecontrol: validate arguments: %w", err)
	}
	for len(invalid.Causes) > 0 {
		invalid = invalid.Causes[0]
	}
	path := append([]string{"arguments"}, invalid.InstanceLocation...)
	reason := iam.InvalidFormat
	switch k := invalid.ErrorKind.(type) {
	case *kind.Required:
		reason = iam.Required
		if len(k.Missing) > 0 {
			path = append(path, k.Missing[0])
		}
	case *kind.Minimum, *kind.Maximum, *kind.ExclusiveMinimum, *kind.ExclusiveMaximum:
		reason = outOfRange
	}
	field := strings.Join(path, ".")
	if len(field) > 100 {
		field = "arguments"
	}
	return &iam.Invalid{Field: field, Reason: reason}
}
