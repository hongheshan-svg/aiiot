package voice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
)

// deviceTools offers the services of the connected device to the model. The
// model acts for whoever is speaking, often a child, so it gets neither those
// that only a user may ask for nor those that the operator hides from users.
// What the product declares comes first, and so has precedence when there is
// more than fits.
type deviceTools struct{}

func offered(s core.ServiceSpec) bool { return !s.UserOnly && !s.Hidden }

func (deviceTools) List(_ context.Context, s capability.Session) ([]Tool, error) {
	var out []Tool
	for _, spec := range s.Services() {
		if !offered(spec) {
			continue
		}
		description := spec.Description
		if description == "" {
			description = spec.Name
		}
		out = append(out, Tool{Tool: llm.Tool{Name: spec.ID, Description: description, InputSchema: spec.InputSchema}})
	}
	return out, nil
}

func (deviceTools) Call(ctx context.Context, s capability.Session, call llm.ToolCall) (string, error) {
	spec, ok := core.ThingModel{Services: s.Services()}.Service(call.Name)
	if !ok || !offered(spec) {
		return "", errors.New("the device has no such tool")
	}
	if err := device.CheckServiceArguments(spec, call.Arguments); err != nil {
		return "", err
	}
	reply, err := s.Call(ctx, core.ServiceCall{Service: call.Name, Arguments: call.Arguments})
	code := ""
	if reply.Error != nil {
		code = reply.Error.Code
	}
	switch {
	case errors.Is(err, core.ErrLinkNotEncrypted), code == core.CodeLinkNotEncrypted:
		return "", errors.New("the device cannot be controlled over its present connection; do not try again in this conversation")
	case errors.Is(err, core.ErrUnsupported):
		return "", errors.New("the device cannot do this")
	case err != nil:
		return "", fmt.Errorf("the device did not answer, so it may or may not have done it: %w", err)
	case reply.Error != nil:
		return "", errors.New(reply.Error.Message)
	}
	var text string
	if json.Unmarshal(reply.Result, &text) == nil {
		return text, nil
	}
	if len(reply.Result) == 0 {
		return "done", nil
	}
	return string(reply.Result), nil
}
