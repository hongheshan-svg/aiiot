package xiaozhi

// Every field of the protocol reference is either shown on purpose or hidden on
// purpose. One that is neither fails here, so that a new one cannot slip
// through unconsidered.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/tap"
)

const reference = "../../../../docs/reference/xiaozhi-esp32/"

var (
	jsonBlock   = regexp.MustCompile("(?s)```jsonc?\n(.*?)```")
	jsonComment = regexp.MustCompile(`(?m)/\*.*?\*/|(^|[\s,{\[])//.*$`)
)

// examples returns the JSON objects of a document of the reference.
func examples(t *testing.T, name string) (out []map[string]any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(reference, "docs", name))
	require.NoError(t, err)
	for _, block := range jsonBlock.FindAllStringSubmatch(string(data), -1) {
		var v map[string]any
		require.NoError(t, json.Unmarshal([]byte(jsonComment.ReplaceAllString(block[1], "$1")), &v), "%s: %s", name, block[1])
		out = append(out, v)
	}
	require.NotEmpty(t, out, name)
	return out
}

// ruleOf is the rule that an example is shown by.
func ruleOf(v map[string]any) (tap.Rule, bool) {
	if name, ok := v["type"].(string); ok {
		m, known := messages[name]
		if payload, isMap := v["payload"].(map[string]any); name == "mcp" && isMap {
			m.fields = map[string]tap.Rule{"payload": tap.MCPRule(payload, &tap.Tools{})}
		}
		return m.rule(), known
	}
	has := func(names ...string) bool {
		for _, n := range names {
			if _, ok := v[n]; ok {
				return true
			}
		}
		return false
	}
	switch {
	case has("jsonrpc"):
		return tap.MCPRule(v, &tap.Tools{}), true
	case has("algorithm", "hmac"):
		return activateBody, true
	case has("application"):
		return checkInBody, true
	case has("activation", "firmware", "websocket", "mqtt", "server_time", "message"):
		return checkInAnswer, true
	}
	return tap.Rule{}, false
}

func TestEveryFieldOfTheReferenceIsConsidered(t *testing.T) {
	// Not a message between a device and the platform: what another service
	// sends a vendor's server to have a device notified, and its answer.
	elsewhere := func(v map[string]any) bool { return v["clientId"] != nil || v["success"] != nil }
	for _, name := range []string{"websocket.md", "mqtt-udp.md", "mqtt-udp-probe.md", "mcp-protocol.md", "ota.md", "notify.md", "glyph-push.md"} {
		for _, v := range examples(t, name) {
			if len(v) == 0 || elsewhere(v) {
				continue
			}
			rule, ok := ruleOf(v)
			require.True(t, ok, "%s: no rule for %v", name, v)
			require.Empty(t, rule.Uncovered(v), "%s: neither shown nor hidden on purpose, of %v", name, v)
		}
	}
}

// The firmware itself: what it looks for in the messages it receives.
func TestEveryFieldTheFirmwareReadsIsConsidered(t *testing.T) {
	source, err := os.ReadFile(filepath.Join(reference, "main", "application.cc"))
	require.NoError(t, err)
	types := regexp.MustCompile(`strcmp\(type->valuestring, "([a-z_]+)"\)`).FindAllStringSubmatch(string(source), -1)
	require.NotEmpty(t, types)
	for _, m := range types {
		require.Contains(t, messages, m[1])
	}
	for _, f := range regexp.MustCompile(`cJSON_GetObjectItem\((?:root|item), "([a-z_]+)"\)`).FindAllStringSubmatch(string(source), -1) {
		found := f[1] == "type"
		for _, m := range messages {
			field := map[string]any{f[1]: 1}
			found = found || len(m.rule().Uncovered(field)) == 0 ||
				len(m.rule().Uncovered(map[string]any{"subtitles": []any{field}})) == 0
		}
		require.True(t, found, "the firmware reads %q", f[1])
	}
}

// The protocol code of the firmware: what it reads and writes, whichever way.
func TestEveryFieldOfTheFirmwareProtocolsIsConsidered(t *testing.T) {
	// The variables that hold a part of a message, and where that part is.
	parts := map[string][]string{
		"root": nil, "features": {"features"}, "audio_params": {"audio_params"}, "font": {"text_font"}, "udp": {"udp"},
		// text_glyph_payload.cc: the glyphs that a tts message pushes.
		"payload": {"glyph_push"}, "item": {"glyph_push"},
	}
	files, err := filepath.Glob(filepath.Join(reference, "main", "protocols", "*.cc"))
	require.NoError(t, err)
	require.NotEmpty(t, files)
	access := regexp.MustCompile(`cJSON_(?:GetObjectItem\w*|Add\w+ToObject)\(\s*(\w+),\s*"(\w+)"`)
	// Messages that are written as text.
	written := regexp.MustCompile(`\\"(\w+)\\":`)
	considered := func(path []string) bool {
		var v any = 1
		for i := len(path) - 1; i >= 0; i-- {
			v = map[string]any{path[i]: v}
		}
		field := v.(map[string]any)
		for _, m := range messages {
			if len(m.rule().Uncovered(field)) == 0 {
				return true
			}
		}
		return false
	}
	seen := 0
	for _, file := range files {
		source, err := os.ReadFile(file)
		require.NoError(t, err)
		for _, f := range access.FindAllStringSubmatch(string(source), -1) {
			part, known := parts[f[1]]
			require.True(t, known, "%s: where in a message is %q, which holds %q?", file, f[1], f[2])
			require.True(t, considered(append(append([]string{}, part...), f[2])), "%s: %s of %s", file, f[2], f[1])
			seen++
		}
		for _, f := range written.FindAllStringSubmatch(string(source), -1) {
			require.True(t, considered([]string{f[1]}), "%s: %s", file, f[1])
			seen++
		}
		for _, f := range regexp.MustCompile(`strcmp\(type->valuestring, "(\w+)"\)`).FindAllStringSubmatch(string(source), -1) {
			require.Contains(t, messages, f[1], file)
		}
	}
	require.Greater(t, seen, 50)
}
