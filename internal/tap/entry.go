// Package tap is the live message stream of a device: what an operator sees
// while bringing up hardware. It has two sides that meet on the bus.
//
// A gateway node runs a Hub. It captures only the devices somebody watches: for
// every other device the cost is one atomic load and a map lookup, without
// allocation or a lock. The node with the console's request opens a Stream,
// which keeps a lease alive on every gateway node, so no node needs to know
// where a device is connected. Nothing is stored.
//
// Secrets are removed here, at the gateway, before anything reaches the bus;
// see clean.go. What was said in a conversation travels hidden, and in full
// only while a watcher that may read it asks.
//
// docs/device-messages.md describes the whole.
package tap

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// The directions of an entry. Lifecycle entries have none.
const (
	Up   = "up"   // from the device
	Down = "down" // to the device
)

// The kinds of entries.
const (
	KindCheckIn    = "check_in"
	KindActivation = "activation"
	KindConnect    = "connect"
	KindDisconnect = "disconnect"
	KindHello      = "hello"
	KindListen     = "listen"
	KindText       = "text"
	KindTool       = "tool"
	KindProperty   = "property"
	KindCommand    = "command"
	KindResult     = "result"
	KindFirmware   = "firmware"
	KindPresence   = "presence"
	KindControl    = "control"
	KindAudio      = "audio"
	KindFrame      = "frame"
	KindError      = "error"
)

// Entry is one line of the stream.
type Entry struct {
	// At is the time on the server, in UTC.
	At        time.Time `json:"at"`
	Direction string    `json:"direction,omitempty"`
	Transport string    `json:"transport,omitempty"`
	Kind      string    `json:"kind"`
	// Name says which message of its kind it is, such as "listen.start" or
	// "tools/call".
	Name string `json:"name,omitempty"`
	// Size is that of the message on the wire, in bytes.
	Size int `json:"size,omitempty"`
	// Sub is the address of the device behind the connected one that the entry
	// is about.
	Sub string `json:"sub,omitempty"`
	// Hex is a binary frame as it was.
	Hex   string `json:"hex,omitempty"`
	Audio *Audio `json:"audio,omitempty"`
	// Body is what Value and the rules of this package returned. It is never
	// filled by hand with what a device sent. The bus and the browser get it as
	// JSON.
	Body any `json:"body,omitempty"`
}

// Audio is one second of sound in one direction; the sound itself is never
// carried.
type Audio struct {
	Frames     int `json:"frames"`
	Bytes      int `json:"bytes"`
	DurationMS int `json:"duration_ms"`
}

// The subjects. Neither is captured by a stream.
const (
	controlSubject = "tap.watch"
	dataPrefix     = "tap.data."
)

func dataSubject(device uuid.UUID) string { return dataPrefix + device.String() }

// control renews or ends a watch on the gateway nodes.
type control struct {
	Watch   uuid.UUID `json:"watch"`
	Tenant  uuid.UUID `json:"tenant"`
	Device  uuid.UUID `json:"device"`
	Content bool      `json:"content,omitempty"`
	TTLMS   int64     `json:"ttl_ms,omitempty"`
	Stop    bool      `json:"stop,omitempty"`
}

// batch is what a gateway node publishes about a device.
type batch struct {
	Tenant uuid.UUID `json:"tenant"`
	// Entry has what was said hidden; Full is its body with that shown, sent
	// only while a watcher asks for it.
	Entry *wireEntry      `json:"entry,omitempty"`
	Full  json.RawMessage `json:"full,omitempty"`
	// Lost is how many entries the gateway node had to drop before this one.
	Lost int `json:"lost,omitempty"`
}

type wireEntry struct {
	Entry
	Body json.RawMessage `json:"body,omitempty"`
}
