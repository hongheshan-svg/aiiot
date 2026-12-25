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
	// Source is "mcp" for services generated from the tools a device reports.
	Source      string          `json:"source,omitempty"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema,omitempty"`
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
	}
	return errors.Join(errs...)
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
