package anthropic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
)

const testKey = "test-key-not-real"

type seen struct {
	Header http.Header
	Path   string
	Body   map[string]any
}

type server struct {
	URL      string
	mu       sync.Mutex
	requests []seen
}

// serve starts a server that answers the nth request with the nth handler.
func serve(t *testing.T, handlers ...http.HandlerFunc) *server {
	t.Helper()
	s := &server{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		s.mu.Lock()
		s.requests = append(s.requests, seen{Header: r.Header.Clone(), Path: r.URL.Path, Body: body})
		n := len(s.requests) - 1
		s.mu.Unlock()
		if n >= len(handlers) {
			http.Error(w, "unexpected request", http.StatusTeapot)
			return
		}
		handlers[n](w, r)
	}))
	t.Cleanup(ts.Close)
	s.URL = ts.URL
	return s
}

func (s *server) request(i int) seen {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests[i]
}

func newProvider(t *testing.T, s *server, edit ...func(*Config)) *Provider {
	t.Helper()
	cfg := Config{APIKey: testKey, BaseURL: s.URL, Egress: egress.AllowingPrivate()}
	for _, f := range edit {
		f(&cfg)
	}
	p, err := New(cfg, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	return p
}

// event writes one server-sent event in the documented format.
func event(w http.ResponseWriter, data string) {
	var head struct{ Type string }
	if err := json.Unmarshal([]byte(data), &head); err != nil {
		panic(err)
	}
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", head.Type, data)
	w.(http.Flusher).Flush()
}

func stream(events ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, e := range events {
			event(w, e)
		}
	}
}

const (
	start = `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-6","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":25,"cache_read_input_tokens":5,"cache_creation_input_tokens":0,"output_tokens":1}}}`
	ping  = `{"type":"ping"}`
	stop  = `{"type":"message_stop"}`
)

func blockStart(i int, block string) string {
	return fmt.Sprintf(`{"type":"content_block_start","index":%d,"content_block":%s}`, i, block)
}

func blockDelta(i int, delta string) string {
	return fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":%s}`, i, delta)
}

func blockStop(i int) string { return fmt.Sprintf(`{"type":"content_block_stop","index":%d}`, i) }

func ended(reason string) string {
	return fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%q,"stop_sequence":null},"usage":{"output_tokens":15}}`, reason)
}

func textBlock(i int, deltas ...string) []string {
	out := []string{blockStart(i, `{"type":"text","text":""}`)}
	for _, d := range deltas {
		out = append(out, blockDelta(i, fmt.Sprintf(`{"type":"text_delta","text":%q}`, d)))
	}
	return append(out, blockStop(i))
}

func seq(parts ...any) []string {
	var out []string
	for _, p := range parts {
		switch v := p.(type) {
		case string:
			out = append(out, v)
		case []string:
			out = append(out, v...)
		}
	}
	return out
}

func collect(into *[]string) func(string) error {
	return func(d string) error { *into = append(*into, d); return nil }
}

func ask(text string) llm.Request {
	return llm.Request{System: "You are a friendly toy.", Messages: []llm.Message{{Role: llm.RoleUser, Text: text}}}
}

func TestPlainTextAndRequestShape(t *testing.T) {
	s := serve(t, stream(seq(start, textBlock(0, "Hello", " there!"), ping, ended("end_turn"), stop)...))
	var got []string
	req := ask("hi")
	req.Messages = []llm.Message{
		{Role: llm.RoleUser, Text: "earlier"},
		{Role: llm.RoleAssistant, Text: "reply"},
		{Role: llm.RoleAssistant}, // a stored turn with no text is skipped
		{Role: llm.RoleUser, Text: "hi"},
	}
	resp, err := newProvider(t, s).Stream(context.Background(), req, collect(&got))
	require.NoError(t, err)
	require.Equal(t, []string{"Hello", " there!"}, got)
	require.Equal(t, "Hello there!", resp.Message.Text)
	require.Equal(t, llm.StopEnd, resp.StopReason)
	require.Nil(t, resp.Message.Replay)
	require.Equal(t, llm.Usage{InputTokens: 30, OutputTokens: 15, CacheReadTokens: 5}, resp.Usage)
	require.Equal(t, "claude-opus-5-6", resp.Model)

	r := s.request(0)
	require.Equal(t, "/v1/messages", r.Path)
	require.Equal(t, "Bearer "+testKey, r.Header.Get("Authorization"))
	require.Equal(t, "2026-10-21", r.Header.Get("Anthropic-Version"))
	require.Equal(t, "server-side-fallback-2026-07-01", r.Header.Get("Anthropic-Beta"))
	require.Equal(t, "claude-opus-5-6", r.Body["model"])
	require.EqualValues(t, DefaultMaxTokens, r.Body["max_tokens"])
	require.Equal(t, true, r.Body["stream"])
	require.Equal(t, "default", r.Body["fallbacks"])
	require.Equal(t, map[string]any{"effort": "low"}, r.Body["output_config"])
	for _, absent := range []string{"thinking", "temperature", "top_p", "top_k", "tool_choice", "tools"} {
		require.NotContains(t, r.Body, absent)
	}
	require.Len(t, r.Body["messages"], 3)
}

func TestModelDependentFields(t *testing.T) {
	off := false
	for _, tc := range []struct {
		name             string
		cfg              func(*Config)
		effort, fallback bool
	}{
		{"haiku 4.5", func(c *Config) { c.Model = "claude-haiku-4-5" }, false, false},
		{"opus 4.8", func(c *Config) { c.Model = "claude-opus-4-8" }, true, false},
		{"sonnet 5.6", func(c *Config) { c.Model = "claude-sonnet-5-6" }, true, true},
		{"switched off", func(c *Config) { c.Effort, c.Fallback = EffortNone, &off }, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := serve(t, stream(seq(start, textBlock(0, "ok"), ended("end_turn"), stop)...))
			req := ask("hi")
			req.MaxTokens = 99
			_, err := newProvider(t, s, tc.cfg).Stream(context.Background(), req, nil)
			require.NoError(t, err)
			r := s.request(0)
			require.EqualValues(t, 99, r.Body["max_tokens"])
			_, has := r.Body["output_config"]
			require.Equal(t, tc.effort, has)
			_, has = r.Body["fallbacks"]
			require.Equal(t, tc.fallback, has)
			require.Equal(t, tc.fallback, r.Header.Get("Anthropic-Beta") != "")
		})
	}
}

func TestToolLoop(t *testing.T) {
	first := seq(start,
		blockStart(0, `{"type":"thinking","thinking":"","signature":""}`),
		blockDelta(0, `{"type":"thinking_delta","thinking":""}`),
		blockDelta(0, `{"type":"signature_delta","signature":"sig-abc"}`),
		blockStop(0),
		blockStart(1, `{"type":"redacted_thinking","data":"opaque-data"}`),
		blockStop(1),
		textBlock(2, "Okay."),
		blockStart(3, `{"type":"tool_use","id":"toolu_1","name":"self_audio_speaker_set_volume","input":{}}`),
		blockDelta(3, `{"type":"input_json_delta","partial_json":""}`),
		blockDelta(3, `{"type":"input_json_delta","partial_json":"{\"volume\":"}`),
		blockDelta(3, `{"type":"input_json_delta","partial_json":" 60}"}`),
		blockStop(3),
		ended("tool_use"), stop)
	s := serve(t, stream(first...), stream(seq(start, textBlock(0, "Done!"), ended("end_turn"), stop)...))
	p := newProvider(t, s)

	req := ask("louder")
	req.Tools = []llm.Tool{{
		Name:        "self.audio_speaker.set_volume",
		Description: "Set the volume",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"volume":{"type":"integer","minimum":0,"maximum":100}},"required":["volume"]}`),
	}, {Name: "self.reboot"}}
	var got []string
	resp, err := p.Stream(context.Background(), req, collect(&got))
	require.NoError(t, err)
	require.Equal(t, []string{"Okay."}, got)
	require.Equal(t, llm.StopToolUse, resp.StopReason)
	require.Len(t, resp.Message.ToolCalls, 1)
	call := resp.Message.ToolCalls[0]
	require.Equal(t, "self.audio_speaker.set_volume", call.Name)
	require.Equal(t, "toolu_1", call.ID)
	require.JSONEq(t, `{"volume":60}`, string(call.Arguments))

	req.Messages = append(req.Messages, resp.Message, llm.Message{
		Role: llm.RoleTool, ToolResults: []llm.ToolResult{{CallID: call.ID, Content: "true"}},
	})
	resp, err = p.Stream(context.Background(), req, nil)
	require.NoError(t, err)
	require.Equal(t, "Done!", resp.Message.Text)

	before, after := s.request(0).Body, s.request(1).Body
	require.Equal(t, before["system"], after["system"])
	require.Equal(t, before["tools"], after["tools"])
	tools, err := json.Marshal(after["tools"])
	require.NoError(t, err)
	require.JSONEq(t, `[
		{"name":"self_audio_speaker_set_volume","description":"Set the volume","input_schema":{"type":"object","properties":{"volume":{"type":"integer","minimum":0,"maximum":100}},"required":["volume"]}},
		{"name":"self_reboot","input_schema":{"type":"object"}}]`, string(tools))
	messages, err := json.Marshal(after["messages"])
	require.NoError(t, err)
	require.JSONEq(t, `[
		{"role":"user","content":[{"type":"text","text":"louder"}]},
		{"role":"assistant","content":[
			{"type":"thinking","thinking":"","signature":"sig-abc"},
			{"type":"redacted_thinking","data":"opaque-data"},
			{"type":"text","text":"Okay."},
			{"type":"tool_use","id":"toolu_1","name":"self_audio_speaker_set_volume","input":{"volume":60}}]},
		{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_1","content":[{"type":"text","text":"true"}]}]}
	]`, string(messages))
}

func TestToolLoopWithoutReplay(t *testing.T) {
	s := serve(t, stream(seq(start, textBlock(0, "ok"), ended("end_turn"), stop)...))
	req := ask("x")
	req.Messages = append(req.Messages,
		llm.Message{Role: llm.RoleAssistant, Replay: "from another provider", ToolCalls: []llm.ToolCall{{ID: "c1", Name: "a.b"}}},
		llm.Message{Role: llm.RoleTool, ToolResults: []llm.ToolResult{{CallID: "c1", IsError: true}}})
	_, err := newProvider(t, s).Stream(context.Background(), req, nil)
	require.NoError(t, err)
	messages, err := json.Marshal(s.request(0).Body["messages"])
	require.NoError(t, err)
	require.JSONEq(t, `[
		{"role":"user","content":[{"type":"text","text":"x"}]},
		{"role":"assistant","content":[{"type":"tool_use","id":"c1","name":"a_b","input":{}}]},
		{"role":"user","content":[{"type":"tool_result","tool_use_id":"c1","is_error":true,"content":[{"type":"text","text":"error"}]}]}
	]`, string(messages))
}

func TestDeclined(t *testing.T) {
	refusal := `{"type":"message_delta","delta":{"stop_reason":"refusal","stop_sequence":null,"stop_details":{"type":"refusal","category":"cyber","explanation":"no"}},"usage":{"output_tokens":3}}`
	for name, events := range map[string][]string{
		"before output": seq(start, refusal, stop),
		"mid stream": seq(start, textBlock(0, "Well, "),
			blockStart(1, `{"type":"tool_use","id":"toolu_1","name":"x","input":{}}`), blockStop(1), refusal, stop),
	} {
		t.Run(name, func(t *testing.T) {
			s := serve(t, stream(events...))
			resp, err := newProvider(t, s).Stream(context.Background(), ask("x"), nil)
			require.NoError(t, err)
			require.Equal(t, llm.StopDeclined, resp.StopReason)
			require.Equal(t, "cyber", resp.DeclineReason)
			require.Empty(t, resp.Message.ToolCalls)
			require.Nil(t, resp.Message.Replay)
		})
	}
}

func TestLengthDropsToolCalls(t *testing.T) {
	s := serve(t, stream(seq(start,
		blockStart(0, `{"type":"tool_use","id":"toolu_1","name":"x","input":{}}`),
		blockDelta(0, `{"type":"input_json_delta","partial_json":"{\"a\":"}`),
		blockStop(0), ended("max_tokens"), stop)...))
	resp, err := newProvider(t, s).Stream(context.Background(), ask("x"), nil)
	require.NoError(t, err)
	require.Equal(t, llm.StopLength, resp.StopReason)
	require.Empty(t, resp.Message.ToolCalls)
}

// A model declines part way and the server-side fallback takes over: its
// reasoning and calls are neither run nor sent back, and both attempts are
// metered.
func TestMidStreamFallback(t *testing.T) {
	s := serve(t, stream(seq(start,
		blockStart(0, `{"type":"thinking","thinking":"","signature":""}`),
		blockDelta(0, `{"type":"signature_delta","signature":"sig-declined"}`), blockStop(0),
		textBlock(1, "Let me "),
		blockStart(2, `{"type":"fallback","from":{"model":"claude-opus-5-6"},"to":{"model":"claude-opus-4-8"},"trigger":{"type":"refusal","category":"cyber"}}`),
		blockStop(2),
		textBlock(3, "see."),
		blockStart(4, `{"type":"tool_use","id":"toolu_2","name":"x","input":{}}`), blockStop(4),
		`{"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null},"usage":{"input_tokens":40,"output_tokens":20,"iterations":[{"type":"message","model":"claude-opus-5-6","input_tokens":30,"output_tokens":7,"cache_read_input_tokens":0,"cache_creation_input_tokens":0},{"type":"fallback_message","model":"claude-opus-4-8","input_tokens":40,"output_tokens":20,"cache_read_input_tokens":0,"cache_creation_input_tokens":0}]}}`,
		stop)...), stream(seq(start, textBlock(0, "ok"), ended("end_turn"), stop)...))
	p := newProvider(t, s)
	req := ask("x")
	resp, err := p.Stream(context.Background(), req, nil)
	require.NoError(t, err)
	require.Equal(t, "Let me see.", resp.Message.Text)
	require.Equal(t, "claude-opus-4-8", resp.Model)
	require.Equal(t, llm.Usage{InputTokens: 70, OutputTokens: 27}, resp.Usage)

	req.Messages = append(req.Messages, resp.Message, llm.Message{Role: llm.RoleTool, ToolResults: []llm.ToolResult{{CallID: "toolu_2", Content: "1"}}})
	_, err = p.Stream(context.Background(), req, nil)
	require.NoError(t, err)
	raw, err := json.Marshal(s.request(1).Body["messages"])
	require.NoError(t, err)
	require.NotContains(t, string(raw), "sig-declined")
	require.Contains(t, string(raw), `"type":"fallback"`)
	require.Contains(t, string(raw), "toolu_2")
}

// hang sends some events and then waits for the client to go away.
func hang(gone chan<- struct{}, events ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		stream(events...)(w, r)
		<-r.Context().Done()
		close(gone)
	}
}

func opened() []string {
	return seq(start, blockStart(0, `{"type":"text","text":""}`), blockDelta(0, `{"type":"text_delta","text":"Once"}`))
}

func TestCancelMidStream(t *testing.T) {
	gone := make(chan struct{})
	s := serve(t, hang(gone, opened()...))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var got []string
	resp, err := newProvider(t, s).Stream(ctx, ask("story"), func(d string) error {
		got = append(got, d)
		cancel()
		return nil
	})
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, []string{"Once"}, got)
	require.Equal(t, int64(30), resp.Usage.InputTokens, "usage survives an interrupted turn")
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Fatal("the connection stayed open")
	}
}

func TestCallbackError(t *testing.T) {
	s := serve(t, stream(seq(start, textBlock(0, "a", "b"), ended("end_turn"), stop)...))
	boom := errors.New("boom")
	_, err := newProvider(t, s).Stream(context.Background(), ask("x"), func(string) error { return boom })
	require.Equal(t, boom, err)
}

func TestTimeouts(t *testing.T) {
	t.Run("stalled stream", func(t *testing.T) {
		s := serve(t, hang(make(chan struct{}), opened()...))
		p := newProvider(t, s, func(c *Config) { c.IdleTimeoutMS = 200 })
		_, err := p.Stream(context.Background(), ask("x"), nil)
		require.ErrorIs(t, err, provider.ErrTimeout)
	})
	t.Run("deadline", func(t *testing.T) {
		s := serve(t, hang(make(chan struct{}), opened()...))
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		_, err := newProvider(t, s).Stream(ctx, ask("x"), nil)
		require.ErrorIs(t, err, provider.ErrTimeout)
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})
}

func apiError(status int, typ, message, details string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"type":"error","error":{"type":%q,"message":%q%s},"request_id":"req_1"}`, typ, message, details)
	}
}

func TestErrors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		want    error
	}{
		{"401", apiError(401, "authentication_error", "bad "+testKey, ""), provider.ErrAuth},
		{"403", apiError(403, "permission_error", "no", ""), provider.ErrAuth},
		{"402", apiError(402, "billing_error", "pay", ""), provider.ErrRateLimited},
		{"429", apiError(429, "rate_limit_error", "slow down", ""), provider.ErrRateLimited},
		{"spend limit", apiError(400, "invalid_request_error", "limit", `,"details":{"error_code":"enforced_spend_limit_reached"}`), provider.ErrRateLimited},
		{"400", apiError(400, "invalid_request_error", "bad", ""), provider.ErrInvalidRequest},
		{"404", apiError(404, "not_found_error", "no model", ""), provider.ErrInvalidRequest},
		{"500", apiError(500, "api_error", "oops", ""), provider.ErrUnavailable},
		{"504", apiError(504, "timeout_error", "slow", ""), provider.ErrTimeout},
		{"529", apiError(529, "overloaded_error", "busy", ""), provider.ErrOverloaded},
		{"error event", stream(seq(opened(), `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`)...), provider.ErrOverloaded},
		{"truncated", stream(opened()...), provider.ErrUnavailable},
		{"garbage", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "event: message_start\ndata: {nope\n\n")
		}, provider.ErrBadResponse},
		{"schema", stream(seq(start, ended("schema_enforcement_failed"), stop)...), provider.ErrBadResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := serve(t, tc.handler)
			_, err := newProvider(t, s).Stream(context.Background(), ask("x"), nil)
			require.ErrorIs(t, err, tc.want)
			require.NotContains(t, err.Error(), testKey)
			var e *provider.Error
			require.ErrorAs(t, err, &e)
			require.Len(t, s.requests, 1, "no retry by default")
		})
	}
}

func TestConfigNeverPrintsKey(t *testing.T) {
	c := Config{APIKey: testKey}
	require.NotContains(t, fmt.Sprintf("%v %+v %#v %v", c, c, c, &c), testKey)
	var log strings.Builder
	slog.New(slog.NewJSONHandler(&log, nil)).Info("x", "cfg", c)
	require.NotContains(t, log.String(), testKey)

	_, err := New(Config{APIKey: "k", Effort: "huge"}, nil)
	require.ErrorContains(t, err, "unknown effort")
}

func TestLive(t *testing.T) {
	if os.Getenv("AIIOT_TEST_ANTHROPIC") != "1" {
		t.Skip("set AIIOT_TEST_ANTHROPIC=1 to call the Claude API")
	}
	p, err := New(Config{UseEnvironmentCredentials: true, Egress: egress.AllowingPrivate()}, nil)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	req := llm.Request{
		System:   "You are a toy. Use the tool to change the volume, then confirm in one short sentence.",
		Messages: []llm.Message{{Role: llm.RoleUser, Text: "Set the volume to 30, please."}},
		Tools: []llm.Tool{{
			Name: "self.audio_speaker.set_volume", Description: "Set the speaker volume from 0 to 100.",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"volume":{"type":"integer"}},"required":["volume"]}`),
		}},
	}
	resp, err := p.Stream(ctx, req, nil)
	require.NoError(t, err)
	require.Equal(t, llm.StopToolUse, resp.StopReason)
	results := llm.Message{Role: llm.RoleTool}
	for _, c := range resp.Message.ToolCalls {
		results.ToolResults = append(results.ToolResults, llm.ToolResult{CallID: c.ID, Content: "true"})
	}
	req.Messages = append(req.Messages, resp.Message, results)
	var text strings.Builder
	resp, err = p.Stream(ctx, req, func(d string) error { text.WriteString(d); return nil })
	require.NoError(t, err)
	require.Equal(t, llm.StopEnd, resp.StopReason)
	require.NotEmpty(t, text.String())
}
