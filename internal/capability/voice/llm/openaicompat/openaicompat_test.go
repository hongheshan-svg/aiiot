package openaicompat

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
	cfg := Config{APIKey: testKey, BaseURL: s.URL + "/api/v3/", Model: "test-model", Egress: egress.AllowingPrivate()}
	for _, f := range edit {
		f(&cfg)
	}
	p, err := New(cfg, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	return p
}

// stream writes lines as server-sent events; a line starting with ":" is a
// keep-alive comment.
func stream(lines ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		for _, l := range lines {
			if !strings.HasPrefix(l, ":") {
				l = "data: " + l
			}
			fmt.Fprintf(w, "%s\n\n", l)
			w.(http.Flusher).Flush()
		}
	}
}

const done = "[DONE]"

func delta(d string) string {
	return `{"id":"c1","object":"chat.completion.chunk","model":"test-model-1","choices":[{"index":0,"delta":` + d + `,"finish_reason":null}]}`
}

func content(s string) string { return delta(fmt.Sprintf(`{"content":%q}`, s)) }

func finish(reason string) string {
	return fmt.Sprintf(`{"object":"chat.completion.chunk","choices":[{"index":0,"delta":{},"finish_reason":%q}]}`, reason)
}

const usageChunk = `{"object":"chat.completion.chunk","choices":[],"usage":{"prompt_tokens":20,"completion_tokens":7,"total_tokens":27,"prompt_tokens_details":{"cached_tokens":4}}}`

func ask(text string) llm.Request {
	return llm.Request{System: "You are a friendly toy.", Messages: []llm.Message{{Role: llm.RoleUser, Text: text}}}
}

func collect(into *[]string) func(string) error {
	return func(d string) error { *into = append(*into, d); return nil }
}

func TestPlainText(t *testing.T) {
	s := serve(t, stream(": keep-alive", delta(`{"role":"assistant","content":""}`), content("Hello"),
		delta(`{}`), ": keep-alive", content(" there!"), finish("stop"), usageChunk, done))
	temp := 0.5
	p := newProvider(t, s, func(c *Config) {
		c.Temperature = &temp
		c.ExtraBody = map[string]any{"thinking": map[string]any{"type": "disabled"}, "model": "ignored", "tools": "ignored"}
	})
	var got []string
	resp, err := p.Stream(context.Background(), ask("hi"), collect(&got))
	require.NoError(t, err)
	require.Equal(t, []string{"Hello", " there!"}, got)
	require.Equal(t, "Hello there!", resp.Message.Text)
	require.Equal(t, llm.StopEnd, resp.StopReason)
	require.Equal(t, llm.Usage{InputTokens: 20, OutputTokens: 7, CacheReadTokens: 4}, resp.Usage)
	require.Equal(t, "test-model-1", resp.Model)

	r := s.request(0)
	require.Equal(t, "/api/v3/chat/completions", r.Path)
	require.Equal(t, "Bearer "+testKey, r.Header.Get("Authorization"))
	require.Equal(t, "test-model", r.Body["model"])
	require.EqualValues(t, DefaultMaxTokens, r.Body["max_tokens"])
	require.Equal(t, 0.5, r.Body["temperature"])
	require.Equal(t, map[string]any{"type": "disabled"}, r.Body["thinking"])
	require.Equal(t, map[string]any{"include_usage": true}, r.Body["stream_options"])
	require.NotContains(t, r.Body, "tools")
}

// No usage, no [DONE], no role, usage beside the last choice: all tolerated.
func TestTolerance(t *testing.T) {
	s := serve(t,
		stream(content("a"), finish("stop")),
		stream(content("b"), `{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1,"prompt_cache_hit_tokens":2}}`, done),
		stream(content("c"), done))
	p := newProvider(t, s, func(c *Config) { c.OmitStreamOptions, c.MaxTokensField = true, "max_completion_tokens" })
	for i, want := range []llm.Usage{{}, {InputTokens: 3, OutputTokens: 1, CacheReadTokens: 2}, {}} {
		resp, err := p.Stream(context.Background(), ask("x"), nil)
		require.NoError(t, err, i)
		require.Equal(t, llm.StopEnd, resp.StopReason)
		require.Equal(t, want, resp.Usage)
	}
	require.NotContains(t, s.request(0).Body, "stream_options")
	require.Contains(t, s.request(0).Body, "max_completion_tokens")
}

func TestToolLoop(t *testing.T) {
	first := stream(
		delta(`{"role":"assistant","content":null,"reasoning_content":"hmm"}`),
		content("Okay."),
		delta(`{"tool_calls":[{"index":0,"id":"call_a","type":"function","function":{"name":"self_audio_speaker_set_volume","arguments":""}}]}`),
		delta(`{"tool_calls":[{"index":0,"id":"","type":"function","function":{"arguments":"{\"volume\":"}}]}`),
		delta(`{"tool_calls":[{"index":1,"id":"call_b","type":"function","function":{"name":"self_reboot"}}]}`),
		delta(`{"tool_calls":[{"index":0,"function":{"arguments":" 60}"}}]}`),
		finish("tool_calls"), usageChunk, done)
	s := serve(t, first, stream(content("Done!"), finish("stop"), done))
	p := newProvider(t, s)

	req := ask("louder")
	req.Tools = []llm.Tool{{
		Name:        "self.audio_speaker.set_volume",
		Description: "Set the volume",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"volume":{"type":"integer"}},"required":["volume"]}`),
	}, {Name: "self.reboot"}}
	var got []string
	resp, err := p.Stream(context.Background(), req, collect(&got))
	require.NoError(t, err)
	require.Equal(t, []string{"Okay."}, got, "reasoning is never spoken")
	require.Equal(t, llm.StopToolUse, resp.StopReason)
	require.Equal(t, []llm.ToolCall{
		{ID: "call_a", Name: "self.audio_speaker.set_volume", Arguments: json.RawMessage(`{"volume": 60}`)},
		{ID: "call_b", Name: "self.reboot", Arguments: json.RawMessage(`{}`)},
	}, resp.Message.ToolCalls)

	req.Messages = append(req.Messages, resp.Message, llm.Message{Role: llm.RoleTool, ToolResults: []llm.ToolResult{
		{CallID: "call_a", Content: "true"}, {CallID: "call_b", Content: "busy", IsError: true},
	}})
	resp, err = p.Stream(context.Background(), req, nil)
	require.NoError(t, err)
	require.Equal(t, "Done!", resp.Message.Text)

	require.Equal(t, s.request(0).Body["tools"], s.request(1).Body["tools"])
	messages, err := json.Marshal(s.request(1).Body["messages"])
	require.NoError(t, err)
	require.JSONEq(t, `[
		{"role":"system","content":"You are a friendly toy."},
		{"role":"user","content":"louder"},
		{"role":"assistant","content":"Okay.","reasoning_content":"hmm","tool_calls":[
			{"id":"call_a","type":"function","function":{"name":"self_audio_speaker_set_volume","arguments":"{\"volume\": 60}"}},
			{"id":"call_b","type":"function","function":{"name":"self_reboot","arguments":"{}"}}]},
		{"role":"tool","tool_call_id":"call_a","content":"true"},
		{"role":"tool","tool_call_id":"call_b","content":"Error: busy"}
	]`, string(messages))
}

// Calls without index or id, repeated names, object arguments and a "stop"
// finish reason.
func TestToolCallDeviations(t *testing.T) {
	s := serve(t,
		stream(
			delta(`{"tool_calls":[{"id":"x","function":{"name":"a","arguments":"{\"n\""}}]}`),
			delta(`{"tool_calls":[{"function":{"name":"a","arguments":":1}"}}]}`),
			delta(`{"tool_calls":[{"id":"y","function":{"name":"b","arguments":{"m":2}}}]}`),
			finish("stop"), done),
		stream(delta(`{"tool_calls":[{"index":0,"function":{"name":"a"}}]}`), done))
	p := newProvider(t, s)
	resp, err := p.Stream(context.Background(), ask("x"), nil)
	require.NoError(t, err)
	require.Equal(t, llm.StopToolUse, resp.StopReason)
	require.Len(t, resp.Message.ToolCalls, 2)
	require.JSONEq(t, `{"n":1}`, string(resp.Message.ToolCalls[0].Arguments))
	require.JSONEq(t, `{"m":2}`, string(resp.Message.ToolCalls[1].Arguments))

	resp, err = p.Stream(context.Background(), ask("x"), nil)
	require.NoError(t, err)
	require.Equal(t, "call_0", resp.Message.ToolCalls[0].ID)
}

func TestDeclinedAndLength(t *testing.T) {
	inspection := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":{"code":"data_inspection_failed","message":"inappropriate content","type":"data_inspection_failed"}}`)
	}
	for name, tc := range map[string]struct {
		handler http.HandlerFunc
		want    llm.StopReason
	}{
		"content_filter": {stream(content("Well"), finish("content_filter"), done), llm.StopDeclined},
		"refusal field":  {stream(delta(`{"refusal":"I can't."}`), finish("stop"), done), llm.StopDeclined},
		"inspection":     {inspection, llm.StopDeclined},
		"inspection mid stream": {stream(content("Well"),
			`{"error":{"code":"OutputTextSensitiveContentDetected","message":"x"}}`), llm.StopDeclined},
		"length": {stream(delta(`{"tool_calls":[{"index":0,"id":"x","function":{"name":"a","arguments":"{\"n"}}]}`), finish("length"), done), llm.StopLength},
	} {
		t.Run(name, func(t *testing.T) {
			s := serve(t, tc.handler)
			resp, err := newProvider(t, s).Stream(context.Background(), ask("x"), nil)
			require.NoError(t, err)
			require.Equal(t, tc.want, resp.StopReason)
			require.Empty(t, resp.Message.ToolCalls)
			require.Nil(t, resp.Message.Replay)
		})
	}
}

// hang sends some lines and then waits for the client to go away.
func hang(gone chan<- struct{}, lines ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		stream(lines...)(w, r)
		<-r.Context().Done()
		close(gone)
	}
}

func TestCancelMidStream(t *testing.T) {
	gone := make(chan struct{})
	s := serve(t, hang(gone, content("Once")))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var got []string
	_, err := newProvider(t, s).Stream(ctx, ask("story"), func(d string) error {
		got = append(got, d)
		cancel()
		return nil
	})
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, []string{"Once"}, got)
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Fatal("the connection stayed open")
	}
}

func TestCallbackError(t *testing.T) {
	s := serve(t, stream(content("a"), content("b"), finish("stop"), done))
	boom := errors.New("boom")
	_, err := newProvider(t, s).Stream(context.Background(), ask("x"), func(string) error { return boom })
	require.Equal(t, boom, err)
}

func TestTimeouts(t *testing.T) {
	t.Run("stalled stream", func(t *testing.T) {
		s := serve(t, hang(make(chan struct{}), content("a")))
		p := newProvider(t, s, func(c *Config) { c.IdleTimeoutMS = 200 })
		_, err := p.Stream(context.Background(), ask("x"), nil)
		require.ErrorIs(t, err, provider.ErrTimeout)
	})
	t.Run("deadline", func(t *testing.T) {
		s := serve(t, hang(make(chan struct{}), content("a")))
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		_, err := newProvider(t, s).Stream(ctx, ask("x"), nil)
		require.ErrorIs(t, err, provider.ErrTimeout)
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})
}

func body(status int, b string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		fmt.Fprint(w, b)
	}
}

func TestErrors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		want    error
	}{
		{"401", body(401, `{"error":{"code":"AuthenticationError","message":"bad key `+testKey+`"}}`), provider.ErrAuth},
		{"402", body(402, `{"error":{"message":"Insufficient Balance"}}`), provider.ErrRateLimited},
		{"arrears", body(403, `{"error":{"code":"AccountOverdueError","message":"x"}}`), provider.ErrRateLimited},
		{"arrears 400", body(400, `{"code":"Arrearage","message":"x"}`), provider.ErrRateLimited},
		{"429", body(429, `{"error":{"code":"Throttling.RateQuota","message":"x"}}`), provider.ErrRateLimited},
		{"throttled inspection", body(429, `{"error":{"code":"throttling.data_inspection"}}`), provider.ErrRateLimited},
		{"inspection down", body(500, `{"error":{"code":"InternalError.DataInspection"}}`), provider.ErrUnavailable},
		{"400", body(400, `{"error":"bad request"}`), provider.ErrInvalidRequest},
		{"422", body(422, `{}`), provider.ErrInvalidRequest},
		{"502 html", body(502, `<html>`), provider.ErrUnavailable},
		{"503", body(503, `{}`), provider.ErrOverloaded},
		{"504", body(504, `{}`), provider.ErrTimeout},
		{"200 json error", body(200, `{"error":{"code":"rate_limit_exceeded"}}`), provider.ErrRateLimited},
		{"error chunk", stream(content("a"), `{"error":{"type":"server_overloaded","message":"x"}}`), provider.ErrOverloaded},
		{"vendor out of capacity", stream(content("a"), finish("insufficient_system_resource"), done), provider.ErrOverloaded},
		{"truncated", stream(content("a")), provider.ErrUnavailable},
		{"garbage", stream("{nope"), provider.ErrBadResponse},
		{"bad arguments", stream(delta(`{"tool_calls":[{"index":0,"id":"x","function":{"name":"a","arguments":"{"}}]}`), finish("tool_calls"), done), provider.ErrBadResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := serve(t, tc.handler)
			_, err := newProvider(t, s).Stream(context.Background(), ask("x"), nil)
			require.ErrorIs(t, err, tc.want)
			require.NotContains(t, err.Error(), testKey)
		})
	}

	t.Run("connection refused", func(t *testing.T) {
		p, err := New(Config{BaseURL: "http://127.0.0.1:1", Model: "m", Egress: egress.AllowingPrivate()}, nil)
		require.NoError(t, err)
		_, err = p.Stream(context.Background(), ask("x"), nil)
		require.ErrorIs(t, err, provider.ErrUnavailable)
	})
}

func TestAnErrorQuotesNoPieceOfTheKey(t *testing.T) {
	s := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintf(w, `{"error":{"code":"bad %s","message":"key ending %s, %s"}}`,
			testKey[len(testKey)-8:], testKey[len(testKey)-8:], strings.Join(strings.Split(testKey, ""), " "))
	})
	_, err := newProvider(t, s).Stream(t.Context(), ask("hi"), nil)
	require.Error(t, err)
	require.NotContains(t, err.Error(), testKey[len(testKey)-8:])
	require.NotContains(t, strings.ReplaceAll(err.Error(), " ", ""), testKey)
}

func TestConfig(t *testing.T) {
	c := Config{APIKey: testKey}
	require.NotContains(t, fmt.Sprintf("%v %+v %#v %v", c, c, c, &c), testKey)
	for _, bad := range []Config{
		{}, {BaseURL: "http://u:p@h/v1", Model: "m"}, {BaseURL: "ftp://h", Model: "m"},
		{BaseURL: "http://h"}, {BaseURL: "http://h", Model: "m", MaxTokensField: "x"},
	} {
		_, err := New(bad, nil)
		require.Error(t, err)
	}
}

func TestLive(t *testing.T) {
	base, key, model := os.Getenv("AIIOT_TEST_OPENAI_BASE_URL"), os.Getenv("AIIOT_TEST_OPENAI_API_KEY"), os.Getenv("AIIOT_TEST_OPENAI_MODEL")
	if base == "" || key == "" || model == "" {
		t.Skip("set AIIOT_TEST_OPENAI_BASE_URL, _API_KEY and _MODEL to call a real server")
	}
	p, err := New(Config{BaseURL: base, APIKey: key, Model: model, Egress: egress.AllowingPrivate()}, nil)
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
	resp, err = p.Stream(ctx, req, nil)
	require.NoError(t, err)
	require.Equal(t, llm.StopEnd, resp.StopReason)
	require.NotEmpty(t, resp.Message.Text)
}
