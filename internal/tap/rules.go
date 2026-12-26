package tap

// The cleaning of what is the same in every protocol: MCP, and the messages of
// package core.

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"

	"github.com/hongheshan-svg/aiiot/internal/core"
)

// Tools holds the input schemas of the tools of one device: arguments that they
// declare are shown. It is safe for concurrent use.
type Tools struct {
	mu      sync.Mutex
	schemas map[string]schema
}

// maxTools bounds what a device can make the gateway remember.
const maxTools = 256

type schema struct {
	Type       any               `json:"type"`
	Properties map[string]schema `json:"properties"`
	Items      *schema           `json:"items"`
}

// Declare records the input schema of a tool.
func (t *Tools) Declare(name string, input json.RawMessage) {
	var s schema
	if json.Unmarshal(input, &s) != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.schemas == nil {
		t.schemas = map[string]schema{}
	}
	if _, ok := t.schemas[name]; ok || len(t.schemas) < maxTools {
		t.schemas[name] = s
	}
}

func (t *Tools) schema(name string) schema {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.schemas[name]
}

// arguments shows the arguments of a tool call: those the schema declares, and
// what was said in them as content.
func arguments(s schema) Rule {
	return Rule{kind: ruleFunc, fn: func(v any, depth int) any {
		m, ok := v.(map[string]any)
		if !ok {
			return shape(v)
		}
		isDeclared := func(name string) bool { _, ok := s.Properties[name]; return ok }
		return members(m, isDeclared, func(name string, v any) any {
			p, declared := s.Properties[name]
			switch {
			case SecretName(name):
				return redacted
			case !declared:
				return shape(v)
			}
			return declaredValue(p, v, depth+1)
		})
	}}
}

func declaredValue(s schema, v any, depth int) any {
	if depth > maxDepth {
		return shape(v)
	}
	switch x := v.(type) {
	case string:
		return Said(x)
	case map[string]any:
		return arguments(s).apply(x, depth)
	case []any:
		var item schema
		if s.Items != nil {
			item = *s.Items
		}
		return items(x, func(v any) any { return declaredValue(item, v, depth+1) })
	}
	return v
}

// reported shows what a device says about itself in a tool result: numbers and
// booleans, and strings as content, unless the name says it is a secret.
var reported = Rule{kind: ruleFunc, fn: reportedValue}

func reportedValue(v any, depth int) any {
	if depth > maxDepth {
		return shape(v)
	}
	switch x := v.(type) {
	case string:
		return Said(x)
	case map[string]any:
		return members(x, nil, func(name string, v any) any {
			if SecretName(name) {
				return redacted
			}
			return reportedValue(v, depth+1)
		})
	case []any:
		return items(x, func(v any) any { return reportedValue(v, depth+1) })
	}
	return v
}

// The text of a tool result is often JSON.
var resultText = Rule{kind: ruleFunc, fn: func(v any, depth int) any {
	s, ok := v.(string)
	if !ok {
		return shape(v)
	}
	if t := strings.TrimSpace(s); strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
		if inner, ok := Decode([]byte(t)); ok {
			return reportedValue(inner, depth+1)
		}
		return shape(v)
	}
	return Said(s)
}}

// A function, not a variable, because a schema holds schemas.
func showSchema(v any, depth int) any {
	inner := Rule{kind: ruleFunc, fn: showSchema}
	return Object(map[string]Rule{
		"type": Value, "minimum": Value, "maximum": Value, "required": List(Value),
		"properties": Map(inner), "items": inner,
	}).apply(v, depth)
}

var mcpMethods = []string{"initialize", "ping", "tools/list", "tools/call", "server/discover",
	"notifications/initialized", "notifications/state_changed"}

var mcpResult = Object(map[string]Rule{
	"protocolVersion": Ident, "isError": Value, "nextCursor": Ident, "resultType": Ident,
	"serverInfo":   Object(map[string]Rule{"name": Ident, "version": Ident}),
	"capabilities": Hidden, "_meta": Hidden, "supportedVersions": List(Ident), "ttlMs": Value, "cacheScope": Ident,
	"content": List(Object(map[string]Rule{"type": Enum("text", "image", "audio", "resource"), "text": resultText,
		"mimeType": Ident})),
	"tools": List(Object(map[string]Rule{
		"name": Ident, "description": Value, "inputSchema": {kind: ruleFunc, fn: showSchema},
	})),
})

// MCPRule is the rule of one MCP message, of either direction.
func MCPRule(message map[string]any, tools *Tools) Rule {
	call, _ := message["params"].(map[string]any)
	tool, _ := call["name"].(string)
	params := Object(map[string]Rule{
		"cursor": Ident, "withUserTools": Value, "protocolVersion": Ident, "_meta": Hidden,
		"clientInfo": Object(map[string]Rule{"name": Ident, "version": Ident}),
		"capabilities": Object(map[string]Rule{
			"vision": Object(map[string]Rule{"url": Link, "token": Secret}),
		}),
	})
	if message["method"] == "tools/call" {
		params = Object(map[string]Rule{"name": Ident, "arguments": arguments(tools.schema(tool)), "_meta": Hidden})
	}
	return Object(map[string]Rule{
		"jsonrpc": Ident, "id": Ident, "method": Enum(mcpMethods...), "params": params, "result": mcpResult,
		"error": Object(map[string]Rule{"code": Value, "message": Text, "data": Hidden}),
	})
}

// MCP returns an entry for one MCP message, without direction, transport and
// size. Tools the device lists are remembered in tools.
func MCP(payload []byte, tools *Tools) Entry {
	e := Entry{Kind: KindTool, Name: "mcp"}
	v, ok := Decode(payload)
	m, isObject := v.(map[string]any)
	if !ok || !isObject {
		if ok {
			e.Body = shape(v)
		} else {
			e.Body = Unreadable(payload)
		}
		return e
	}
	method, _ := m["method"].(string)
	call, _ := m["params"].(map[string]any)
	tool, _ := call["name"].(string)
	result, _ := m["result"].(map[string]any)
	learn(tools, result)
	switch {
	case slices.Contains(mcpMethods, method):
		e.Name = method
		if method == "tools/call" && tool != "" && identPattern.MatchString(tool) {
			e.Name = "tools/call " + Scrub(tool)
		}
	case method != "":
	case m["error"] != nil:
		e.Name = "error"
	case result != nil:
		e.Name = "result"
	}
	e.Body = MCPRule(m, tools).Apply(m)
	return e
}

func learn(tools *Tools, result map[string]any) {
	list, _ := result["tools"].([]any)
	for _, item := range list {
		t, _ := item.(map[string]any)
		name, _ := t["name"].(string)
		if name == "" || t["inputSchema"] == nil {
			continue
		}
		if raw, err := json.Marshal(t["inputSchema"]); err == nil {
			tools.Declare(name, raw)
		}
	}
}

// values shows property values: those the model declares.
func values(in map[string]json.RawMessage, model core.ThingModel) any {
	m := make(map[string]any, len(in))
	for k, raw := range in {
		v, ok := Decode(raw)
		if !ok {
			v = Unreadable(raw)
		}
		m[k] = v
	}
	isDeclared := func(name string) bool { _, ok := model.Property(name); return ok }
	return members(m, isDeclared, func(name string, v any) any {
		switch _, declared := model.Property(name); {
		case SecretName(name):
			return redacted
		case !declared:
			return shape(v)
		}
		return reportedScrubbed(v, 0)
	})
}

// reportedScrubbed shows the value of a declared property, which is not
// conversation.
func reportedScrubbed(v any, depth int) any {
	if depth > maxDepth {
		return shape(v)
	}
	switch x := v.(type) {
	case string:
		return Scrub(x)
	case map[string]any:
		return members(x, nil, func(name string, v any) any {
			if SecretName(name) {
				return redacted
			}
			return reportedScrubbed(v, depth+1)
		})
	case []any:
		return items(x, func(v any) any { return reportedScrubbed(v, depth+1) })
	}
	return v
}

// Message returns an entry for a message of package core, for protocols whose
// frames do not say what they mean. model is that of the device the message is
// about. ok is false for a message that is not shown this way.
func Message(m core.Message, model core.ThingModel) (e Entry, ok bool) {
	e = Entry{Direction: Up, Sub: core.SubOf(m), Name: m.MessageType()}
	switch m := m.(type) {
	case core.PropertyReport:
		e.Kind = KindProperty
		body := map[string]any{}
		if len(m.Values) > 0 {
			body["values"] = values(m.Values, model)
		}
		if len(m.Quality) > 0 {
			q := map[string]any{}
			for id, quality := range m.Quality {
				if _, ok := model.Property(id); !ok {
					q[chosen+cleanName(id)] = Scrub(string(quality))
					continue
				}
				q[cleanName(id)] = Scrub(string(quality))
			}
			body["quality"] = q
		}
		if m.Backfill {
			body["backfill"] = true
		}
		e.Body = body
	case core.Event:
		e.Kind = KindProperty
		body := map[string]any{"event": Ident.Apply(m.ID)}
		if len(m.Params) > 0 {
			v, _ := Decode(m.Params)
			body["params"] = Shape(v)
		}
		e.Body = body
	case core.PropertySet:
		e.Kind, e.Direction = KindCommand, Down
		e.Body = map[string]any{"values": values(m.Values, model)}
	case core.ServiceCall:
		e.Kind, e.Direction = KindCommand, Down
		body := map[string]any{"service": Ident.Apply(m.Service)}
		if len(m.Arguments) > 0 {
			v, ok := Decode(m.Arguments)
			if !ok {
				v = Unreadable(m.Arguments)
			}
			s, _ := model.Service(m.Service)
			var declared schema
			_ = json.Unmarshal(s.InputSchema, &declared)
			body["arguments"] = arguments(declared).Apply(v)
		}
		e.Body = body
	case core.ServiceReply:
		e.Kind = KindResult
		body := map[string]any{}
		if len(m.Result) > 0 {
			v, ok := Decode(m.Result)
			if !ok {
				v = Unreadable(m.Result)
			}
			if r, isMap := v.(map[string]any); isMap {
				if set, isSet := r["values"].(map[string]any); isSet && len(r) == 1 {
					raw := map[string]json.RawMessage{}
					for k, x := range set {
						raw[k], _ = json.Marshal(x)
					}
					body["values"] = values(raw, model)
				} else {
					body["result"] = reported.Apply(v)
				}
			} else {
				body["result"] = reported.Apply(v)
			}
		}
		if m.Error != nil {
			body["error"] = map[string]any{"code": Ident.Apply(m.Error.Code), "message": Said(m.Error.Message)}
		}
		e.Body = body
	case core.Presence:
		e.Kind = KindPresence
		e.Body = map[string]any{"online": m.Online}
	default:
		return Entry{}, false
	}
	return e, true
}
