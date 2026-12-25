package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/version"
)

// protocolVersion is the revision of MCP that every firmware speaks. Newer ones
// answer it too.
const protocolVersion = "2024-11-05"

// Limits on what a device may make the platform keep.
const (
	maxPages       = 32
	maxTools       = 128
	maxName        = 128
	maxDescription = 4 << 10
)

// attempts is how often the discovery is tried in a session. It only reads, so
// it may be repeated, for a device that was still starting. A tool call never
// is.
const attempts = 2

// message is a JSON-RPC message from the device.
type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

// rpcError is the refusal of a request by the device.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("mcp: error %d: %s", e.Code, e.Message) }

// request sends a request and waits for the reply with its id. The error is an
// *rpcError if the device refused.
func (h *handler) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	reply := make(chan message, 1)
	h.mu.Lock()
	h.lastID++
	id := h.lastID // a number: older firmware ignores requests with a string
	h.pending[id] = reply
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.pending, id)
		h.mu.Unlock()
	}()
	// Whoever asked may have changed their mind while waiting for something else.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := h.send(id, method, params); err != nil {
		return nil, err
	}
	select {
	case m := <-reply:
		if m.Error != nil {
			return nil, m.Error
		}
		return m.Result, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// send sends a request, or a notification if id is zero.
func (h *handler) send(id int64, method string, params any) error {
	payload, err := json.Marshal(struct {
		Version string `json:"jsonrpc"`
		ID      int64  `json:"id,omitempty"`
		Method  string `json:"method"`
		Params  any    `json:"params,omitempty"`
	}{"2.0", id, method, params})
	if err != nil {
		return fmt.Errorf("mcp: %w", err)
	}
	return h.s.Send(core.MCP{Payload: payload})
}

// receive hands a reply to the request that waits for it. Late replies, and
// requests of the device, which the platform offers nothing for, are dropped.
func (h *handler) receive(payload json.RawMessage) {
	var m message
	var id int64
	if json.Unmarshal(payload, &m) != nil || m.Method != "" || json.Unmarshal(m.ID, &id) != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if reply, ok := h.pending[id]; ok {
		delete(h.pending, id)
		reply <- m // has room for the one reply
	}
}

// ask is request with the capability's own time limit.
func (h *handler) ask(method string, params any) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(h.ctx, h.c.opts.RequestTimeout)
	defer cancel()
	return h.request(ctx, method, params)
}

// discover asks the device for its tools, as services. core.ErrUnsupported means
// that the device has no MCP, or no tools.
func (h *handler) discover() (list []core.ServiceSpec, err error) {
	for range attempts {
		list, err = h.list()
		if !errors.Is(err, context.DeadlineExceeded) || h.ctx.Err() != nil {
			break
		}
	}
	if refused, ok := errors.AsType[*rpcError](err); ok && refused.Code == codeNoMethod {
		return nil, fmt.Errorf("%w: %w", core.ErrUnsupported, err)
	}
	return list, err
}

// codeNoMethod is the JSON-RPC code of a method that the device does not have.
const codeNoMethod = -32601

func (h *handler) list() ([]core.ServiceSpec, error) {
	// Nothing about the platform but its name: the link may not be encrypted.
	_, err := h.ask("initialize", map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    struct{}{},
		"clientInfo":      map[string]string{"name": "aiiot", "version": version.Version},
	})
	if err != nil {
		return nil, fmt.Errorf("initialize: %w", err)
	}
	if err := h.send(0, "notifications/initialized", nil); err != nil {
		return nil, err
	}
	out := []core.ServiceSpec{}
	cursor := ""
	seen := map[string]bool{}
	skipped, excess := 0, 0
	var example string // the first that was skipped
	var why error
	finish := func() ([]core.ServiceSpec, error) {
		if skipped+excess > 0 {
			h.s.Log().Warn("some tools of the device are left out", "unusable", skipped, "too_many", excess,
				"kept", len(out), "example", example, "error", why)
		}
		return out, nil
	}
	for range maxPages {
		raw, err := h.ask("tools/list", map[string]any{"cursor": cursor, "withUserTools": true})
		if err != nil {
			return nil, fmt.Errorf("tools/list: %w", err)
		}
		var page struct {
			Tools []tool `json:"tools"`
			Next  string `json:"nextCursor"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return nil, fmt.Errorf("tools/list: %w", err)
		}
		for _, t := range page.Tools {
			s, err := t.service()
			if err != nil {
				if skipped++; why == nil {
					example, why = truncate(t.Name, maxName), err
				}
				continue
			}
			if slices.ContainsFunc(out, func(o core.ServiceSpec) bool { return o.ID == s.ID }) {
				continue
			}
			if len(out) == maxTools {
				excess++
				continue
			}
			out = append(out, s)
		}
		if page.Next == "" {
			return finish()
		}
		if seen[page.Next] {
			return nil, errors.New("tools/list: the cursor repeats")
		}
		seen[page.Next] = true
		cursor = page.Next
	}
	return nil, errors.New("tools/list: too many pages")
}

// tool is an entry of tools/list.
type tool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Annotations struct {
		Audience []string `json:"audience"`
	} `json:"annotations"`
}

// service translates a tool.
func (t tool) service() (core.ServiceSpec, error) {
	if t.Name == "" || len(t.Name) > maxName || !utf8.ValidString(t.Name) || strings.ContainsFunc(t.Name, unicode.IsControl) {
		return core.ServiceSpec{}, errors.New("its name is not usable")
	}
	schema := json.RawMessage(nil)
	if len(t.InputSchema) > 0 && string(t.InputSchema) != "null" {
		clean, err := device.CleanJSON(t.InputSchema)
		if err != nil {
			return core.ServiceSpec{}, fmt.Errorf("its input schema is not usable: %w", err)
		}
		if err := device.CheckDeviceSchema(clean); err != nil {
			return core.ServiceSpec{}, err
		}
		schema = clean
	}
	schema, ok := device.ObjectSchema(schema)
	if !ok {
		return core.ServiceSpec{}, errors.New("its input schema is not one of an object")
	}
	return core.ServiceSpec{
		ID: t.Name, Name: truncate(t.Title, maxName), Source: core.SourceMCP,
		Description: truncate(t.Description, maxDescription), InputSchema: schema,
		// For the user, and not for the assistant.
		UserOnly: len(t.Annotations.Audience) > 0 && !slices.Contains(t.Annotations.Audience, "assistant"),
	}, nil
}

// truncate makes a text of the device fit to be stored.
func truncate(s string, limit int) string {
	s = device.CleanText(s)
	if len(s) > limit {
		s = strings.ToValidUTF8(s[:limit], "")
	}
	return s
}

// result translates the result of tools/call. The text of a tool is taken as
// JSON if it is JSON, because devices answer with numbers, booleans and objects
// written as text; otherwise it is a string. Pictures are not passed on.
func result(raw json.RawMessage) (value json.RawMessage, failed bool, err error) {
	var r struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, false, fmt.Errorf("mcp: tools/call: %w", err)
	}
	texts := make([]string, 0, len(r.Content))
	for _, c := range r.Content {
		if c.Type != "text" {
			c.Text = "[" + truncate(c.Type, 32) + "]"
		}
		texts = append(texts, c.Text)
	}
	text := strings.Join(texts, "\n")
	if clean, err := device.CleanJSON(json.RawMessage(text)); err == nil {
		return clean, r.IsError, nil
	}
	value, err = json.Marshal(device.CleanText(text))
	return value, r.IsError, err
}
