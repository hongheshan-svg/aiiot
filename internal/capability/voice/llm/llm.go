// Package llm is the language-model layer of the voice pipeline: a
// vendor-neutral contract for one streamed model turn, and a registry of
// providers. Providers live in subpackages and register themselves; business
// code depends only on this package and on package provider, which holds the
// configuration and errors common to all voice vendors. No language option is
// needed: the pipeline writes the language into the system prompt.
//
// The caller owns the tool loop. One Stream call is one model turn. When the
// turn stops with StopToolUse, the caller appends Response.Message unchanged,
// then one RoleTool message with a result for every call, and calls Stream
// again.
//
// While such a loop is in progress the caller must keep System, Tools and all
// earlier messages exactly as they were: snapshot the persona and the device's
// tool list when the loop starts, and do not trim or summarise history in the
// middle of it. Some models reject replayed reasoning whose context changed.
// Across turns only plain text is kept (Role and Text); Replay is never stored.
package llm

import (
	"context"
	"encoding/json"
)

// Role says who a Message is from.
type Role string

// The roles a conversation uses. The system prompt is not a message; it is
// Request.System.
const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	// RoleTool carries the results of the previous assistant message's calls.
	RoleTool Role = "tool"
)

// Message is one entry of the conversation.
type Message struct {
	Role Role
	// Text is the spoken content of a user or assistant message.
	Text string
	// Images are pictures of a user message, for a model that sees them.
	Images []Image
	// ToolCalls are the calls an assistant message made.
	ToolCalls []ToolCall
	// ToolResults answer those calls, in a RoleTool message.
	ToolResults []ToolResult
	// Replay is owned by the provider that produced an assistant message and
	// holds what that provider must see again inside a tool loop, such as
	// signed reasoning blocks. It is opaque, lives only in memory and is
	// ignored by other providers. When a provider recognises it, it is sent in
	// place of Text and ToolCalls.
	Replay any
}

// Image is a picture for the model to look at.
type Image struct {
	// MediaType is image/png, image/jpeg, image/gif or image/webp.
	MediaType string
	Data      []byte
}

// ToolCall is a request from the model to run a tool.
type ToolCall struct {
	ID   string
	Name string
	// Arguments is a JSON object. It has not been validated against the
	// tool's schema.
	Arguments json.RawMessage
}

// ToolResult is the outcome of one ToolCall.
type ToolResult struct {
	CallID  string
	Content string
	IsError bool
}

// Tool describes a callable tool, typically taken from the device's own list.
type Tool struct {
	// Name may contain characters a vendor rejects, such as the dots in
	// "self.audio_speaker.set_volume". Providers translate it on the wire and
	// report calls under this name.
	Name        string
	Description string
	// InputSchema is the JSON Schema of the arguments object. Empty means no
	// arguments.
	InputSchema json.RawMessage
}

// Request is one model turn.
type Request struct {
	// System is the system prompt, for example the character's persona.
	System   string
	Messages []Message
	Tools    []Tool
	// MaxTokens caps the generated tokens, reasoning included. Zero means the
	// provider's configured default.
	MaxTokens int
	// OnThinking, which may be nil, is called on the calling goroutine of
	// Stream when the model shows that it is reasoning before or between its
	// text. A model may report this often, or only once. The reasoning itself
	// is deliberately not passed on.
	OnThinking func()
}

// StopReason says why a turn ended.
type StopReason string

// Stop reasons.
const (
	// StopEnd means the model finished.
	StopEnd StopReason = "end"
	// StopToolUse means the model waits for the results of Message.ToolCalls.
	StopToolUse StopReason = "tool_use"
	// StopLength means the token or context limit cut the reply off.
	StopLength StopReason = "length"
	// StopDeclined means the model or a safety system refused. It is an
	// ordinary result: discard any text already received for this turn, do not
	// store it, and say something gentle instead.
	StopDeclined StopReason = "declined"
)

// Usage counts the tokens of one turn, as billed.
type Usage struct {
	// InputTokens includes the cached tokens below.
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
}

// Response is the result of a turn.
type Response struct {
	// Message is the assistant message. ToolCalls is set only when StopReason
	// is StopToolUse, so a call that was cut off or refused is never run.
	Message    Message
	StopReason StopReason
	// DeclineReason is the vendor's category or code for StopDeclined, if it
	// gave one. It is for logs, never for speech.
	DeclineReason string
	Usage         Usage
	// Model is the model that answered, which may be a fallback.
	Model string
}

// Provider runs model turns. Implementations are safe for concurrent use.
type Provider interface {
	// Stream runs one turn. onText, which may be nil, receives each text delta
	// in order on the calling goroutine; an error from it aborts the turn and
	// is returned unchanged.
	//
	// Cancelling ctx stops the stream at once: onText is not called again and
	// the error matches context.Canceled. Other failures are *provider.Error.
	//
	// On success the Response is non-nil and the error nil. On failure the
	// Response is nil if nothing was received; otherwise it carries only Model
	// and the Usage seen so far, for metering.
	Stream(ctx context.Context, req Request, onText func(delta string) error) (*Response, error)
}

// Warmer is a Provider that can open its connection ahead of a request, so that
// the request does not wait for the handshake. Warm returns when done and says
// nothing about failures: the request will.
type Warmer interface {
	Warm(ctx context.Context)
}
