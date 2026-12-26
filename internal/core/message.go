package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ErrLinkNotEncrypted is returned when control is refused (a property write, a
// service call, or any message not known to be harmless) because the device's
// connection is not encrypted and its product does not allow control over such
// a link. Nothing reaches the device, and trying again does not help. A caller
// that waits for a ServiceReply gets the refusal there instead, as
// CodeLinkNotEncrypted.
var ErrLinkNotEncrypted = errors.New("core: control is refused because the connection of the device is not encrypted")

// CodeLinkNotEncrypted is the code of the ServiceError with which the platform
// refuses a ServiceCall or PropertySet for a device whose connection is not
// encrypted; see ErrLinkNotEncrypted.
const CodeLinkNotEncrypted = "link_not_encrypted"

// Codes of a command that failed, besides those a device or its adapter gives.
const (
	// CodeUnsupported: the device cannot take the command; nothing was sent.
	CodeUnsupported = "unsupported"
	// CodeNoAnswer is the code of an adapter that sent a command and cannot say
	// whether it was carried out.
	CodeNoAnswer = "no_answer"
	// CodeNoReply: the device did not answer in time.
	CodeNoReply = "no_reply"
	// CodeConnectionLost: the connection or the node was lost before the answer.
	CodeConnectionLost = "connection_lost"
	// CodePlatformError: the platform failed while running the command.
	CodePlatformError = "platform_error"
)

// Uncertain reports whether a command that failed with code may or may not have
// been carried out.
func Uncertain(code string) bool {
	switch code {
	case CodeNoAnswer, CodeNoReply, CodeConnectionLost, CodePlatformError:
		return true
	}
	return false
}

// ErrNotReady is returned for a request that waits for something the device has
// yet to do, such as saying what it offers, when that has not happened in time.
// Nothing has been sent, so the request may be made again later. The reason is
// wrapped beside it.
var ErrNotReady = errors.New("core: the device is not ready for this yet, and nothing was sent")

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
//
// Sub-devices: a connection authenticates as one device, but that device may be
// a gateway with others behind it, such as meters on a serial bus. The messages
// of the thing model (PropertyReport, PropertySet, Event, ServiceCall,
// ServiceReply) and Presence have a Sub field that names which of them they concern: the address of the device
// behind the connected one, as the gateway knows it (for example a Modbus slave
// number). Empty means the connected device itself. The address is only unique
// behind that gateway. A receiver that cannot address sub-devices must refuse
// (ErrUnsupported) or ignore a message with a Sub, never apply it to the
// connected device.
type Message interface {
	// MessageType is the stable name used on the bus.
	MessageType() string
}

// Quality says how far a property value can be trusted. A good value has none.
type Quality string

// The qualities.
const (
	// QualityBad: the device could not read the value, for example because the
	// instrument did not answer.
	QualityBad Quality = "bad"
	// QualityUncertain: there is a value, but it may be stale or out of range.
	QualityUncertain Quality = "uncertain"
)

// PropertyReport carries property values measured at one time, by property id.
// Up. A batch from a device is several reports, sent in the order they were
// measured; there is no batch message.
type PropertyReport struct {
	// Sub is the device behind the connected one; see Message.
	Sub    string                     `json:"sub,omitempty"`
	Values map[string]json.RawMessage `json:"values"`
	// At is when the device measured the values; zero means to use the time of
	// arrival.
	At time.Time `json:"at,omitzero"`
	// Quality lists only the properties whose value is not good. A bad property
	// may be absent from Values, and a consumer must not take a value that is
	// there for it as current.
	Quality map[string]Quality `json:"quality,omitempty"`
	// Backfill marks data that the device buffered during an outage and sends
	// late. It is history: consumers must not treat it as the current state. An
	// adapter must set it for such data: unmarked, what was measured under a
	// previous holder of the device passes for the next one's.
	Backfill bool `json:"backfill,omitempty"`
}

// Event is something that happened on the device. Up.
type Event struct {
	// Sub is the device behind the connected one; see Message.
	Sub    string          `json:"sub,omitempty"`
	ID     string          `json:"id"`
	Params json.RawMessage `json:"params,omitempty"`
	// At is when it happened, if the device knows the time.
	At time.Time `json:"at,omitzero"`
	// Backfill marks an event that the device buffered during an outage and
	// sends late. It is history: consumers must not treat it as happening now.
	Backfill bool `json:"backfill,omitempty"`
}

// PropertySet asks the device to change properties that its thing model marks
// as writable. Down. The device answers with a ServiceReply of the same ID.
type PropertySet struct {
	// ID pairs the request with its ServiceReply. The session runtime sets it.
	ID string `json:"id,omitempty"`
	// Sub is the device behind the connected one; see Message.
	Sub    string                     `json:"sub,omitempty"`
	Values map[string]json.RawMessage `json:"values"`
}

// ServiceCall asks the device to run a service of its thing model. Down.
type ServiceCall struct {
	// ID pairs the call with its ServiceReply. The session runtime sets it.
	ID string `json:"id,omitempty"`
	// Sub is the device behind the connected one; see Message.
	Sub       string          `json:"sub,omitempty"`
	Service   string          `json:"service"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

// ServiceReply answers a ServiceCall or a PropertySet. Up.
type ServiceReply struct {
	ID string `json:"id,omitempty"`
	// Sub is the device behind the connected one that answers, as in the call.
	Sub    string          `json:"sub,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	// Error is set when the device received the request but could not do it.
	Error *ServiceError `json:"error,omitempty"`
}

// SetResult is the Result of the reply to a PropertySet: the values that the
// device has taken. Beside an Error it says how far the device got.
type SetResult struct {
	Values map[string]json.RawMessage `json:"values"`
}

// ServiceError is a failure reported by the device itself, or the platform's
// refusal to ask it, such as CodeLinkNotEncrypted.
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

// MediaOpen starts a media stream on one track. Up, the device begins to send;
// down, the platform is about to. The frames follow as MediaFrame of the same
// track, encoded as the session's MediaParams say.
type MediaOpen struct {
	Direction Direction `json:"direction"`
	Track     Track     `json:"track,omitempty"`
	// Mode is only set for uplink audio streams.
	Mode ListenMode `json:"mode,omitempty"`
}

// MediaClose ends a media stream after its last frame. The streams of other
// tracks go on.
type MediaClose struct {
	Direction Direction `json:"direction"`
	Track     Track     `json:"track,omitempty"`
	// End, up, says that the conversation is over altogether, on a connection
	// that stays open for another one. What belongs to the conversation is to be
	// forgotten.
	End bool `json:"end,omitempty"`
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

// AttachmentKind says what an Attachment is.
type AttachmentKind string

// The attachment kinds.
const (
	AttachmentImage AttachmentKind = "image"
	AttachmentAudio AttachmentKind = "audio"
	AttachmentFile  AttachmentKind = "file"
)

// Attachment says that the device uploaded something out of band, such as a
// photograph, and that the bytes are in blob storage. It carries the reference,
// never the bytes. Up.
type Attachment struct {
	// ID identifies the upload.
	ID       string         `json:"id"`
	Kind     AttachmentKind `json:"kind"`
	MIMEType string         `json:"mime_type"`
	// BlobKey is where the bytes are. The platform chooses it when it takes the
	// upload; it is never taken from what the device says.
	BlobKey string `json:"blob_key"`
	Size    int64  `json:"size"` // bytes
	// Meta is what the protocol sent along, such as the question asked about a
	// photograph. Its members depend on the adapter.
	Meta json.RawMessage `json:"meta,omitempty"`
}

// Presence says that a device went online or offline. With a Sub, up, it is the
// gateway's word on whether a device behind it answers, and the session runtime
// records it. The connected device's own presence follows from its connection:
// no adapter reports it.
type Presence struct {
	// Sub is the device behind the connected one; see Message.
	Sub          string      `json:"sub,omitempty"`
	Online       bool        `json:"online"`
	ConnectionID string      `json:"connection_id,omitempty"`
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

// FirmwareUpgrade tells a connected device to install a version of its
// firmware. Down. Only adapters whose devices are told, not asked, send it.
type FirmwareUpgrade struct {
	Version   string `json:"version"`
	Component string `json:"component,omitempty"`
	URL       string `json:"url"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Force     bool   `json:"force,omitempty"`
}

// FirmwareCheck tells a connected device to look for its upgrade now, as by
// restarting, when its protocol only lets it ask. Down. Sent over the downlink
// it asks the session to see whether something is due, which it does when the
// device is idle.
type FirmwareCheck struct{}

// OTAStatus reports the progress of a firmware upgrade. Up.
type OTAStatus struct {
	Version string `json:"version"`
	// Component is the part of the firmware, "" for the main one.
	Component string   `json:"component,omitempty"`
	State     OTAState `json:"state"`
	Percent   int      `json:"percent,omitempty"`
	Error     string   `json:"error,omitempty"`
}

func (PropertyReport) MessageType() string { return "property.report" }
func (Event) MessageType() string          { return "event" }
func (PropertySet) MessageType() string    { return "property.set" }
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
func (FirmwareUpgrade) MessageType() string {
	return "firmware.upgrade"
}
func (FirmwareCheck) MessageType() string { return "firmware.check" }
func (Attachment) MessageType() string    { return "attachment" }

// SubOf returns the address of the device behind the connected one that m
// concerns, or "" when m is about the connected device.
func SubOf(m Message) string {
	switch m := m.(type) {
	case PropertyReport:
		return m.Sub
	case PropertySet:
		return m.Sub
	case Event:
		return m.Sub
	case ServiceCall:
		return m.Sub
	case ServiceReply:
		return m.Sub
	case Presence:
		return m.Sub
	}
	return ""
}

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
	decodable[PropertySet]()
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
	decodable[FirmwareUpgrade]()
	decodable[FirmwareCheck]()
	decodable[Attachment]()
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
