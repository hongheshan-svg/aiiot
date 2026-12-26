// Package apitest holds what the API tests share: the two contracts, a checker
// that compares every response with them, and a server with its accounts.
package apitest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

// Contract is one OpenAPI 3.1 document of api/openapi.
type Contract struct {
	// Base is the path the API is mounted on.
	Base string
	doc  map[string]any

	mu       sync.Mutex
	compiler *jsonschema.Compiler
	covered  map[string]bool
}

var (
	// App and Admin load the two contracts once.
	App   = sync.OnceValues(func() (*Contract, error) { return load("app-v1.yaml", "/api/app/v1") })
	Admin = sync.OnceValues(func() (*Contract, error) { return load("admin-v1.yaml", "/api/admin/v1") })
)

func load(name, base string) (*Contract, error) {
	_, file, _, _ := runtime.Caller(0)
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "api", "openapi", name))
	if err != nil {
		return nil, err
	}
	var y map[string]any
	if err := yaml.Unmarshal(raw, &y); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	asJSON, err := json.Marshal(y)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(asJSON))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	doc := v.(map[string]any)
	closeObjects(doc)
	c := &Contract{Base: base, doc: doc, compiler: jsonschema.NewCompiler(), covered: map[string]bool{}}
	c.compiler.AssertFormat()
	return c, c.compiler.AddResource("mem:///contract.json", doc)
}

// closeObjects refuses undocumented members, which clients would ignore but the
// server must not send. Schemas that are combined with allOf are left open.
func closeObjects(doc map[string]any) {
	schemas := dig(doc, "components", "schemas")
	combined := map[string]bool{}
	for _, s := range schemas {
		all, _ := s.(map[string]any)["allOf"].([]any)
		for _, part := range all {
			if ref, ok := part.(map[string]any)["$ref"].(string); ok {
				combined[ref[strings.LastIndexByte(ref, '/')+1:]] = true
			}
		}
	}
	for name, s := range schemas {
		m := s.(map[string]any)
		if _, ok := m["properties"]; ok && !combined[name] && m["additionalProperties"] == nil {
			m["additionalProperties"] = false
		}
	}
}

func dig(m map[string]any, keys ...string) map[string]any {
	for _, k := range keys {
		m, _ = m[k].(map[string]any)
	}
	return m
}

var methods = []string{"get", "put", "post", "delete", "patch"}

// Operations lists the operations as "METHOD /path".
func (c *Contract) Operations() []string {
	var out []string
	for path, item := range dig(c.doc, "paths") {
		for _, m := range methods {
			if _, ok := item.(map[string]any)[m]; ok {
				out = append(out, strings.ToUpper(m)+" "+path)
			}
		}
	}
	slices.Sort(out)
	return out
}

// ErrorCodes lists the values of the ErrorCode schema.
func (c *Contract) ErrorCodes() []string {
	var out []string
	for _, v := range dig(c.doc, "components", "schemas", "ErrorCode")["enum"].([]any) {
		out = append(out, v.(string))
	}
	return out
}

// Statuses lists the statuses an operation documents.
func (c *Contract) Statuses(operation string) []int {
	method, path, _ := strings.Cut(operation, " ")
	var out []int
	for k := range dig(c.doc, "paths", path, strings.ToLower(method), "responses") {
		n, _ := strconv.Atoi(k)
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

// Reset forgets which responses have been checked.
func (c *Contract) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.covered = map[string]bool{}
}

// Covered reports whether a response with this status has been checked.
func (c *Contract) Covered(operation string, status int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.covered[operation+" "+strconv.Itoa(status)]
}

// find returns the path template that a request path matches. A literal segment
// wins over a parameter.
func (c *Contract) find(method, path string) string {
	best, literals := "", -1
	want := strings.Split(path, "/")
	for template, item := range dig(c.doc, "paths") {
		if _, ok := item.(map[string]any)[strings.ToLower(method)]; !ok {
			continue
		}
		parts := strings.Split(template, "/")
		if len(parts) != len(want) {
			continue
		}
		n, ok := 0, true
		for i, p := range parts {
			switch {
			case strings.HasPrefix(p, "{"):
			case p == want[i]:
				n++
			default:
				ok = false
			}
		}
		if ok && n > literals {
			best, literals = template, n
		}
	}
	return best
}

func escape(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}

// Check fails the test when a response does not match the operation of the
// request: an undocumented status or error code, a wrong content type, a body
// that does not fit its schema. path is relative to Base; one the contract does
// not have is ignored.
func (c *Contract) Check(t testing.TB, method, path string, status int, header http.Header, body []byte) {
	t.Helper()
	template := c.find(method, path)
	if template == "" {
		return
	}
	name := method + " " + template
	op := dig(c.doc, "paths", template, strings.ToLower(method))
	code := strconv.Itoa(status)
	response := dig(op, "responses", code)
	require.NotNil(t, response, "%s: status %d is not in the contract: %s", name, status, body)
	pointer := "#/paths/" + escape(template) + "/" + strings.ToLower(method) + "/responses/" + code
	if ref, ok := response["$ref"].(string); ok {
		pointer = ref
		response = dig(c.doc, "components", "responses", ref[strings.LastIndexByte(ref, '/')+1:])
		require.NotNil(t, response, "%s: %s is missing", name, ref)
	}
	content := dig(response, "content")
	if content == nil {
		require.Empty(t, body, "%s %d: no body is documented", name, status)
	} else {
		media := header.Get("Content-Type")
		require.Contains(t, content, media, "%s %d: content type", name, status)
		if media == "text/event-stream" {
			c.validateEvents(t, name, body)
		} else {
			c.validate(t, fmt.Sprintf("%s %d", name, status), pointer+"/content/"+escape(media)+"/schema", body)
		}
	}
	if status >= 400 {
		var problem struct {
			Code   string `json:"code"`
			Status int    `json:"status"`
		}
		require.NoError(t, json.Unmarshal(body, &problem))
		require.Equal(t, status, problem.Status, "%s: status in the problem", name)
		listed, _ := dig(op, "x-error-codes")[code].([]any)
		require.Contains(t, listed, any(problem.Code), "%s %d: code is not in x-error-codes", name, status)
		if status == http.StatusTooManyRequests {
			require.NotEmpty(t, header.Get("Retry-After"), "%s: Retry-After", name)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.covered[name+" "+code] = true
}

func (c *Contract) validate(t testing.TB, what, pointer string, body []byte) {
	t.Helper()
	c.mu.Lock()
	schema, err := c.compiler.Compile("mem:///contract.json" + pointer)
	c.mu.Unlock()
	require.NoError(t, err, "%s: compile the schema", what)
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(body))
	require.NoError(t, err, "%s: %s", what, body)
	require.NoError(t, schema.Validate(v), "%s: %s", what, body)
}

// eventSchemas name the schema of the data of each server-sent event.
var eventSchemas = map[string]string{
	"watching": "DeviceMessageWatching", "entries": "DeviceMessages",
	"skipped": "DeviceMessagesSkipped", "end": "DeviceMessagesEnd",
}

func (c *Contract) validateEvents(t testing.TB, name string, body []byte) {
	t.Helper()
	for _, block := range bytes.Split(body, []byte("\n\n")) {
		var event string
		for _, line := range bytes.Split(block, []byte("\n")) {
			if v, ok := bytes.CutPrefix(line, []byte("event: ")); ok {
				event = string(v)
			}
			if v, ok := bytes.CutPrefix(line, []byte("data: ")); ok {
				require.Contains(t, eventSchemas, event, "%s: unknown event", name)
				c.validate(t, name+" "+event, "#/components/schemas/"+eventSchemas[event], v)
			}
		}
	}
}
