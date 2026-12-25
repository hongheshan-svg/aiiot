package device

// What the thing model lets the platform ask of a device. Whoever creates a
// command checks it with these.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/hongheshan-svg/aiiot/internal/core"
)

// The reasons of a Refusal; they are the codes of a FieldError of the API.
const (
	RefusedUnknown    = "unknown"
	RefusedReadOnly   = "read_only"
	RefusedType       = "invalid_format"
	RefusedOutOfRange = "out_of_range"
	RefusedOption     = "not_allowed"
)

// Refusal is one value that may not be sent.
type Refusal struct{ Property, Reason string }

// CheckPropertyWrite checks values against the thing model: the property is
// declared and writable, and the value has its type, is within its limits or is
// one of its options. The step is not checked. It returns every refusal, in the
// order of the property ids.
func CheckPropertyWrite(model core.ThingModel, values map[string]json.RawMessage) []Refusal {
	var out []Refusal
	for _, id := range slices.Sorted(maps.Keys(values)) {
		p, ok := model.Property(id)
		reason := ""
		switch {
		case !ok:
			reason = RefusedUnknown
		case p.Access != core.AccessReadWrite:
			reason = RefusedReadOnly
		default:
			reason = checkValue(p, values[id])
		}
		if reason != "" {
			out = append(out, Refusal{id, reason})
		}
	}
	return out
}

func checkValue(p core.Property, raw json.RawMessage) string {
	var v any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return RefusedType
	}
	if _, err := d.Token(); err != io.EOF || v == nil {
		return RefusedType
	}
	switch p.Type {
	case core.TypeBool:
		switch v := v.(type) {
		case bool:
		case json.Number: // simple devices write booleans as 0 and 1
			if v != "0" && v != "1" {
				return RefusedType
			}
		default:
			return RefusedType
		}
	case core.TypeInt, core.TypeFloat:
		n, ok := v.(json.Number)
		if !ok {
			return RefusedType
		}
		f, err := n.Float64()
		if err != nil || p.Type == core.TypeInt && f != float64(int64(f)) {
			return RefusedType
		}
		if lowest, err := p.Min.Float64(); err == nil && f < lowest {
			return RefusedOutOfRange
		}
		if highest, err := p.Max.Float64(); err == nil && f > highest {
			return RefusedOutOfRange
		}
	case core.TypeString, core.TypeEnum:
		s, ok := v.(string)
		if !ok {
			return RefusedType
		}
		if p.Type == core.TypeEnum && len(p.Options) > 0 &&
			!slices.ContainsFunc(p.Options, func(o core.Option) bool { return o.Value == s }) {
			return RefusedOption
		}
	}
	return ""
}

// noLoader refuses to fetch what a schema refers to: schemas come from devices
// and tenants, and may name files and addresses of this server.
type noLoader struct{}

func (noLoader) Load(url string) (any, error) { return nil, errors.New("references are not followed") }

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
	if len(raw) == 0 {
		return nil
	}
	_, err := compileInputSchema(raw)
	return err
}

// CheckServiceArguments checks the arguments of a call against the input schema
// of the service; nil means none. A service without a schema takes any JSON
// object; one whose schema cannot be used takes nothing.
func CheckServiceArguments(spec core.ServiceSpec, arguments json.RawMessage) error {
	if arguments == nil {
		arguments = json.RawMessage(`{}`)
	}
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(arguments))
	if err != nil {
		return fmt.Errorf("%w: arguments: %w", ErrInvalid, err)
	}
	if _, ok := value.(map[string]any); !ok {
		return fmt.Errorf("%w: the arguments are a JSON object", ErrInvalid)
	}
	if len(spec.InputSchema) == 0 {
		return nil
	}
	schema, err := compileInputSchema(spec.InputSchema)
	if err != nil {
		return fmt.Errorf("%w: the input schema of the service cannot be used: %w", ErrInvalid, err)
	}
	if err := schema.Validate(value); err != nil {
		return fmt.Errorf("%w: arguments: %w", ErrInvalid, err)
	}
	return nil
}
