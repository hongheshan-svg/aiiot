package devicecontrol

import (
	"encoding/json"

	"github.com/hongheshan-svg/aiiot/internal/core"
)

// InputSchema is the schema of a service's arguments as a client is shown it; a
// service without a usable one takes an object.
func InputSchema(spec core.ServiceSpec) json.RawMessage {
	var object map[string]any
	if json.Unmarshal(spec.InputSchema, &object) != nil || object == nil {
		return json.RawMessage(`{"type":"object","properties":{}}`)
	}
	return spec.InputSchema
}
