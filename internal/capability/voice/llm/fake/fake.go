// Package fake is a deterministic, scriptable provider for tests. Importing it
// registers the "fake" provider.
package fake

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
)

// Name is the registry name of this provider.
const Name = "fake"

// DefaultReply is what a provider without a script says on every turn.
const DefaultReply = "Hello! I am a pretend model."

// Chunk is one text delta, sent after its delay.
type Chunk struct {
	Text    string `json:"text"`
	DelayMS int    `json:"delay_ms,omitempty"`
}

// Turn scripts one call to Stream.
type Turn struct {
	Chunks    []Chunk        `json:"chunks,omitempty"`
	ToolCalls []llm.ToolCall `json:"tool_calls,omitempty"`
	// StopReason defaults to tool_use when ToolCalls is set and end otherwise.
	StopReason llm.StopReason `json:"stop_reason,omitempty"`
	Usage      llm.Usage      `json:"usage,omitzero"`
	// Err is returned after the chunks, for example
	// &provider.Error{Kind: provider.KindRateLimited}.
	Err error `json:"-"`
}

// Text scripts a finished reply delivered in the given deltas.
func Text(deltas ...string) Turn {
	t := Turn{}
	for _, d := range deltas {
		t.Chunks = append(t.Chunks, Chunk{Text: d})
	}
	return t
}

// Calls scripts a turn that calls tools.
func Calls(calls ...llm.ToolCall) Turn { return Turn{ToolCalls: calls} }

// Declined scripts a refusal.
func Declined() Turn { return Turn{StopReason: llm.StopDeclined} }

// Failed scripts an error.
func Failed(err error) Turn { return Turn{Err: err} }

// ErrExhausted is returned when the script has no turn left.
var ErrExhausted = errors.New("fake: no scripted turn left")

// Provider plays a script, one Turn per call.
type Provider struct {
	// Repeat starts the script over instead of failing when it runs out.
	Repeat bool

	forget   bool // a configured provider keeps no requests
	mu       sync.Mutex
	turns    []Turn
	next     int
	requests []llm.Request
}

// New returns a provider that plays turns in order.
func New(turns ...Turn) *Provider { return &Provider{turns: turns} }

// Requests returns the requests received so far.
func (p *Provider) Requests() []llm.Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.requests)
}

// Stream implements llm.Provider.
func (p *Provider) Stream(ctx context.Context, req llm.Request, onText func(string) error) (*llm.Response, error) {
	req.Messages = slices.Clone(req.Messages)
	req.Tools = slices.Clone(req.Tools)
	p.mu.Lock()
	if !p.forget {
		p.requests = append(p.requests, req)
	}
	if p.Repeat && p.next >= len(p.turns) {
		p.next = 0
	}
	if p.next >= len(p.turns) {
		p.mu.Unlock()
		return nil, ErrExhausted
	}
	turn := p.turns[p.next]
	p.next++
	p.mu.Unlock()

	if err := stopped(ctx); err != nil {
		return nil, err
	}
	var text strings.Builder
	for _, c := range turn.Chunks {
		if c.DelayMS > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(time.Duration(c.DelayMS) * time.Millisecond):
			}
		}
		if err := stopped(ctx); err != nil {
			return nil, err
		}
		text.WriteString(c.Text)
		if onText != nil && c.Text != "" {
			if err := onText(c.Text); err != nil {
				return nil, err
			}
		}
	}
	if err := stopped(ctx); err != nil {
		return nil, err
	}
	if turn.Err != nil {
		return nil, turn.Err
	}
	resp := &llm.Response{
		Message:    llm.Message{Role: llm.RoleAssistant, Text: text.String()},
		StopReason: turn.StopReason,
		Usage:      turn.Usage,
		Model:      Name,
	}
	if resp.StopReason == "" {
		resp.StopReason = llm.StopEnd
		if len(turn.ToolCalls) > 0 {
			resp.StopReason = llm.StopToolUse
		}
	}
	if resp.StopReason == llm.StopToolUse {
		resp.Message.ToolCalls = slices.Clone(turn.ToolCalls)
	}
	return resp, nil
}

// stopped mirrors how the real providers report a done context.
func stopped(ctx context.Context) error {
	err := ctx.Err()
	if errors.Is(err, context.DeadlineExceeded) {
		return &provider.Error{Kind: provider.KindTimeout, Provider: Name, Err: err}
	}
	return err
}

type settings struct {
	Turns []struct {
		Turn
		// Error is one of auth, rate_limited, timeout, overloaded,
		// invalid_request, bad_response or unavailable.
		Error string `json:"error,omitempty"`
	} `json:"turns,omitempty"`
}

var kinds = map[string]provider.ErrorKind{
	"unavailable": provider.KindUnavailable, "auth": provider.KindAuth, "rate_limited": provider.KindRateLimited,
	"timeout": provider.KindTimeout, "overloaded": provider.KindOverloaded,
	"invalid_request": provider.KindInvalidRequest, "bad_response": provider.KindBadResponse,
}

// open builds a provider from stored settings. Its script repeats.
func open(_ context.Context, cfg provider.Config, _ provider.Env) (llm.Provider, error) {
	var s settings
	if err := provider.DecodeSettings(cfg.Settings, &s); err != nil {
		return nil, err
	}
	p := New()
	p.Repeat, p.forget = true, true
	for _, t := range s.Turns {
		if t.Error != "" {
			kind, ok := kinds[t.Error]
			if !ok {
				return nil, errors.New("fake: unknown error kind " + t.Error)
			}
			t.Err = &provider.Error{Kind: kind, Provider: Name}
		}
		p.turns = append(p.turns, t.Turn)
	}
	if len(p.turns) == 0 {
		p.turns = []Turn{Text(DefaultReply)}
	}
	return p, nil
}

func init() { llm.Register(Name, open) }
