package sim

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
)

// PropertyType is the JSON Schema type of a tool argument.
type PropertyType string

// Argument types of the firmware.
const (
	TypeBoolean PropertyType = "boolean"
	TypeInteger PropertyType = "integer"
	TypeNumber  PropertyType = "number"
	TypeString  PropertyType = "string"
)

// Property is one declared tool argument. It is required unless Default is set.
type Property struct {
	Name    string
	Type    PropertyType
	Default any // bool, int, float64 or string
	Min     *float64
	Max     *float64
}

// Tool is a device-side MCP tool.
type Tool struct {
	Name        string
	Description string
	Properties  []Property
	UserOnly    bool
	// Call gets validated arguments (bool, int, float64 or string). It returns
	// a bool, int, string or a value serialized to JSON.
	Call func(args map[string]any) (any, error)
}

// DeviceStatus is the state the built-in tools act on.
type DeviceStatus struct {
	Volume     int    `json:"volume"`
	Brightness int    `json:"brightness"`
	Theme      string `json:"theme"`
	Reboots    int    `json:"reboots"`
}

type statusStore struct {
	mu sync.Mutex
	s  DeviceStatus
}

func (s *statusStore) get() DeviceStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.s
}

func (s *statusStore) update(f func(*DeviceStatus)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&s.s)
}

func bound(v float64) *float64 { return &v }

// builtinTools are shaped after the firmware's common tools listed in
// docs/mcp-usage.md; their source file is not part of the pinned reference.
func builtinTools(st *statusStore) []Tool {
	return []Tool{
		{
			Name:        "self.get_device_status",
			Description: "Returns the current status of the device: speaker volume, screen, battery and network.",
			Call: func(map[string]any) (any, error) {
				s := st.get()
				return map[string]any{
					"audio_speaker": map[string]any{"volume": s.Volume},
					"screen":        map[string]any{"brightness": s.Brightness, "theme": s.Theme},
					"battery":       map[string]any{"level": 90, "charging": false},
					"network":       map[string]any{"type": "wifi", "ssid": "aiiot-sim", "signal": "strong"},
				}, nil
			},
		},
		{
			Name:        "self.audio_speaker.set_volume",
			Description: "Set the volume of the audio speaker.",
			Properties:  []Property{{Name: "volume", Type: TypeInteger, Min: bound(0), Max: bound(100)}},
			Call: func(args map[string]any) (any, error) {
				st.update(func(s *DeviceStatus) { s.Volume = args["volume"].(int) })
				return true, nil
			},
		},
		{
			Name:        "self.screen.set_brightness",
			Description: "Set the brightness of the screen.",
			Properties:  []Property{{Name: "brightness", Type: TypeInteger, Min: bound(0), Max: bound(100)}},
			Call: func(args map[string]any) (any, error) {
				st.update(func(s *DeviceStatus) { s.Brightness = args["brightness"].(int) })
				return true, nil
			},
		},
		{
			Name:        "self.reboot",
			Description: "Reboot the device (simulated: only counted).",
			UserOnly:    true,
			Call: func(map[string]any) (any, error) {
				st.update(func(s *DeviceStatus) { s.Reboots++ })
				return true, nil
			},
		},
	}
}

// FillerTools returns n tools that do nothing. Their descriptions are so long
// that a few of them make tools/list answer in pages.
func FillerTools(n int) []Tool {
	tools := make([]Tool, n)
	for i := range tools {
		tools[i] = Tool{Name: fmt.Sprintf("self.extra.t%02d", i), Description: strings.Repeat("Does nothing. ", 64),
			Call: func(map[string]any) (any, error) { return true, nil }}
	}
	return tools
}

const (
	mcpModern        = "2026-07-28"
	mcpLegacy        = "2024-11-05"
	mcpMetaPrefix    = "io.modelcontextprotocol/"
	mcpMaxToolsReply = 8000
	maxSafeInteger   = 9007199254740991
)

type mcpServer struct {
	name, version string
	tools         []Tool
}

type mcpRequest struct {
	id     json.RawMessage // encoded request id; nil when absent or unusable
	modern bool
}

func encode(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("null")
	}
	return b
}

func (s *mcpServer) serverInfo() []byte {
	return encode(struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}{s.name, s.version})
}

func (s *mcpServer) resultPrefix(r mcpRequest) string {
	p := `{"jsonrpc":"2.0","id":` + string(r.id) + `,"result":`
	if r.modern {
		p += `{"resultType":"complete","_meta":{"` + mcpMetaPrefix + `serverInfo":` + string(s.serverInfo()) + `}}`
	}
	return p
}

// result wraps a JSON object; modern results are merged into the envelope.
func (s *mcpServer) result(r mcpRequest, result string) []byte {
	p := s.resultPrefix(r)
	if r.modern {
		p = p[:len(p)-1]
		if len(result) > 2 {
			p += ","
		}
		p += result[1:]
	} else {
		p += result
	}
	return []byte(p + "}")
}

func mcpError(r mcpRequest, code int, message string, data string) []byte {
	p := `{"jsonrpc":"2.0"`
	if r.id != nil {
		p += `,"id":` + string(r.id)
	}
	p += `,"error":{"code":` + strconv.Itoa(code) + `,"message":` + string(encode(message))
	if data != "" {
		p += `,"data":` + data
	}
	return []byte(p + "}}")
}

func isBool(raw json.RawMessage) (bool, bool) {
	switch string(raw) {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

// handle processes one JSON-RPC payload and returns the response, or nil when
// none is sent. It follows McpServer::ParseMessage.
func (s *mcpServer) handle(payload []byte) []byte {
	root, isObj := asObject(payload)
	var r mcpRequest
	idRaw, hasID := root["id"]
	if v, ok := asString(idRaw); ok {
		r.id = encode(v)
	} else if f, ok := asNumber(idRaw); ok && math.Trunc(f) == f && math.Abs(f) <= maxSafeInteger {
		r.id = []byte(strconv.FormatInt(int64(f), 10))
	}
	version, _ := asString(root["jsonrpc"])
	method, hasMethod := asString(root["method"])
	if !isObj || version != "2.0" || !hasMethod {
		return mcpError(r, -32600, "Invalid Request", "")
	}
	if !hasID {
		return nil
	}
	if r.id == nil {
		return mcpError(r, -32600, "Invalid request ID", "")
	}
	if len(method) >= 14 && method[:14] == "notifications/" {
		return nil
	}
	paramsRaw, hasParams := root["params"]
	params, paramsIsObj := asObject(paramsRaw)
	if hasParams && !paramsIsObj {
		return mcpError(r, -32602, "Invalid params", "")
	}
	metaRaw, hasMeta := params["_meta"]
	meta, metaIsObj := asObject(metaRaw)
	pvRaw, hasPV := meta[mcpMetaPrefix+"protocolVersion"]
	capsRaw, hasCaps := meta[mcpMetaPrefix+"clientCapabilities"]
	infoRaw, hasInfo := meta[mcpMetaPrefix+"clientInfo"]
	_, hasLog := meta[mcpMetaPrefix+"logLevel"]
	r.modern = method == "server/discover" || hasPV || hasCaps || hasInfo || hasLog
	pv, pvOK := asString(pvRaw)
	caps, capsOK := asObject(capsRaw)
	if (hasMeta && !metaIsObj) || (r.modern && (!pvOK || !capsOK)) {
		return mcpError(r, -32602, "Missing or invalid MCP request metadata", "")
	}
	supported := `["` + mcpModern + `","` + mcpLegacy + `"]`
	if r.modern && pv != mcpModern {
		return mcpError(r, -32022, "Unsupported protocol version",
			`{"supported":`+supported+`,"requested":`+string(encode(pv))+`}`)
	}
	if r.modern {
		bad := false
		if ext, ok := caps["extensions"]; ok {
			_, isObject := asObject(ext)
			bad = !isObject
		}
		if hasInfo {
			info, ok := asObject(infoRaw)
			_, nameOK := asString(info["name"])
			_, versionOK := asString(info["version"])
			bad = bad || !ok || !nameOK || !versionOK
		}
		if bad {
			return mcpError(r, -32602, "Invalid MCP client capabilities or identity", "")
		}
	}

	switch {
	case method == "initialize" && !r.modern:
		return s.result(r, `{"protocolVersion":"`+mcpLegacy+`","capabilities":{"tools":{}},"serverInfo":`+string(s.serverInfo())+`}`)
	case method == "server/discover":
		return s.result(r, `{"supportedVersions":`+supported+`,"capabilities":{"tools":{}},"ttlMs":60000,"cacheScope":"private"}`)
	case method == "tools/list":
		cursorRaw, hasCursor := params["cursor"]
		userRaw, hasUser := params["withUserTools"]
		cursor, cursorOK := asString(cursorRaw)
		withUser, userOK := isBool(userRaw)
		if r.modern && ((hasCursor && !cursorOK) || (hasUser && !userOK)) {
			return mcpError(r, -32602, "Invalid tool-list parameters", "")
		}
		return s.list(r, cursor, withUser)
	case method == "tools/call":
		return s.call(r, params)
	default:
		return mcpError(r, -32601, "Method not implemented: "+method, "")
	}
}

func toolJSON(t Tool) []byte {
	props := map[string]any{}
	var required []string
	for _, p := range t.Properties {
		m := map[string]any{"type": p.Type}
		if p.Default != nil {
			m["default"] = p.Default
		} else {
			required = append(required, p.Name)
		}
		if p.Min != nil {
			m["minimum"] = *p.Min
		}
		if p.Max != nil {
			m["maximum"] = *p.Max
		}
		props[p.Name] = m
	}
	type schema struct {
		Type       string         `json:"type"`
		Properties map[string]any `json:"properties"`
		Required   []string       `json:"required,omitempty"`
	}
	var annotations map[string]any
	if t.UserOnly {
		annotations = map[string]any{"audience": []string{"user"}}
	}
	return encode(struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		InputSchema schema         `json:"inputSchema"`
		Annotations map[string]any `json:"annotations,omitempty"`
	}{t.Name, t.Description, schema{"object", props, required}, annotations})
}

// list paginates as McpServer::GetToolsList: the cursor is the name of the
// first tool of the next page and a reply stays within 8000 bytes.
func (s *mcpServer) list(r mcpRequest, cursor string, withUser bool) []byte {
	envelope := len(s.resultPrefix(r)) + 2
	suffix := "]"
	if r.modern {
		suffix = `],"ttlMs":60000,"cacheScope":"private"`
	}
	i := 0
	if cursor != "" {
		for i < len(s.tools) && s.tools[i].Name != cursor {
			i++
		}
		if i == len(s.tools) {
			return mcpError(r, -32602, "Invalid cursor", "")
		}
	}
	visible := func(i int) int {
		for i < len(s.tools) && !withUser && s.tools[i].UserOnly {
			i++
		}
		return i
	}
	out := `{"tools":[`
	next := ""
	added := false
	for i = visible(i); i < len(s.tools); {
		j := visible(i + 1)
		tool := toolJSON(s.tools[i])
		reserved := 0
		if j < len(s.tools) {
			reserved = len(encode(s.tools[j].Name)) + 14
		}
		if len(out)+len(tool)+len(suffix)+reserved+envelope+2 > mcpMaxToolsReply {
			if !added {
				return mcpError(r, -32603, "Tool definition exceeds payload limit", "")
			}
			next = string(encode(s.tools[i].Name))
			break
		}
		if added {
			out += ","
		}
		out += string(tool)
		added = true
		i = j
	}
	out += suffix
	if next != "" {
		out += `,"nextCursor":` + next
	}
	return s.result(r, out+"}")
}

// argument converts one supplied value; a non-empty message is the error.
func argument(p Property, raw json.RawMessage, modern bool) (any, string) {
	var value any
	switch p.Type {
	case TypeBoolean:
		if b, ok := isBool(raw); ok {
			value = b
		}
	case TypeInteger:
		f, ok := asNumber(raw)
		if ok && (!modern || (math.Trunc(f) == f && f >= math.MinInt32 && f <= math.MaxInt32)) {
			value = valueInt(f)
		}
	case TypeNumber:
		if f, ok := asNumber(raw); ok {
			value = f
		}
	case TypeString:
		if v, ok := asString(raw); ok {
			value = v
		}
	}
	if value == nil {
		return nil, "Invalid type for argument: " + p.Name
	}
	var n float64
	switch v := value.(type) {
	case int:
		n = float64(v)
	case float64:
		n = v
	default:
		return value, ""
	}
	format := func(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }
	if p.Min != nil && n < *p.Min {
		return nil, fmt.Sprintf("Property '%s': value %s is below minimum %s", p.Name, format(n), format(*p.Min))
	}
	if p.Max != nil && n > *p.Max {
		return nil, fmt.Sprintf("Property '%s': value %s exceeds maximum %s", p.Name, format(n), format(*p.Max))
	}
	return value, ""
}

func (s *mcpServer) call(r mcpRequest, params object) []byte {
	name, nameOK := asString(params["name"])
	argsRaw, hasArgs := params["arguments"]
	args, argsOK := asObject(argsRaw)
	if !nameOK || (hasArgs && !argsOK) {
		return mcpError(r, -32602, "Invalid tool name or arguments", "")
	}
	var tool *Tool
	for i := range s.tools {
		if s.tools[i].Name == name {
			tool = &s.tools[i]
			break
		}
	}
	if tool == nil {
		return mcpError(r, -32602, "Unknown tool: "+name, "")
	}
	values := map[string]any{}
	for _, p := range tool.Properties {
		if raw := member(args, p.Name); raw != nil {
			v, msg := argument(p, raw, r.modern)
			if msg != "" {
				return mcpError(r, -32602, msg, "")
			}
			values[p.Name] = v
		} else if p.Default != nil {
			values[p.Name] = p.Default
		} else {
			return mcpError(r, -32602, "Missing required argument: "+p.Name, "")
		}
	}
	type content struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	result, err := tool.Call(values)
	if err != nil {
		if r.modern {
			return s.result(r, string(encode(struct {
				IsError bool      `json:"isError"`
				Content []content `json:"content"`
			}{true, []content{{"text", err.Error()}}})))
		}
		return mcpError(r, -32603, err.Error(), "")
	}
	var text string
	switch v := result.(type) {
	case string:
		text = v
	case bool:
		text = strconv.FormatBool(v)
	case int:
		text = strconv.Itoa(v)
	default:
		text = string(encode(v))
	}
	return s.result(r, string(encode(struct {
		Content []content `json:"content"`
		IsError bool      `json:"isError"`
	}{[]content{{"text", text}}, false})))
}
