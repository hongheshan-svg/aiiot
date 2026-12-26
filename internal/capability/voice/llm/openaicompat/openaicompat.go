// Package openaicompat is the provider for vendors that offer the OpenAI chat
// completions protocol, such as Volcengine Ark, Alibaba Model Studio and
// DeepSeek. Importing it registers the "openai_compat" provider.
//
// It is a small client of its own rather than the OpenAI SDK: the protocol
// surface used is one streaming endpoint, and vendors deviate from it
// (reasoning_content, extra request fields, usage placement, error codes), which
// is simpler to tolerate here than through typed SDK parameters.
package openaicompat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/internal/wire"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

// Name is the registry name of this provider.
const Name = "openai_compat"

// DefaultMaxTokens is the default reply limit; spoken replies are short.
const DefaultMaxTokens = 1024

const maxErrorBody = 64 << 10

// Config configures the provider. The JSON fields are the credential's
// non-sensitive settings.
type Config struct {
	// BaseURL is the API root that "/chat/completions" is appended to.
	BaseURL string `json:"base_url"`
	// Model is the model or endpoint id.
	Model string `json:"model"`
	// MaxTokens defaults to DefaultMaxTokens.
	MaxTokens int `json:"max_tokens,omitempty"`
	// MaxTokensField is the request field for the limit: "max_tokens"
	// (default) or "max_completion_tokens".
	MaxTokensField string `json:"max_tokens_field,omitempty"`
	// Temperature is sent only when set.
	Temperature *float64 `json:"temperature,omitempty"`
	// ExtraBody adds vendor fields to the request, for example to turn a
	// model's thinking off. It cannot replace messages, tools, model or stream.
	ExtraBody map[string]any `json:"extra_body,omitempty"`
	// OmitStreamOptions is for servers that reject stream_options; usage is
	// then reported only if the server sends it anyway.
	OmitStreamOptions bool `json:"omit_stream_options,omitempty"`
	// Thinking is "" or "auto" (default: off where the server is known to take the
	// switch, Volcengine Ark, because a spoken answer cannot wait for it),
	// "off" to always send thinking.type=disabled, or "model" to send nothing.
	Thinking string `json:"thinking,omitempty"`
	// IdleTimeoutMS bounds the silence in the stream. Default 30000.
	IdleTimeoutMS int `json:"idle_timeout_ms,omitempty"`

	// APIKey comes from the credential's secret. Empty sends no Authorization
	// header, for self-hosted servers.
	APIKey string `json:"-"`
	// Egress guards the connection; nil means egress.Default.
	Egress *egress.Guard `json:"-"`
}

// String implements fmt.Stringer without the key.
func (c Config) String() string {
	b, _ := json.Marshal(c)
	return "openaicompat.Config" + string(b)
}

// GoString implements fmt.GoStringer without the key.
func (c Config) GoString() string { return c.String() }

func init() {
	llm.Register(Name, func(_ context.Context, cfg provider.Config, env provider.Env) (llm.Provider, error) {
		var c Config
		if err := provider.DecodeSettings(cfg.Settings, &c); err != nil {
			return nil, err
		}
		c.APIKey = cfg.Secret
		return New(c, env.Logger)
	})
}

// Provider talks to one OpenAI-compatible server.
type Provider struct {
	cfg      Config
	endpoint string
	idle     time.Duration
	client   *http.Client
	log      *slog.Logger
	warmed   atomic.Int64 // unix time of the last Warm
}

// warmEvery is below the time an idle connection is kept.
const warmEvery = 30 * time.Second

// Warm implements llm.Warmer: a request without a key, which the server refuses
// and bills nothing for, leaves the connection open for the next one. All
// conversations share it, so it runs at most once in warmEvery.
func (p *Provider) Warm(ctx context.Context) {
	now, last := time.Now().Unix(), p.warmed.Load()
	if now-last < int64(warmEvery/time.Second) || !p.warmed.CompareAndSwap(last, now) {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, p.endpoint, nil)
	if err != nil {
		return
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorBody))
	_ = resp.Body.Close()
}

// New returns a provider. logger may be nil.
func New(cfg Config, logger *slog.Logger) (*Provider, error) {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" {
		return nil, errors.New("openai_compat: base_url must be an http(s) URL without credentials or query")
	}
	if cfg.Model == "" {
		return nil, errors.New("openai_compat: model is required")
	}
	if cfg.MaxTokens < 0 || cfg.IdleTimeoutMS < 0 {
		return nil, errors.New("openai_compat: max_tokens and idle_timeout_ms must not be negative")
	}
	switch cfg.Thinking {
	case "", "auto", "model", "off":
	default:
		return nil, fmt.Errorf("openai_compat: unknown thinking %q", cfg.Thinking)
	}
	// https://docs.volcengine.com/docs/ark/deep-thinking, read 2026-12-26.
	if (cfg.Thinking == "" || cfg.Thinking == "auto") && (strings.HasSuffix(u.Hostname(), ".volces.com") || strings.HasSuffix(u.Hostname(), ".bytepluses.com")) {
		cfg.Thinking = "off"
	}
	if cfg.MaxTokens == 0 {
		cfg.MaxTokens = DefaultMaxTokens
	}
	switch cfg.MaxTokensField {
	case "":
		cfg.MaxTokensField = "max_tokens"
	case "max_tokens", "max_completion_tokens":
	default:
		return nil, fmt.Errorf("openai_compat: unknown max_tokens_field %q", cfg.MaxTokensField)
	}
	p := &Provider{
		cfg:      cfg,
		endpoint: strings.TrimRight(cfg.BaseURL, "/") + "/chat/completions",
		idle:     wire.DefaultIdleTimeout,
		client:   cfg.Egress.Or().Client(),
		log:      logger,
	}
	if cfg.IdleTimeoutMS > 0 {
		p.idle = time.Duration(cfg.IdleTimeoutMS) * time.Millisecond
	}
	return p, nil
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	// ReasoningContent goes back only inside a tool loop, through replay;
	// some vendors require it there.
	ReasoningContent string     `json:"reasoning_content,omitempty"`
	ToolCalls        []toolCall `json:"tool_calls,omitempty"`
	ToolCallID       string     `json:"tool_call_id,omitempty"`
	// Parts replace Content in a message with pictures.
	Parts []contentPart `json:"-"`
}

type toolCall struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Function function `json:"function"`
}

type function struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// contentPart is one piece of a message with pictures.
type contentPart struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageURL `json:"image_url,omitempty"`
}

type imageURL struct {
	URL string `json:"url"`
}

// MarshalJSON sends Parts, when there are any, as the content.
func (m message) MarshalJSON() ([]byte, error) {
	type plain message
	if m.Parts == nil {
		return json.Marshal(plain(m))
	}
	return json.Marshal(struct {
		plain
		Content []contentPart `json:"content"`
	}{plain(m), m.Parts})
}

// replay is the assistant message as it has to be sent back.
type replay struct{ message message }

func (p *Provider) body(req llm.Request, names wire.Names) ([]byte, error) {
	var messages []message
	if req.System != "" {
		messages = append(messages, message{Role: "system", Content: req.System})
	}
	for i, m := range req.Messages {
		switch m.Role {
		case llm.RoleUser:
			if len(m.Images) > 0 {
				parts := []contentPart{}
				for _, img := range m.Images {
					parts = append(parts, contentPart{Type: "image_url", ImageURL: &imageURL{
						URL: "data:" + img.MediaType + ";base64," + base64.StdEncoding.EncodeToString(img.Data)}})
				}
				if m.Text != "" {
					parts = append(parts, contentPart{Type: "text", Text: m.Text})
				}
				messages = append(messages, message{Role: "user", Parts: parts})
				continue
			}
			if m.Text != "" {
				messages = append(messages, message{Role: "user", Content: m.Text})
			}
		case llm.RoleAssistant:
			if r, ok := m.Replay.(*replay); ok {
				messages = append(messages, r.message)
				continue
			}
			out := message{Role: "assistant", Content: m.Text}
			for _, c := range m.ToolCalls {
				args, ok := wire.Arguments(c.Arguments)
				if !ok {
					return nil, fmt.Errorf("message %d: arguments of %q are not a JSON object", i, c.Name)
				}
				out.ToolCalls = append(out.ToolCalls, toolCall{
					ID: c.ID, Type: "function", Function: function{Name: names.Wire(c.Name), Arguments: string(args)},
				})
			}
			if out.Content != "" || len(out.ToolCalls) > 0 {
				messages = append(messages, out)
			}
		case llm.RoleTool:
			for _, res := range m.ToolResults {
				content := res.Content
				// The protocol has no error flag, so the text has to say it.
				if res.IsError {
					content = "Error: " + content
				}
				messages = append(messages, message{Role: "tool", ToolCallID: res.CallID, Content: content})
			}
		default:
			return nil, fmt.Errorf("message %d: unknown role %q", i, m.Role)
		}
	}

	body := map[string]any{}
	if p.cfg.Thinking == "off" {
		body["thinking"] = map[string]any{"type": "disabled"}
	}
	maps.Copy(body, p.cfg.ExtraBody) // what the operator writes there wins
	delete(body, "tools")
	body["model"] = p.cfg.Model
	body["messages"] = messages
	body["stream"] = true
	if !p.cfg.OmitStreamOptions {
		body["stream_options"] = map[string]any{"include_usage": true}
	}
	limit := p.cfg.MaxTokens
	if req.MaxTokens > 0 {
		limit = req.MaxTokens
	}
	body[p.cfg.MaxTokensField] = limit
	if p.cfg.Temperature != nil {
		body["temperature"] = *p.cfg.Temperature
	}
	var tools []map[string]any
	for _, t := range req.Tools {
		schema, err := wire.Schema(t.InputSchema)
		if err != nil {
			return nil, fmt.Errorf("tool %q: %w", t.Name, err)
		}
		f := map[string]any{"name": names.Wire(t.Name), "parameters": schema}
		if t.Description != "" {
			f["description"] = t.Description
		}
		tools = append(tools, map[string]any{"type": "function", "function": f})
	}
	if tools != nil {
		body["tools"] = tools
	}
	return json.Marshal(body)
}

type chunk struct {
	Model   string `json:"model"`
	Choices []struct {
		Index int `json:"index"`
		Delta struct {
			Content          string      `json:"content"`
			ReasoningContent string      `json:"reasoning_content"`
			Refusal          string      `json:"refusal"`
			ToolCalls        []callDelta `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int64 `json:"prompt_tokens"`
		CompletionTokens int64 `json:"completion_tokens"`
		Details          struct {
			CachedTokens int64 `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
		CacheHitTokens int64 `json:"prompt_cache_hit_tokens"`
	} `json:"usage"`
	Error json.RawMessage `json:"error"`
}

type callDelta struct {
	Index    *int   `json:"index"`
	ID       string `json:"id"`
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

type pending struct {
	index    int
	id, name string
	args     bytes.Buffer
}

// turn collects the state of one streamed reply.
type turn struct {
	model                   string
	text, reasoning         strings.Builder
	calls                   []*pending
	arguments               int // bytes of the ids, names and arguments of calls
	finish                  string
	refused, done, received bool
	usage                   llm.Usage
}

func (t *turn) addCall(d callDelta) {
	t.arguments += len(d.ID) + len(d.Function.Name) + len(d.Function.Arguments)
	var c *pending
	for _, have := range t.calls {
		switch {
		case d.Index != nil:
			if have.index == *d.Index {
				c = have
			}
		case d.ID != "":
			if have.id == d.ID {
				c = have
			}
		default: // a continuation that names nothing belongs to the last call
			c = have
		}
	}
	if c == nil {
		c = &pending{index: len(t.calls)}
		if d.Index != nil {
			c.index = *d.Index
		}
		t.calls = append(t.calls, c)
	}
	if c.id == "" {
		c.id = d.ID
	}
	if c.name == "" {
		c.name = d.Function.Name
	}
	// Arguments are a string fragment; a few servers send an object instead.
	if raw := d.Function.Arguments; len(raw) > 0 && raw[0] == '"' {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			c.args.WriteString(s)
		}
	} else if len(raw) > 0 && raw[0] == '{' {
		c.args.Write(raw)
	}
}

func (t *turn) partial() *llm.Response {
	if !t.received {
		return nil
	}
	return &llm.Response{Model: t.model, Usage: t.usage}
}

// source remembers why reading ended.
type source struct {
	r   io.Reader
	err error
}

func (s *source) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if err != nil {
		s.err = err
	}
	return n, err
}

// Stream implements llm.Provider.
func (p *Provider) Stream(ctx context.Context, req llm.Request, onText func(string) error) (*llm.Response, error) {
	names := wire.NewNames(req.Tools)
	body, err := p.body(req, names)
	if err != nil {
		return nil, &provider.Error{Kind: provider.KindInvalidRequest, Provider: Name, Err: err}
	}
	w := wire.NewWatch(ctx, Name, p.idle)
	defer w.Stop()
	httpReq, err := http.NewRequestWithContext(egress.WithLimits(w.Ctx, wire.Limits), http.MethodPost, p.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, &provider.Error{Kind: provider.KindInvalidRequest, Provider: Name, Err: err}
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if p.cfg.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.cfg.APIKey)
	}
	res, err := p.client.Do(httpReq)
	if err != nil {
		return nil, w.Transport(err)
	}
	defer func() { _ = res.Body.Close() }()
	w.Kick()

	t := &turn{model: p.cfg.Model}
	// The turn's earlier rounds are in the request with their reasoning, which
	// counts towards the same limit.
	replayed := 0
	for _, m := range req.Messages {
		if r, ok := m.Replay.(*replay); ok {
			replayed += len(r.message.ReasoningContent)
		}
	}
	// A JSON body instead of a stream is an error report.
	if res.StatusCode != http.StatusOK || strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		raw, err := io.ReadAll(io.LimitReader(res.Body, maxErrorBody))
		if err != nil && res.StatusCode == http.StatusOK {
			return nil, w.Transport(err)
		}
		return p.failure(t, res.StatusCode, raw)
	}

	source := &source{r: res.Body}
	lines := bufio.NewScanner(source)
	lines.Buffer(nil, wire.MaxEvent)
	for !t.done && lines.Scan() {
		// Keep-alive comments count as signs of life.
		w.Kick()
		data, ok := bytes.CutPrefix(lines.Bytes(), []byte("data:"))
		if !ok {
			continue
		}
		data = bytes.TrimSpace(data)
		if len(data) == 0 {
			continue
		}
		if string(data) == "[DONE]" {
			t.done = true
			break
		}
		var c chunk
		if err := json.Unmarshal(data, &c); err != nil {
			// The scanner gives the line that a limit cut off before the error.
			if errors.Is(source.err, egress.ErrTooLarge) {
				return t.partial(), w.Transport(source.err)
			}
			return t.partial(), &provider.Error{Kind: provider.KindBadResponse, Provider: Name, Message: "a chunk is not valid JSON"}
		}
		if len(c.Error) > 0 && string(c.Error) != "null" {
			return p.failure(t, res.StatusCode, data)
		}
		t.received = true
		if c.Model != "" {
			t.model = c.Model
		}
		if u := c.Usage; u != nil {
			t.usage = llm.Usage{
				InputTokens:     u.PromptTokens,
				OutputTokens:    u.CompletionTokens,
				CacheReadTokens: max(u.Details.CachedTokens, u.CacheHitTokens),
			}
		}
		for _, choice := range c.Choices {
			if choice.Index != 0 {
				continue
			}
			d := choice.Delta
			// Reasoning is a sign of life. It is kept in memory for the tool
			// loop, and never spoken, stored or logged.
			if d.ReasoningContent != "" && req.OnThinking != nil {
				req.OnThinking()
			}
			if replayed+t.reasoning.Len()+len(d.ReasoningContent) > wire.MaxReasoning {
				return t.partial(), wire.Exceeded(Name, "the reasoning of the turn", wire.MaxReasoning, "")
			}
			t.reasoning.WriteString(d.ReasoningContent)
			t.refused = t.refused || d.Refusal != ""
			for _, call := range d.ToolCalls {
				t.addCall(call)
				if t.arguments > wire.MaxArguments {
					return t.partial(), wire.Exceeded(Name, "the data of the tool calls", wire.MaxArguments, "")
				}
				if len(t.calls) > wire.MaxCalls {
					return t.partial(), wire.Exceeded(Name, "the number of tool calls", wire.MaxCalls, "calls")
				}
			}
			if choice.FinishReason != "" {
				t.finish = choice.FinishReason
			}
			if t.text.Len()+len(d.Content) > wire.MaxText {
				return t.partial(), wire.Exceeded(Name, "the text of the reply", wire.MaxText, "")
			}
			t.text.WriteString(d.Content)
			if err := w.Deliver(onText, d.Content); err != nil {
				return t.partial(), err
			}
		}
	}
	if err := w.Interrupted(); err != nil {
		return t.partial(), err
	}
	// Once the reason is in, a broken connection only loses the usage.
	if !t.done && t.finish == "" {
		if err := lines.Err(); err != nil {
			if errors.Is(err, bufio.ErrTooLong) {
				return t.partial(), wire.Exceeded(Name, "a line of the stream", wire.MaxEvent, "")
			}
			return t.partial(), w.Transport(err)
		}
		return t.partial(), &provider.Error{Kind: provider.KindUnavailable, Provider: Name, Message: "the stream ended early"}
	}
	return p.response(t, names)
}

func (p *Provider) response(t *turn, names wire.Names) (*llm.Response, error) {
	resp := &llm.Response{
		Message: llm.Message{Role: llm.RoleAssistant, Text: t.text.String()},
		Model:   t.model,
		Usage:   t.usage,
	}
	switch {
	case t.refused || t.finish == "content_filter":
		resp.StopReason = llm.StopDeclined
		resp.DeclineReason = t.finish
		return resp, nil
	case t.finish == "length":
		resp.StopReason = llm.StopLength
		return resp, nil
	case t.finish == "insufficient_system_resource":
		return t.partial(), &provider.Error{Kind: provider.KindOverloaded, Provider: Name, Code: t.finish}
	case t.finish == "aborted":
		return t.partial(), &provider.Error{Kind: provider.KindUnavailable, Provider: Name, Code: t.finish}
	case len(t.calls) == 0:
		resp.StopReason = llm.StopEnd
		return resp, nil
	}

	// Some servers report "stop" for a reply that calls tools.
	resp.StopReason = llm.StopToolUse
	back := message{Role: "assistant", Content: resp.Message.Text, ReasoningContent: t.reasoning.String()}
	seen := map[string]bool{}
	for i, c := range t.calls {
		args, ok := wire.Arguments(c.args.Bytes())
		if !ok || c.name == "" {
			return t.partial(), &provider.Error{Kind: provider.KindBadResponse, Provider: Name, Message: "a tool call has no name or its arguments are not a JSON object"}
		}
		id := c.id
		if id == "" || seen[id] {
			id = "call_" + strconv.Itoa(i)
		}
		seen[id] = true
		resp.Message.ToolCalls = append(resp.Message.ToolCalls, llm.ToolCall{ID: id, Name: names.Original(c.name), Arguments: args})
		back.ToolCalls = append(back.ToolCalls, toolCall{ID: id, Type: "function", Function: function{Name: c.name, Arguments: string(args)}})
	}
	resp.Message.Replay = &replay{message: back}
	return resp, nil
}

// failure turns an error body into a typed error, or into a declined result
// when the vendor's content inspection rejected the conversation.
func (p *Provider) failure(t *turn, status int, raw []byte) (*llm.Response, error) {
	code, msg := errorFields(raw)
	lower := strings.ToLower(code)
	if declinedCode(lower) && (status == http.StatusOK || status == http.StatusBadRequest) {
		p.log.Info("openai_compat: the vendor's content inspection declined the turn", "code", code)
		return &llm.Response{
			Message:       llm.Message{Role: llm.RoleAssistant, Text: t.text.String()},
			StopReason:    llm.StopDeclined,
			DeclineReason: code,
			Model:         t.model,
			Usage:         t.usage,
		}, nil
	}
	e := &provider.Error{Provider: Name, Status: status, Code: service.Clean(code, p.cfg.APIKey),
		Message: service.Clean(msg, p.cfg.APIKey)}
	switch {
	case containsAny(lower, "arrearage", "overdue", "quota", "insufficient_balance", "setlimitexceeded"):
		e.Kind = provider.KindRateLimited
	case strings.Contains(lower, "overloaded"):
		e.Kind = provider.KindOverloaded
	case status != http.StatusOK:
		e.Kind = provider.KindForStatus(status)
	// An error inside a stream has only its code to go by.
	case containsAny(lower, "ratelimit", "rate_limit", "throttl"):
		e.Kind = provider.KindRateLimited
	case containsAny(lower, "auth", "api_key", "apikey"):
		e.Kind = provider.KindAuth
	case strings.Contains(lower, "timeout"):
		e.Kind = provider.KindTimeout
	case containsAny(lower, "invalid", "not_found"):
		e.Kind = provider.KindInvalidRequest
	default:
		e.Kind = provider.KindUnavailable
	}
	return t.partial(), e
}

// declinedCode matches the content-inspection codes of the supported vendors.
// Codes that only report trouble with the inspection service do not match.
func declinedCode(code string) bool {
	switch code {
	case "data_inspection_failed", "datainspectionfailed", "content_filter", "content_policy_violation":
		return true
	}
	return strings.Contains(code, "sensitivecontentdetected") || strings.HasSuffix(code, "riskdetection")
}

// errorFields reads the error shapes in use: {"error":{code,type,message}},
// {"error":"message"} and {"code","message"}.
func errorFields(raw []byte) (code, msg string) {
	type fields struct {
		Code    any    `json:"code"`
		Type    string `json:"type"`
		Message string `json:"message"`
	}
	var body struct {
		fields
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(raw, &body) != nil {
		return "", ""
	}
	f := body.fields
	if len(body.Error) > 0 {
		var s string
		if json.Unmarshal(body.Error, &s) == nil {
			f.Message = s
		} else {
			_ = json.Unmarshal(body.Error, &f)
		}
	}
	if s, ok := f.Code.(string); ok && s != "" {
		return s, f.Message
	}
	return f.Type, f.Message
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
