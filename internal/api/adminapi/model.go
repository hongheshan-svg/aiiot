package adminapi

// The thing model as the API shows it.

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"

	"github.com/hongheshan-svg/aiiot/internal/core"
)

type thingModelBody struct {
	Properties []propertyBody `json:"properties"`
	Events     []eventBody    `json:"events"`
	Services   []serviceBody  `json:"services"`
}

type propertyBody struct {
	ID      string         `json:"id"`
	Name    string         `json:"name,omitempty"`
	Type    string         `json:"type"`
	Access  string         `json:"access"`
	Min     jsontext.Value `json:"min,omitempty"`
	Max     jsontext.Value `json:"max,omitempty"`
	Step    jsontext.Value `json:"step,omitempty"`
	Unit    string         `json:"unit,omitempty"`
	Options []optionBody   `json:"options,omitempty"`
	Read    *readBody      `json:"read,omitzero"`
	Write   *writeBody     `json:"write,omitzero"`
}

type readBody struct {
	Service string `json:"service"`
	Path    string `json:"path,omitempty"`
}

type writeBody struct {
	Service  string `json:"service"`
	Argument string `json:"argument"`
}

type optionBody struct {
	Value string `json:"value"`
	Name  string `json:"name,omitempty"`
}

type eventBody struct {
	ID     string         `json:"id"`
	Name   string         `json:"name,omitempty"`
	Params jsontext.Value `json:"params,omitempty"`
}

type serviceBody struct {
	ID          string         `json:"id"`
	Name        string         `json:"name,omitempty"`
	Source      string         `json:"source,omitempty"`
	Description string         `json:"description,omitempty"`
	InputSchema jsontext.Value `json:"input_schema,omitempty"`
	Hidden      bool           `json:"hidden,omitzero"`
	UserOnly    bool           `json:"user_only,omitzero"`
}

func thingModelView(m core.ThingModel) thingModelBody {
	out := thingModelBody{Properties: []propertyBody{}, Events: []eventBody{}, Services: []serviceBody{}}
	for _, p := range m.Properties {
		b := propertyBody{ID: p.ID, Name: p.Name, Type: string(p.Type), Access: string(p.Access),
			Min: number(p.Min), Max: number(p.Max), Step: number(p.Step), Unit: p.Unit}
		for _, o := range p.Options {
			b.Options = append(b.Options, optionBody{Value: o.Value, Name: o.Name})
		}
		if r := p.Read; r != nil {
			b.Read = &readBody{Service: r.Service, Path: r.Path}
		}
		if w := p.Write; w != nil {
			b.Write = &writeBody{Service: w.Service, Argument: w.Argument}
		}
		out.Properties = append(out.Properties, b)
	}
	for _, e := range m.Events {
		out.Events = append(out.Events, eventBody{ID: e.ID, Name: e.Name, Params: deviceJSON(e.Params)})
	}
	for _, s := range m.Services {
		out.Services = append(out.Services, serviceView(s))
	}
	return out
}

func serviceView(s core.ServiceSpec) serviceBody {
	return serviceBody{ID: s.ID, Name: s.Name, Source: s.Source, Description: s.Description,
		InputSchema: deviceJSON(s.InputSchema), Hidden: s.Hidden, UserOnly: s.UserOnly}
}

// number is nil for a limit that is not set, which is then left out.
func number(n json.Number) jsontext.Value {
	if n == "" {
		return nil
	}
	return jsontext.Value(n)
}

// deviceJSON is stored JSON in a form that a response can carry. Devices, and
// commands of an operator, may have written what the encoder of responses
// refuses, such as a name twice in one object, where the last one counts, or
// broken UTF-8. Every raw value of a response goes through here; what is stored
// stays as it came.
func deviceJSON(raw []byte) jsontext.Value {
	if len(raw) == 0 {
		return nil
	}
	if v := jsontext.Value(raw); v.IsValid() {
		return v
	}
	var v any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return nil
	}
	out, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return out
}
