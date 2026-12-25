package sim

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const modernMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`

func TestMCP(t *testing.T) {
	d := newTestDevice(t, Config{OTAURL: "http://example.invalid/", Tools: []Tool{{
		Name: "self.test.fail", Call: func(map[string]any) (any, error) { return nil, errors.New("boom") },
	}}})
	call := func(req string) string { return string(d.mcp.handle([]byte(req))) }
	serverInfo := `{"name":"aiiot-sim","version":"` + DefaultVersion + `"}`

	require.JSONEq(t, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2024-11-05","capabilities":{"tools":{}},"serverInfo":`+serverInfo+`}}`,
		call(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"capabilities":{}}}`))
	require.Empty(t, call(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	require.Empty(t, call(`{"jsonrpc":"2.0","id":2,"method":"notifications/initialized"}`))

	require.JSONEq(t, `{"jsonrpc":"2.0","id":10000,"result":{"resultType":"complete",
		"_meta":{"io.modelcontextprotocol/serverInfo":`+serverInfo+`},
		"supportedVersions":["2026-07-28","2024-11-05"],"capabilities":{"tools":{}},"ttlMs":60000,"cacheScope":"private"}}`,
		call(`{"jsonrpc":"2.0","id":10000,"method":"server/discover","params":{`+modernMeta+`}}`))

	// Listing hides user-only tools unless asked.
	list := call(`{"jsonrpc":"2.0","id":"list-1","method":"tools/list","params":{"cursor":""}}`)
	require.Contains(t, list, `"id":"list-1"`)
	require.Contains(t, list, `"self.get_device_status"`)
	require.Contains(t, list, `"inputSchema":{"type":"object","properties":{"volume":{"maximum":100,"minimum":0,"type":"integer"}},"required":["volume"]}`)
	require.NotContains(t, list, "self.reboot")
	require.Contains(t, call(`{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{"withUserTools":true}}`),
		`"annotations":{"audience":["user"]}`)

	require.JSONEq(t, `{"jsonrpc":"2.0","id":4,"result":{"content":[{"type":"text","text":"true"}],"isError":false}}`,
		call(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"self.audio_speaker.set_volume","arguments":{"volume":30}}}`))
	require.Equal(t, 30, d.Status().Volume)
	status := call(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"self.get_device_status","arguments":{}}}`)
	require.Contains(t, status, `\"audio_speaker\":{\"volume\":30}`)

	modern := call(`{"jsonrpc":"2.0","id":"v","method":"tools/call","params":{"name":"self.audio_speaker.set_volume","arguments":{"volume":50},` + modernMeta + `}}`)
	require.Contains(t, modern, `"resultType":"complete"`)
	require.Contains(t, modern, `"isError":false`)

	for req, want := range map[string]string{
		`{"jsonrpc":"1.0","id":1,"method":"x"}`:                                                                                                                                           `-32600,"message":"Invalid Request"`,
		`{"jsonrpc":"2.0","id":1.5,"method":"x"}`:                                                                                                                                         `-32600,"message":"Invalid request ID"`,
		`{"jsonrpc":"2.0","id":1,"method":"resources/list"}`:                                                                                                                              `-32601,"message":"Method not implemented: resources/list"`,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{` + modernMeta + `}}`:                                                                                                    `-32601`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":[]}`:                                                                                                                      `-32602,"message":"Invalid params"`,
		`{"jsonrpc":"2.0","id":1,"method":"server/discover"}`:                                                                                                                             `Missing or invalid MCP request metadata`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"cursor":"nope"}}`:                                                                                                       `Invalid cursor`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"self.nope"}}`:                                                                                                    `-32602,"message":"Unknown tool: self.nope"`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{}}`:                                                                                                                      `Invalid tool name or arguments`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"self.test.fail"}}`:                                                                                               `-32603,"message":"boom"`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"self.audio_speaker.set_volume"}}`:                                                                                `Missing required argument: volume`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"self.audio_speaker.set_volume","arguments":{"volume":"9"}}}`:                                                     `Invalid type for argument: volume`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"self.audio_speaker.set_volume","arguments":{"volume":101}}}`:                                                     `Property 'volume': value 101 exceeds maximum 100`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"self.audio_speaker.set_volume","arguments":{"volume":1.5},` + modernMeta + `}}`:                                  `Invalid type for argument: volume`,
		`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2099-01-01","io.modelcontextprotocol/clientCapabilities":{}}}}`: `"code":-32022,"message":"Unsupported protocol version","data":{"supported":["2026-07-28","2024-11-05"],"requested":"2099-01-01"}`,
	} {
		require.Contains(t, call(req), want, req)
	}
	require.Contains(t, call(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"self.test.fail",`+modernMeta+`}}`),
		`"isError":true,"content":[{"type":"text","text":"boom"}]`)
}

func TestMCPPagination(t *testing.T) {
	var tools []Tool
	for i := range 20 {
		tools = append(tools, Tool{Name: fmt.Sprintf("self.test.t%02d", i), Description: strings.Repeat("d", 900)})
	}
	d := newTestDevice(t, Config{OTAURL: "http://example.invalid/", Tools: tools})
	var names []string
	cursor, pages := "", 0
	for {
		reply := d.mcp.handle(fmt.Appendf(nil, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"cursor":%q,%s}}`, cursor, modernMeta))
		require.LessOrEqual(t, len(reply), 8000)
		var page struct {
			Result struct {
				Tools      []struct{ Name string }
				NextCursor string
			}
		}
		require.NoError(t, json.Unmarshal(reply, &page))
		for _, tool := range page.Result.Tools {
			names = append(names, tool.Name)
		}
		pages++
		if cursor = page.Result.NextCursor; cursor == "" {
			break
		}
	}
	require.Len(t, names, 22) // two built-in visible tools
	require.Greater(t, pages, 1)

	d = newTestDevice(t, Config{OTAURL: "http://example.invalid/",
		Tools: []Tool{{Name: "self.big", Description: strings.Repeat("d", 8000)}}})
	require.Contains(t, string(d.mcp.handle([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"cursor":"self.big"}}`))),
		"exceeds payload limit")
}

func TestMCPOverWebSocket(t *testing.T) {
	m := newMock(t)
	m.helloExtra = func(send func(any)) {
		for _, p := range []string{
			`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
			`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
			`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"self.audio_speaker.set_volume","arguments":{"volume":11}}}`,
		} {
			send(map[string]any{"session_id": "s1", "type": "mcp", "payload": json.RawMessage(p)})
		}
	}
	sc := Scenario{Linger: 300 * time.Millisecond}
	d := newTestDevice(t, Config{OTAURL: m.otaURL(), Scenario: sc})
	require.NoError(t, d.Run(t.Context()).Err)
	require.Equal(t, 11, d.Status().Volume)
	replies := m.recorded("mcp")
	require.Len(t, replies, 3)
	for i, r := range replies {
		require.Equal(t, "s1", r["session_id"])
		require.EqualValues(t, i+1, r["payload"].(map[string]any)["id"])
		require.Contains(t, r["payload"], "result")
	}
}
