package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

// ThingModel describes what a product's devices expose. The JSON form is
// specified in docs/domain-model.md.
type ThingModel struct {
	Properties []Property    `json:"properties"`
	Events     []EventSpec   `json:"events"`
	Services   []ServiceSpec `json:"services"`
}

// PropertyType is the type of a property or parameter value.
type PropertyType string

// The property types.
const (
	TypeBool   PropertyType = "bool"
	TypeInt    PropertyType = "int"
	TypeFloat  PropertyType = "float"
	TypeString PropertyType = "string"
	TypeEnum   PropertyType = "enum"
	TypeJSON   PropertyType = "json"
)

// Access says whether the platform may set a property.
type Access string

// The access modes.
const (
	AccessRead      Access = "r"
	AccessReadWrite Access = "rw"
)

// Property is a value the device holds. The numeric limits are empty when
// unset and keep their exact decimal form.
type Property struct {
	ID      string       `json:"id"`
	Name    string       `json:"name,omitempty"`
	Type    PropertyType `json:"type"`
	Access  Access       `json:"access"`
	Min     json.Number  `json:"min,omitempty"`
	Max     json.Number  `json:"max,omitempty"`
	Step    json.Number  `json:"step,omitempty"`
	Unit    string       `json:"unit,omitempty"`
	Options []Option     `json:"options,omitempty"`
	// Read and Write name the services of the device behind the property, for a
	// device that has no properties of its own. Without them the property is
	// the protocol's.
	Read  *PropertyRead  `json:"read,omitempty"`
	Write *PropertyWrite `json:"write,omitempty"`
}

// PropertyRead says where the value of a property is read.
type PropertyRead struct {
	// Service is called without arguments.
	Service string `json:"service"`
	// Path is a JSON Pointer (RFC 6901) to the value in the result, such as
	// "/speaker/volume"; empty means that the result is the value.
	Path string `json:"path,omitempty"`
}

// PropertyWrite says how a property is set.
type PropertyWrite struct {
	// Service is called with the value as its one argument.
	Service string `json:"service"`
	// Argument is the name of that argument.
	Argument string `json:"argument"`
}

// Option is an allowed value of an enum property.
type Option struct {
	Value string `json:"value"`
	Name  string `json:"name,omitempty"`
}

// EventSpec declares an event the device can raise.
type EventSpec struct {
	ID     string          `json:"id"`
	Name   string          `json:"name,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
}

// ServiceSpec declares something the device can be asked to do.
type ServiceSpec struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// Source is SourceMCP for a service that is a tool of the device itself.
	Source      string          `json:"source,omitempty"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema,omitempty"`
	// Hidden keeps the service from end users, and from a model that acts for
	// them. Operators still have it.
	Hidden bool `json:"hidden,omitempty"`
	// UserOnly keeps the service from language models: a person has to ask for
	// it.
	UserOnly bool `json:"user_only,omitempty"`
}

// SourceMCP is the ServiceSpec.Source of the tools a device reports over MCP.
const SourceMCP = "mcp"

// WithDiscovered returns the model of one device: what its product declares
// together with the services that the device itself reports. The caller must
// know the complete list of the device; without one, use the declared model.
//
// A declared service that the device reports too keeps what the product says
// about it and takes the rest, such as the input schema, from the device. One
// that says it is a tool of the device, and that the device does not have, is
// left out. What only the device knows of follows the declared services.
// Neither side can undo that the other keeps a service from language models.
func (m ThingModel) WithDiscovered(found []ServiceSpec) ThingModel {
	reported := ThingModel{Services: found}
	services := make([]ServiceSpec, 0, len(m.Services)+len(found))
	for _, s := range m.Services {
		f, ok := reported.Service(s.ID)
		switch {
		case ok:
			s.Source = f.Source
			s.UserOnly = s.UserOnly || f.UserOnly
			if s.Name == "" {
				s.Name = f.Name
			}
			if s.Description == "" {
				s.Description = f.Description
			}
			if len(s.InputSchema) == 0 {
				s.InputSchema = f.InputSchema
			}
		case s.Source == SourceMCP:
			continue
		}
		services = append(services, s)
	}
	for _, f := range found {
		if _, declared := m.Service(f.ID); !declared {
			services = append(services, f)
		}
	}
	m.Services = services
	return m
}

// ParseThingModel decodes and checks a thing model. Empty input is an empty
// model. Unknown fields are ignored, so that older nodes accept newer models;
// what a person has typed goes through ParseThingModelStrict.
func ParseThingModel(raw json.RawMessage) (ThingModel, error) {
	var m ThingModel
	if len(raw) == 0 {
		return m, nil
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return ThingModel{}, fmt.Errorf("core: thing model: %w", err)
	}
	if err := m.Validate(); err != nil {
		return ThingModel{}, err
	}
	return m, nil
}

// ParseThingModelStrict is ParseThingModel for a model that a person has
// written: a field that the model does not have, such as a misspelt "min", is
// refused with the name of the property and of the field, as is a value of the
// wrong kind.
func ParseThingModelStrict(raw json.RawMessage) (ThingModel, error) {
	if len(raw) == 0 {
		return ThingModel{}, nil
	}
	var lists struct {
		Properties []json.RawMessage `json:"properties"`
		Events     []json.RawMessage `json:"events"`
		Services   []json.RawMessage `json:"services"`
	}
	if err := decodeStrict(raw, &lists); err != nil {
		return ThingModel{}, fmt.Errorf("core: thing model: %w", err)
	}
	for _, list := range []struct {
		name  string
		items []json.RawMessage
		into  func() any
	}{
		{"properties", lists.Properties, func() any { return new(Property) }},
		{"events", lists.Events, func() any { return new(EventSpec) }},
		{"services", lists.Services, func() any { return new(ServiceSpec) }},
	} {
		for i, item := range list.items {
			if err := decodeStrict(item, list.into()); err != nil {
				var named struct {
					ID any `json:"id"`
				}
				_ = json.Unmarshal(item, &named)
				return ThingModel{}, fmt.Errorf("core: thing model: %s[%d] (id %v): %w", list.name, i, named.ID, err)
			}
		}
	}
	return ParseThingModel(raw)
}

// decodeStrict decodes one JSON value that has only fields that v has.
func decodeStrict(raw json.RawMessage, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("more than one JSON value")
	}
	return nil
}

// Validate checks that ids are present and unique within their list and that
// types and access modes are known. It reports every problem.
func (m ThingModel) Validate() error {
	var errs []error
	ids := func(list string, n int, id func(int) string) {
		seen := map[string]bool{}
		for i := range n {
			switch v := id(i); {
			case v == "":
				errs = append(errs, fmt.Errorf("core: thing model: %s[%d] has no id", list, i))
			case seen[v]:
				errs = append(errs, fmt.Errorf("core: thing model: %s has %q twice", list, v))
			default:
				seen[v] = true
			}
		}
	}
	ids("properties", len(m.Properties), func(i int) string { return m.Properties[i].ID })
	ids("events", len(m.Events), func(i int) string { return m.Events[i].ID })
	ids("services", len(m.Services), func(i int) string { return m.Services[i].ID })
	for _, p := range m.Properties {
		if !slices.Contains([]PropertyType{TypeBool, TypeInt, TypeFloat, TypeString, TypeEnum, TypeJSON}, p.Type) {
			errs = append(errs, fmt.Errorf("core: thing model: property %q has unknown type %q", p.ID, p.Type))
		}
		if p.Access != AccessRead && p.Access != AccessReadWrite {
			errs = append(errs, fmt.Errorf("core: thing model: property %q has unknown access %q", p.ID, p.Access))
		}
		if r := p.Read; r != nil {
			if r.Service == "" {
				errs = append(errs, fmt.Errorf("core: thing model: property %q is read with no service", p.ID))
			}
			if !validPointer(r.Path) {
				errs = append(errs, fmt.Errorf("core: thing model: property %q: %q is not a JSON Pointer", p.ID, r.Path))
			}
		}
		if w := p.Write; w != nil {
			if w.Service == "" || w.Argument == "" {
				errs = append(errs, fmt.Errorf("core: thing model: property %q: write needs a service and an argument", p.ID))
			}
			if p.Access == AccessRead {
				errs = append(errs, fmt.Errorf("core: thing model: property %q has a write but is not writable", p.ID))
			}
		}
	}
	return errors.Join(errs...)
}

// validPointer reports whether s has the form of a JSON Pointer.
func validPointer(s string) bool {
	if s != "" && s[0] != '/' {
		return false
	}
	for i := range len(s) {
		if s[i] == '~' && (i+1 == len(s) || s[i+1] != '0' && s[i+1] != '1') {
			return false
		}
	}
	return true
}

// Property returns the property with the given id.
func (m ThingModel) Property(id string) (Property, bool) {
	return find(m.Properties, func(p Property) bool { return p.ID == id })
}

// Event returns the event with the given id.
func (m ThingModel) Event(id string) (EventSpec, bool) {
	return find(m.Events, func(e EventSpec) bool { return e.ID == id })
}

// Service returns the service with the given id.
func (m ThingModel) Service(id string) (ServiceSpec, bool) {
	return find(m.Services, func(s ServiceSpec) bool { return s.ID == id })
}

func find[T any](list []T, match func(T) bool) (T, bool) {
	if i := slices.IndexFunc(list, match); i >= 0 {
		return list[i], true
	}
	var zero T
	return zero, false
}
