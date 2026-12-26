// Package anthropic is the Claude provider, built on the official Go SDK and
// the streaming Messages API. Importing it registers the "anthropic" provider.
//
// Deployment requirements of the default model, claude-opus-5-6: the Anthropic
// account (or workspace) must have 30-day data retention enabled unless it is
// eligible to use the model under zero data retention, and the deployment must
// be able to reach the Claude API over the network.
//
// What the provider sends: model, max_tokens, system, messages, tools and
// output_config.effort, plus, on models that support it, fallbacks "default"
// with the server-side-fallback-2026-07-01 beta. It never sends thinking,
// temperature, top_p, top_k or tool_choice: current models always think or
// reject some values of those, and leaving them out is valid on every model.
//
// Inside a tool loop the assistant's content blocks, thinking blocks and their
// signatures included, are replayed unchanged through llm.Message.Replay.
// Earlier turns sent as plain text are valid; their reasoning is simply lost.
package anthropic

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	sdk "github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/anthropics/anthropic-sdk-go/v2/packages/param"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm/internal/wire"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

// Name is the registry name of this provider.
const Name = "anthropic"

// Defaults of Config.
const (
	DefaultModel  = "claude-opus-5-6"
	DefaultEffort = "low"
	// DefaultMaxTokens is small because spoken replies are short, but leaves
	// room for reasoning, which counts against the same limit.
	DefaultMaxTokens = 2048
	// EffortNone omits output_config.effort.
	EffortNone = "none"
)

// Config configures the provider. The JSON fields are the credential's
// non-sensitive settings.
type Config struct {
	// Model defaults to DefaultModel.
	Model string `json:"model,omitempty"`
	// Effort is low (default), medium, high, xhigh, max or none. It is omitted
	// for models known not to support it.
	Effort string `json:"effort,omitempty"`
	// MaxTokens defaults to DefaultMaxTokens.
	MaxTokens int `json:"max_tokens,omitempty"`
	// Fallback turns the server-side refusal fallback on or off. Unset means on
	// for every model that supports it.
	Fallback *bool `json:"fallback,omitempty"`
	// BaseURL overrides the API endpoint.
	BaseURL string `json:"base_url,omitempty"`
	// MaxRetries is the SDK's retry count. The default is 0: a retry honours
	// retry-after, which can keep a child waiting far too long.
	MaxRetries int `json:"max_retries,omitempty"`
	// IdleTimeoutMS bounds the silence between stream events. Default 30000.
	IdleTimeoutMS int `json:"idle_timeout_ms,omitempty"`

	// APIKey comes from the credential's secret.
	APIKey string `json:"-"`
	// UseEnvironmentCredentials lets an empty APIKey resolve from the SDK's
	// standard sources. It cannot be set from stored settings, so that a
	// tenant's empty key never spends the operator's account.
	UseEnvironmentCredentials bool `json:"-"`
	// Egress guards the connection; nil means egress.Default.
	Egress *egress.Guard `json:"-"`
}

// String implements fmt.Stringer without the key.
func (c Config) String() string {
	b, _ := json.Marshal(c)
	return "anthropic.Config" + string(b)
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

// Provider talks to the Claude API.
type Provider struct {
	cfg      Config
	client   sdk.Client
	log      *slog.Logger
	idle     time.Duration
	effort   sdk.BetaOutputConfigEffort
	fallback bool
}

// New returns a provider. logger may be nil.
func New(cfg Config, logger *slog.Logger) (*Provider, error) {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	if cfg.Model == "" {
		cfg.Model = DefaultModel
	}
	if cfg.Effort == "" {
		cfg.Effort = DefaultEffort
	}
	if cfg.MaxTokens == 0 {
		cfg.MaxTokens = DefaultMaxTokens
	}
	if !slices.Contains([]string{"low", "medium", "high", "xhigh", "max", EffortNone}, cfg.Effort) {
		return nil, fmt.Errorf("anthropic: unknown effort %q", cfg.Effort)
	}
	if cfg.MaxTokens < 0 || cfg.MaxRetries < 0 || cfg.IdleTimeoutMS < 0 {
		return nil, errors.New("anthropic: max_tokens, max_retries and idle_timeout_ms must not be negative")
	}
	if cfg.APIKey == "" && !cfg.UseEnvironmentCredentials {
		return nil, errors.New("anthropic: an API key is required")
	}
	p := &Provider{cfg: cfg, log: logger, idle: wire.DefaultIdleTimeout}
	if cfg.IdleTimeoutMS > 0 {
		p.idle = time.Duration(cfg.IdleTimeoutMS) * time.Millisecond
	}
	if cfg.Effort != EffortNone && supportsEffort(cfg.Model) {
		p.effort = sdk.BetaOutputConfigEffort(cfg.Effort)
	}
	p.fallback = supportsFallback(cfg.Model)
	if cfg.Fallback != nil {
		p.fallback = *cfg.Fallback
	}
	opts := []option.RequestOption{
		option.WithMaxRetries(cfg.MaxRetries),
		option.WithHTTPClient(cfg.Egress.Or().Client()),
	}
	// With a key of its own, which every stored credential has, the client
	// takes nothing from the server's environment: the SDK would otherwise add
	// ANTHROPIC_CUSTOM_HEADERS, which may hold secrets, to a request for an
	// address the tenant chose, and take ANTHROPIC_BASE_URL.
	if cfg.APIKey != "" {
		opts = append(opts, option.WithoutEnvironmentDefaults(), option.WithAPIKey(cfg.APIKey))
	}
	if cfg.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(cfg.BaseURL))
	}
	p.client = sdk.NewClient(opts...)
	return p, nil
}

// supportsEffort is a deny list, so that newer models get the effort setting.
func supportsEffort(model string) bool {
	for _, old := range []string{
		"claude-3", "claude-haiku-4-5", "claude-sonnet-4-5", "claude-sonnet-4-0",
		"claude-sonnet-4-2025", "claude-opus-4-0", "claude-opus-4-1", "claude-opus-4-2025",
	} {
		if strings.HasPrefix(model, old) {
			return false
		}
	}
	return true
}

// supportsFallback lists the models the server-side fallback documents.
func supportsFallback(model string) bool {
	return slices.Contains([]string{
		"claude-fable-5-2", "claude-mythos-5-2", "claude-fable-5-1", "claude-mythos-5-1",
		"claude-fable-5", "claude-opus-5-6", "claude-opus-5-5", "claude-opus-5",
		"claude-sonnet-5-6", "claude-sonnet-5-5",
	}, model)
}

// replay is the assistant message as it has to be sent back.
type replay struct{ message sdk.BetaMessageParam }

func assistant(blocks []sdk.BetaContentBlockParamUnion) sdk.BetaMessageParam {
	return sdk.BetaMessageParam{OfAssistant: &sdk.BetaAssistantMessageParam{Content: blocks}}
}

func (p *Provider) params(req llm.Request, names wire.Names) (sdk.BetaMessageNewParams, error) {
	params := sdk.BetaMessageNewParams{
		Model:     p.cfg.Model,
		MaxTokens: int64(p.cfg.MaxTokens),
	}
	if req.MaxTokens > 0 {
		params.MaxTokens = int64(req.MaxTokens)
	}
	if req.System != "" {
		params.System = []sdk.BetaTextBlockParam{{Text: req.System}}
	}
	if p.effort != "" {
		params.OutputConfig.Effort = p.effort
	}
	if p.fallback {
		params.Fallbacks = sdk.BetaFallbacksParamOfDefault()
		params.Betas = []sdk.AnthropicBeta{sdk.AnthropicBetaServerSideFallback2026_07_01}
	}
	for _, t := range req.Tools {
		schema, err := wire.Schema(t.InputSchema)
		if err != nil {
			return params, fmt.Errorf("tool %q: %w", t.Name, err)
		}
		// The schema goes out as written by the device.
		tool := sdk.BetaToolParam{
			Name:        names.Wire(t.Name),
			InputSchema: param.Override[sdk.BetaToolInputSchemaParam](schema),
		}
		if t.Description != "" {
			tool.Description = sdk.String(t.Description)
		}
		params.Tools = append(params.Tools, sdk.BetaToolUnionParam{OfTool: &tool})
	}
	for i, m := range req.Messages {
		var blocks []sdk.BetaContentBlockParamUnion
		switch m.Role {
		case llm.RoleUser:
		case llm.RoleAssistant:
			if r, ok := m.Replay.(*replay); ok {
				params.Messages = append(params.Messages, r.message)
				continue
			}
		case llm.RoleTool:
			for _, res := range m.ToolResults {
				content := res.Content
				if content == "" && res.IsError {
					content = "error"
				}
				block := sdk.BetaToolResultBlockParam{ToolUseID: res.CallID}
				if content != "" {
					block.Content = []sdk.BetaToolResultBlockParamContentUnion{{OfText: &sdk.BetaTextBlockParam{Text: content}}}
				}
				if res.IsError {
					block.IsError = sdk.Bool(true)
				}
				blocks = append(blocks, sdk.BetaContentBlockParamUnion{OfToolResult: &block})
			}
		default:
			return params, fmt.Errorf("message %d: unknown role %q", i, m.Role)
		}
		if m.Role == llm.RoleUser {
			for _, img := range m.Images {
				blocks = append(blocks, sdk.BetaContentBlockParamUnion{OfImage: &sdk.BetaImageBlockParam{
					Source: sdk.BetaImageBlockParamSourceUnion{OfBase64: &sdk.BetaBase64ImageSourceParam{
						Data: base64.StdEncoding.EncodeToString(img.Data), MediaType: sdk.BetaBase64ImageSourceMediaType(img.MediaType),
					}},
				}})
			}
		}
		if m.Role != llm.RoleTool && m.Text != "" {
			blocks = append(blocks, sdk.NewBetaTextBlock(m.Text))
		}
		if m.Role == llm.RoleAssistant {
			for _, c := range m.ToolCalls {
				args, ok := wire.Arguments(c.Arguments)
				if !ok {
					return params, fmt.Errorf("message %d: arguments of %q are not a JSON object", i, c.Name)
				}
				blocks = append(blocks, sdk.NewBetaToolUseBlock(c.ID, args, names.Wire(c.Name)))
			}
		}
		// The API rejects empty messages, such as a stored turn with no text.
		switch {
		case len(blocks) == 0:
		case m.Role == llm.RoleAssistant:
			params.Messages = append(params.Messages, assistant(blocks))
		default:
			params.Messages = append(params.Messages, sdk.NewBetaUserMessage(blocks...))
		}
	}
	return params, nil
}

// sizes counts what a turn's message holds.
type sizes struct{ blocks, text, arguments, thinking int }

func (s *sizes) add(e sdk.BetaRawMessageStreamEventUnion) error {
	switch e.Type {
	case "content_block_start":
		s.blocks++
		s.text += len(e.ContentBlock.Text)
		s.thinking += len(e.ContentBlock.Thinking) + len(e.ContentBlock.Signature) + len(e.ContentBlock.Data)
		if e.ContentBlock.Type == "tool_use" {
			s.arguments += len(e.ContentBlock.RawJSON())
		}
	case "content_block_delta":
		s.text += len(e.Delta.Text)
		s.arguments += len(e.Delta.PartialJSON)
		s.thinking += len(e.Delta.Thinking) + len(e.Delta.Signature)
	}
	switch {
	case s.blocks > wire.MaxCalls:
		return wire.Exceeded(Name, "the number of content blocks", wire.MaxCalls, "blocks")
	case s.text > wire.MaxText:
		return wire.Exceeded(Name, "the text of the reply", wire.MaxText, "")
	case s.arguments > wire.MaxArguments:
		return wire.Exceeded(Name, "the data of the tool calls", wire.MaxArguments, "")
	case s.thinking > wire.MaxReasoning:
		// Its blocks are kept: the API wants them back unchanged in a tool loop.
		return wire.Exceeded(Name, "the reasoning of the reply", wire.MaxReasoning, "")
	}
	return nil
}

// thinking passes on that the model is thinking, and nothing of what it thinks.
func thinking(req llm.Request) {
	if req.OnThinking != nil {
		req.OnThinking()
	}
}

// Stream implements llm.Provider.
func (p *Provider) Stream(ctx context.Context, req llm.Request, onText func(string) error) (*llm.Response, error) {
	names := wire.NewNames(req.Tools)
	params, err := p.params(req, names)
	if err != nil {
		return nil, &provider.Error{Kind: provider.KindInvalidRequest, Provider: Name, Err: err}
	}

	w := wire.NewWatch(ctx, Name, p.idle)
	defer w.Stop()
	// The SDK reads an error body itself and drops the reason it ended.
	var exceeded atomic.Pointer[egress.LimitError]
	limits := wire.Limits
	limits.OnExceeded = func(e *egress.LimitError) { exceeded.Store(e) }
	stream := p.client.Beta.Messages.NewStreaming(egress.WithLimits(w.Ctx, limits), params)
	defer func() { _ = stream.Close() }()

	var msg sdk.BetaMessage
	started, stopped := false, false
	var held sizes
	// partial is what a failed turn still reports, for metering.
	partial := func() *llm.Response {
		if !started {
			return nil
		}
		return &llm.Response{Model: string(msg.Model), Usage: usage(msg.Usage)}
	}
	for stream.Next() {
		w.Kick()
		event := stream.Current()
		// Accumulate keeps what the events hold, so look at them first.
		if err := held.add(event); err != nil {
			return partial(), err
		}
		if err := msg.Accumulate(event); err != nil {
			return partial(), &provider.Error{Kind: provider.KindBadResponse, Provider: Name, Message: service.Clean(err.Error(), p.cfg.APIKey)}
		}
		delta := ""
		switch event.Type {
		case "message_start":
			started = true
		case "message_stop":
			stopped = true
		case "content_block_start":
			switch event.ContentBlock.Type {
			case "text":
				delta = event.ContentBlock.Text
			case "thinking", "redacted_thinking":
				thinking(req)
			}
		case "content_block_delta":
			switch event.Delta.Type {
			case "text_delta":
				delta = event.Delta.Text
			case "thinking_delta", "signature_delta":
				thinking(req)
			}
		}
		if err := w.Deliver(onText, delta); err != nil {
			return partial(), err
		}
	}
	if limit := exceeded.Load(); limit != nil {
		e := &provider.Error{Kind: provider.KindBadResponse, Provider: Name, Err: limit}
		var apiErr *sdk.Error
		if errors.As(stream.Err(), &apiErr) {
			e.Status = apiErr.StatusCode
		}
		return partial(), e
	}
	if err := stream.Err(); err != nil {
		return partial(), p.classify(w, err)
	}
	if err := w.Interrupted(); err != nil {
		return partial(), err
	}
	if !stopped {
		return partial(), &provider.Error{Kind: provider.KindUnavailable, Provider: Name, Message: "the stream ended early"}
	}
	resp, err := p.response(msg, names)
	if err != nil {
		return partial(), err
	}
	return resp, nil
}

func (p *Provider) response(msg sdk.BetaMessage, names wire.Names) (*llm.Response, error) {
	resp := &llm.Response{
		Message: llm.Message{Role: llm.RoleAssistant},
		Model:   string(msg.Model),
		Usage:   usage(msg.Usage),
	}
	// Blocks that a declined model wrote before a fallback took over must not
	// be run or sent back.
	lastFallback := -1
	for i, b := range msg.Content {
		switch b.Type {
		case "fallback":
			lastFallback = i
		case "text":
			resp.Message.Text += b.Text
		}
	}
	if lastFallback >= 0 {
		p.log.Info("anthropic: a fallback model took over", "requested", p.cfg.Model, "answered", resp.Model)
	}

	// The stop reason decides how the content may be read.
	switch msg.StopReason {
	case sdk.BetaStopReasonRefusal:
		resp.StopReason = llm.StopDeclined
		resp.DeclineReason = string(msg.StopDetails.Category)
		return resp, nil
	case sdk.BetaStopReasonMaxTokens, sdk.BetaStopReasonModelContextWindowExceeded:
		resp.StopReason = llm.StopLength
		return resp, nil
	case "schema_enforcement_failed":
		return nil, &provider.Error{Kind: provider.KindBadResponse, Provider: Name, Code: string(msg.StopReason)}
	case sdk.BetaStopReasonToolUse:
		resp.StopReason = llm.StopToolUse
	default:
		resp.StopReason = llm.StopEnd
		return resp, nil
	}

	var back []sdk.BetaContentBlockParamUnion
	for i, b := range msg.Content {
		if i < lastFallback {
			switch b.Type {
			case "thinking", "redacted_thinking", "connector_text", "tool_use":
				continue
			}
		}
		if b.Type == "text" && b.Text == "" {
			continue
		}
		if b.Type == "tool_use" {
			args, ok := wire.Arguments(b.Input)
			if !ok {
				return nil, &provider.Error{Kind: provider.KindBadResponse, Provider: Name, Message: "tool arguments are not a JSON object"}
			}
			resp.Message.ToolCalls = append(resp.Message.ToolCalls, llm.ToolCall{ID: b.ID, Name: names.Original(b.Name), Arguments: args})
		}
		back = append(back, b.ToParam())
	}
	if len(resp.Message.ToolCalls) == 0 {
		return nil, &provider.Error{Kind: provider.KindBadResponse, Provider: Name, Message: "tool_use stop without a tool call"}
	}
	resp.Message.Replay = &replay{message: assistant(back)}
	return resp, nil
}

// usage sums every attempt, so that a declined attempt before a fallback is
// metered too.
func usage(u sdk.BetaUsage) llm.Usage {
	var out llm.Usage
	add := func(input, output, read, write int64) {
		out.InputTokens += input + read + write
		out.OutputTokens += output
		out.CacheReadTokens += read
		out.CacheWriteTokens += write
	}
	if len(u.Iterations) == 0 {
		add(u.InputTokens, u.OutputTokens, u.CacheReadInputTokens, u.CacheCreationInputTokens)
		return out
	}
	for _, it := range u.Iterations {
		add(it.InputTokens, it.OutputTokens, it.CacheReadInputTokens, it.CacheCreationInputTokens)
	}
	return out
}

func (p *Provider) classify(w *wire.Watch, err error) error {
	if stop := w.Interrupted(); stop != nil {
		return stop
	}
	var apiErr *sdk.Error
	if !errors.As(err, &apiErr) {
		return w.Transport(err)
	}
	e := &provider.Error{
		Provider: Name,
		Status:   apiErr.StatusCode,
		Code:     string(apiErr.Type()),
		Message:  service.Clean(apiErr.Message, p.cfg.APIKey),
	}
	// An error event inside a stream has the stream's 200, so the type decides.
	switch e.Code {
	case "authentication_error", "permission_error":
		e.Kind = provider.KindAuth
	case "rate_limit_error", "billing_error":
		e.Kind = provider.KindRateLimited
	case "timeout_error":
		e.Kind = provider.KindTimeout
	case "overloaded_error":
		e.Kind = provider.KindOverloaded
	case "invalid_request_error", "not_found_error", "request_too_large":
		e.Kind = provider.KindInvalidRequest
	case "api_error":
		e.Kind = provider.KindUnavailable
	default:
		e.Kind = provider.KindForStatus(apiErr.StatusCode)
	}
	// A spend limit the organisation set itself arrives as a 400.
	if strings.Contains(string(apiErr.ErrorCode()), "spend_limit") {
		e.Kind = provider.KindRateLimited
	}
	return e
}
