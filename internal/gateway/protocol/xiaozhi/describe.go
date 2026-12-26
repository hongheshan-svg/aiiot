package xiaozhi

// What the messages of the firmware are, for the live message stream of a
// device. The fields that may be shown are listed here, after
// docs/reference/xiaozhi-esp32; everything else appears by name, type and
// length only.

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

var (
	_ protocol.FrameDescriber = (*adapter)(nil)

	features = tap.Object(map[string]tap.Rule{"mcp": tap.Ident, "aec": tap.Ident, "glyph_push": tap.Ident,
		"udp_probe": tap.Ident, "mcp_20260728": tap.Ident})
	textFont = tap.Object(map[string]tap.Rule{"bundle": tap.Ident, "charset": tap.Ident, "size": tap.Ident, "bpp": tap.Ident})
	sound    = tap.Object(map[string]tap.Rule{"format": tap.Enum("opus", "pcm"), "sample_rate": tap.Ident, "channels": tap.Ident,
		"frame_duration": tap.Ident})
)

// message is the rule of the messages of one type, and the kind they are.
type message struct {
	kind   string
	fields map[string]tap.Rule
}

// messages are those of both directions, by their type. What a device or a
// model may choose freely is content; a word of the protocol is one of a list.
var messages = map[string]message{
	"hello": {tap.KindHello, map[string]tap.Rule{"version": tap.Ident, "transport": tap.Enum("websocket", "udp"),
		"features": features, "audio_params": sound, "text_font": textFont,
		"udp": tap.Object(map[string]tap.Rule{"server": tap.Ident, "port": tap.Value, "encryption": tap.Ident,
			"key": tap.Secret, "nonce": tap.Secret}),
		"mqtt": tap.Secret}},
	"listen": {tap.KindListen, map[string]tap.Rule{"state": tap.Enum(states["listen"]...),
		"mode": tap.Enum("auto", "manual", "realtime"), "text": tap.Text}},
	"abort":   {tap.KindControl, map[string]tap.Rule{"reason": tap.Enum("wake_word_detected")}},
	"goodbye": {tap.KindControl, nil},
	"stt":     {tap.KindText, map[string]tap.Rule{"text": tap.Text}},
	"tts": {tap.KindText, map[string]tap.Rule{"state": tap.Enum(states["tts"]...), "text": tap.Text,
		"glyph_push": tap.Hidden}},
	"llm":    {tap.KindText, map[string]tap.Rule{"emotion": tap.Text, "text": tap.Text}},
	"mcp":    {tap.KindTool, map[string]tap.Rule{"payload": tap.Hidden}},
	"system": {tap.KindCommand, map[string]tap.Rule{"command": tap.Enum("reboot")}},
	"alert":  {tap.KindCommand, map[string]tap.Rule{"status": tap.Text, "message": tap.Text, "emotion": tap.Text}},
	"notify": {tap.KindCommand, map[string]tap.Rule{"audio_url": tap.Link,
		"subtitles": tap.List(tap.Object(map[string]tap.Rule{"start_ms": tap.Value, "text": tap.Text}))}},
	"custom": {tap.KindCommand, map[string]tap.Rule{"payload": tap.Hidden}},
}

// states are those a message of a type may be in, which its entry is named
// after.
var states = map[string][]string{
	"listen": {"start", "stop", "detect"},
	"tts":    {"start", "stop", "sentence_start", "sentence_end"},
}

// envelope are the fields of every message.
var envelope = map[string]tap.Rule{"type": tap.Ident, "session_id": tap.Ident}

// rule is that of a message of a type.
func (m message) rule() tap.Rule {
	fields := maps.Clone(envelope)
	maps.Copy(fields, m.fields)
	return tap.Object(fields)
}

type describer struct{ tools tap.Tools }

// Describer implements protocol.FrameDescriber. What the device said before
// about its tools tells which arguments are declared.
func (a *adapter) Describer(ctx context.Context, p protocol.Peer) tap.Describer {
	d := &describer{}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	row, err := a.store.Client(ctx).Device.Query().Where(entdevice.ID(p.Device.DeviceID)).WithProduct().Only(ctx)
	if err == nil {
		var offer device.Offer
		if offer, err = device.Describe(ctx, a.store, row); err == nil {
			for _, s := range offer.Model.Services {
				d.tools.Declare(s.ID, s.InputSchema)
			}
		}
	}
	if err != nil {
		a.log.Debug("could not read the tools of a watched device", "device", p.Device.DeviceID.String(), "error", err)
	}
	return d
}

// Messages implements tap.Describer: the frames say it all.
func (d *describer) Messages() bool { return false }

// Frame implements tap.Describer.
func (d *describer) Frame(_ bool, data []byte) []tap.Entry {
	v, ok := tap.Decode(data)
	m, isObject := v.(map[string]any)
	if !ok || !isObject {
		var body any = tap.Unreadable(data)
		if ok {
			body = tap.Shape(v)
		}
		return []tap.Entry{{Kind: tap.KindError, Name: "unreadable message", Size: len(data), Body: body}}
	}
	name, _ := m["type"].(string)
	known, found := messages[name]
	if !found {
		// Neither the type nor anything else of it is a word of the protocol.
		fields := map[string]tap.Rule{"type": tap.Hidden, "session_id": tap.Ident}
		return []tap.Entry{{Kind: tap.KindFrame, Name: "unknown message", Size: len(data), Body: tap.Object(fields).Apply(m)}}
	}
	if name == "mcp" {
		if payload, isMap := m["payload"].(map[string]any); isMap {
			raw, err := json.Marshal(payload)
			if err == nil {
				e := tap.MCP(raw, &d.tools)
				e.Size = len(data)
				return []tap.Entry{e}
			}
		}
	}
	body := known.rule().Apply(m)
	if state, _ := m["state"].(string); slices.Contains(states[name], state) {
		name += "." + state
	}
	return []tap.Entry{{Kind: known.kind, Name: name, Size: len(data), Body: body}}
}

// The check-in and the activation are HTTP requests.
var (
	checkInBody = tap.Object(map[string]tap.Rule{
		"version": tap.Value, "language": tap.Value, "flash_size": tap.Value, "minimum_free_heap_size": tap.Value,
		"mac_address": tap.Value, "uuid": tap.Secret, "chip_model_name": tap.Value,
		"chip_info": tap.Object(map[string]tap.Rule{"model": tap.Value, "cores": tap.Value, "revision": tap.Value,
			"features": tap.Value}),
		"application": tap.Object(map[string]tap.Rule{"name": tap.Value, "version": tap.Value,
			"compile_time": tap.Value, "idf_version": tap.Value, "elf_sha256": tap.Exact}),
		"ota": tap.Object(map[string]tap.Rule{"label": tap.Value}),
		"board": tap.Object(map[string]tap.Rule{"type": tap.Value, "name": tap.Value, "revision": tap.Value,
			"rssi": tap.Value, "channel": tap.Value, "ip": tap.Value, "mac": tap.Value, "ssid": tap.Secret,
			"manufacturer": tap.Value}),
		"device_id": tap.Value, "display": tap.Hidden, "partition_table": tap.Hidden, "protocol": tap.Hidden,
	})
	checkInAnswer = tap.Object(map[string]tap.Rule{
		"message":     tap.Value,
		"device_id":   tap.Value,
		"server_time": tap.Object(map[string]tap.Rule{"timestamp": tap.Value, "timezone_offset": tap.Value}),
		"firmware":    tap.Object(map[string]tap.Rule{"version": tap.Value, "url": tap.Link, "force": tap.Value}),
		"websocket":   tap.Object(map[string]tap.Rule{"url": tap.Link, "token": tap.Secret, "version": tap.Value}),
		// The message the device shows ends with the code.
		"activation": tap.Object(map[string]tap.Rule{"code": tap.Secret, "message": tap.Secret, "challenge": tap.Secret,
			"timeout_ms": tap.Value}),
		"mqtt": tap.Secret,
	})
	activateBody = tap.Object(map[string]tap.Rule{"algorithm": tap.Value, "serial_number": tap.Value,
		"challenge": tap.Secret, "hmac": tap.Secret})
)

// headers are those of a check-in that may be shown; of the others only that
// they were there.
func headers(h http.Header) map[string]any {
	out := map[string]any{}
	for _, name := range []string{"Activation-Version", "Device-Id", "Serial-Number", "User-Agent",
		"Accept-Language"} {
		if v := h.Get(name); v != "" {
			out[name] = tap.Scrub(v)
		}
	}
	for _, name := range []string{"Authorization", "Client-Id"} {
		if h.Get(name) != "" {
			out[name] = tap.Secret.Apply("")
		}
	}
	return out
}

const transportHTTP = "http"

// exchange is a request of a device over HTTP, kept to be shown with its
// answer.
type exchange struct {
	at     time.Time
	header http.Header
	body   []byte
	// own is the client id on record of the device.
	own string
}

// show adds a request and its answer to the stream of a watched device.
func (a *adapter) show(tenant, deviceID uuid.UUID, kind, name string, x exchange, request tap.Rule, status int, answer any) {
	w := a.tap.Watched(tenant, deviceID)
	if w == nil {
		return
	}
	// With the MAC address it gets an active device its token. The one on
	// record is the device's own; the one of the request may be anybody's.
	w.WithholdOwn(x.own)
	w.Withhold(x.header.Get("Client-Id"))
	body := map[string]any{"headers": headers(x.header)}
	if len(x.body) > 0 {
		body["body"] = tap.Clean(x.body, request)
	}
	w.Emit(tap.Entry{At: x.at, Direction: tap.Up, Transport: transportHTTP, Kind: kind, Name: name, Size: len(x.body), Body: body})
	raw, err := json.Marshal(answer)
	if err != nil {
		return
	}
	reply := map[string]any{"status": status, "body": tap.Clean(raw, checkInAnswer)}
	w.Emit(tap.Entry{Direction: tap.Down, Transport: transportHTTP, Kind: kind, Name: name + " answer", Size: len(raw), Body: reply})
	if o, ok := answer.(otaResponse); ok && o.Firmware.URL != "" {
		w.Emit(tap.Entry{Direction: tap.Down, Transport: transportHTTP, Kind: tap.KindFirmware, Name: "firmware offer",
			Body: map[string]any{"version": tap.Scrub(o.Firmware.Version), "force": o.Firmware.Force}})
	}
}

// showUnreadable shows a request whose body could not be read, to whoever
// watches the device that the headers name.
func (a *adapter) showUnreadable(c caller, kind, name string, x exchange, rule tap.Rule) {
	a.showKnown(c, kind, name, x, rule, http.StatusBadRequest, map[string]string{"message": "malformed body"})
}

func (a *adapter) showActivation(c caller, x exchange, status int) {
	a.showKnown(c, tap.KindActivation, "activate", x, activateBody, status, struct{}{})
}

// showKnown is show for a request that has not looked its device up. It does
// so only while some device is watched.
func (a *adapter) showKnown(c caller, kind, name string, x exchange, rule tap.Rule, status int, answer any) {
	if !a.tap.Any() {
		return
	}
	st, err := a.devices.Lookup(c.ctx, c.target.product.ID, c.mac, c.clientID)
	if err != nil || st.Device == nil {
		return
	}
	x.own = st.Device.ClientID
	a.show(c.target.product.TenantID, st.Device.ID, kind, name, x, rule, status, answer)
}
