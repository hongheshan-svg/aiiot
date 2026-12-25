package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ErrUnsupported is returned by a session for a message that its protocol, or
// this device, has no way to express.
var ErrUnsupported = errors.New("core: message not supported by the device protocol")

// Message is one of the types in this package, always passed by value. Up means
// from the device, down means to the device. Receivers switch on the type and
// ignore what they do not handle, since the set grows.
//
// The dialog messages map to xiaozhi like this, and other protocols should
// follow the same meaning:
//
//	MediaOpen up      listen start (mode)     MediaOpen down    tts start
//	MediaClose up     listen stop             MediaClose down   tts stop
//	MediaAbort up     abort                   Transcript user   stt
//	WakeWord up       listen detect           Transcript assistant  tts sentence_start
//	MCP               mcp                     Emotion down      llm
//	Native down       system, alert, notify, custom
type Message interface {
	// MessageType is the stable name used on the bus.
	MessageType() string
}

// PropertyReport carries current property values, by property id. Up.
type PropertyReport struct {
	Values map[string]json.RawMessage `json:"values"`
}

// Event is something that happened on the device. Up.
type Event struct {
	ID     string          `json:"id"`
	Params json.RawMessage `json:"params,omitempty"`
	// At is when it happened, if the device knows the time.
	At time.Time `json:"at,omitzero"`
}

// ServiceCall asks the device to run a service of its thing model. Down.
type ServiceCall struct {
	// ID pairs the call with its ServiceReply. The session runtime sets it.
	ID        string          `json:"id,omitempty"`
	Service   string          `json:"service"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

// ServiceReply answers a ServiceCall. Up.
type ServiceReply struct {
	ID     string          `json:"id,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	// Error is set when the device received the call but could not do it.
	Error *ServiceError `json:"error,omitempty"`
}

// ServiceError is a failure reported by the device itself.
type ServiceError struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
}

func (e *ServiceError) Error() string { return "device: " + e.Message }

// Direction is the direction of a media stream.
type Direction string

// The directions.
const (
	Up   Direction = "up"
	Down Direction = "down"
)

// ListenMode says who ends an uplink stream.
type ListenMode string

// The listen modes.
const (
	// ListenAuto: the platform detects the end of speech.
	ListenAuto ListenMode = "auto"
	// ListenManual: the device sends MediaClose, as with push-to-talk.
	ListenManual ListenMode = "manual"
	// ListenRealtime: the stream stays open while the platform speaks. The
	// device cancels the echo.
	ListenRealtime ListenMode = "realtime"
)

// MediaOpen starts a media stream. Up, the device begins to send audio; down,
// the platform is about to. The frames follow as MediaFrame, encoded as the
// session's MediaParams say.
type MediaOpen struct {
	Direction Direction `json:"direction"`
	// Mode is only set for uplink streams.
	Mode ListenMode `json:"mode,omitempty"`
}

// MediaClose ends a media stream after its last frame.
type MediaClose struct {
	Direction Direction `json:"direction"`
}

// MediaAbort is the device interrupting the platform: stop speaking at once,
// drop what is queued and cancel the work behind it. Up.
type MediaAbort struct {
	Reason string `json:"reason,omitempty"`
}

// WakeWord reports a wake word the device detected by itself. Up.
type WakeWord struct {
	Text string `json:"text"`
}

// Role is the speaker of a Transcript.
type Role string

// The roles.
const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Transcript is text for the device to show: what it heard the user say, or the
// sentence whose audio starts now. Down.
type Transcript struct {
	Role Role   `json:"role"`
	Text string `json:"text"`
}

// Emotion sets the expression the device shows. Down.
type Emotion struct {
	Name string `json:"name"`
	// Text is an optional emoji for the same mood.
	Text string `json:"text,omitempty"`
}

// MCP is a JSON-RPC message between the platform as MCP client and the device
// as MCP server. Both directions.
type MCP struct {
	Payload json.RawMessage `json:"payload"`
}

// Native is a message in the vocabulary of one adapter, for features that have
// no uniform form. Its users depend on that adapter. Both directions.
type Native struct {
	Name    string          `json:"name"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// Presence says that a device went online or offline.
type Presence struct {
	Online       bool        `json:"online"`
	ConnectionID string      `json:"connection_id"`
	Reason       CloseReason `json:"reason,omitempty"` // when offline
	At           time.Time   `json:"at"`
}

// OTAState is the progress of a firmware upgrade on the device.
type OTAState string

// The states, matching OTARecord.status in docs/domain-model.md.
const (
	OTADownloading OTAState = "downloading"
	OTASucceeded   OTAState = "succeeded"
	OTAFailed      OTAState = "failed"
)

// OTAStatus reports the progress of a firmware upgrade. Up.
type OTAStatus struct {
	Version string   `json:"version"`
	State   OTAState `json:"state"`
	Percent int      `json:"percent,omitempty"`
	Error   string   `json:"error,omitempty"`
}

func (PropertyReport) MessageType() string { return "property.report" }
func (Event) MessageType() string          { return "event" }
func (ServiceCall) MessageType() string    { return "service.call" }
func (ServiceReply) MessageType() string   { return "service.reply" }
func (MediaOpen) MessageType() string      { return "media.open" }
func (MediaClose) MessageType() string     { return "media.close" }
func (MediaAbort) MessageType() string     { return "media.abort" }
func (MediaFrame) MessageType() string     { return "media.frame" }
func (WakeWord) MessageType() string       { return "wake_word" }
func (Transcript) MessageType() string     { return "transcript" }
func (Emotion) MessageType() string        { return "emotion" }
func (MCP) MessageType() string            { return "mcp" }
func (Native) MessageType() string         { return "native" }
func (Presence) MessageType() string       { return "presence" }
func (OTAStatus) MessageType() string      { return "ota.status" }

var decoders = map[string]func(json.RawMessage) (Message, error){}

func decodable[T Message]() {
	var zero T
	decoders[zero.MessageType()] = func(raw json.RawMessage) (Message, error) {
		var m T
		err := json.Unmarshal(raw, &m)
		return m, err
	}
}

func init() {
	decodable[PropertyReport]()
	decodable[Event]()
	decodable[ServiceCall]()
	decodable[ServiceReply]()
	decodable[MediaOpen]()
	decodable[MediaClose]()
	decodable[MediaAbort]()
	decodable[WakeWord]()
	decodable[Transcript]()
	decodable[Emotion]()
	decodable[MCP]()
	decodable[Native]()
	decodable[Presence]()
	decodable[OTAStatus]()
}

type envelope struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// Marshal encodes a message for the bus. Media frames are refused: audio stays
// on the node that holds the connection.
func Marshal(m Message) ([]byte, error) {
	if m == nil {
		return nil, errors.New("core: marshal: nil message")
	}
	if _, ok := decoders[m.MessageType()]; !ok {
		return nil, fmt.Errorf("core: marshal: %s does not travel over the bus", m.MessageType())
	}
	data, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("core: marshal %s: %w", m.MessageType(), err)
	}
	return json.Marshal(envelope{Type: m.MessageType(), Data: data})
}

// Unmarshal decodes what Marshal produced. The result has the value type, such
// as ServiceCall, not a pointer. An unknown type is ErrUnsupported: it comes
// from a newer node.
func Unmarshal(b []byte) (Message, error) {
	var e envelope
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, fmt.Errorf("core: unmarshal: %w", err)
	}
	decode, ok := decoders[e.Type]
	if !ok {
		return nil, fmt.Errorf("%w: unknown type %q", ErrUnsupported, e.Type)
	}
	m, err := decode(e.Data)
	if err != nil {
		return nil, fmt.Errorf("core: unmarshal %s: %w", e.Type, err)
	}
	return m, nil
}
