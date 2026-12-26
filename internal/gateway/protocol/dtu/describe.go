package dtu

// What a DTU sends and receives, for the live message stream of the gateway:
// the frames on the bus as hex with what they were decoded to, and the lines of
// the protocol (docs/protocol-dtu.md) with their secrets removed. Readings and
// writes of the meters come from the runtime as messages of package core.

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"sync"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/modbus"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

const (
	transportTCP = string(kindTCP)
	// maxPending bounds the bytes of an answer that are waited for: the largest
	// Modbus RTU frame.
	maxPending = 256
	// textRun is how many printable bytes in a row make noise look like text,
	// which is not shown: a module that talks to itself may say anything.
	textRun = 8
)

var (
	_ protocol.FrameDescriber = (*adapter)(nil)

	answerLine = tap.Object(map[string]tap.Rule{"dtu": tap.Value, "ok": tap.Value, "error": tap.Value,
		"time": tap.Value, "heartbeat_s": tap.Value, "proof": tap.Secret})
	upgradeLine = tap.Object(map[string]tap.Rule{"version": tap.Value, "component": tap.Value, "url": tap.Link,
		"size": tap.Value, "sha256": tap.Exact, "force": tap.Value})
	reportLine = tap.Object(map[string]tap.Rule{"version": tap.Value, "component": tap.Value, "state": tap.Value,
		"percent": tap.Value, "error": tap.Value})
	helloLine = tap.Object(map[string]tap.Rule{"dtu": tap.Value, "product": tap.Value, "serial": tap.Value,
		"ts": tap.Value, "nonce": tap.Secret, "mac": tap.Secret, "upgrade": tap.Value, "fw": tap.Value,
		"board": tap.Value, "components": tap.Map(tap.Value)})
)

type describer struct {
	mu      sync.Mutex
	pending []byte // of an answer that has not arrived whole
}

// Describer implements protocol.FrameDescriber.
func (a *adapter) Describer(context.Context, protocol.Peer) tap.Describer { return &describer{} }

// Messages implements tap.Describer: registers say nothing without the point
// table.
func (d *describer) Messages() bool { return true }

// Frame implements tap.Describer. What the DTU sends arrives in pieces as the
// network cuts it, so an answer may take several.
func (d *describer) Frame(up bool, data []byte) []tap.Entry {
	d.mu.Lock()
	defer d.mu.Unlock()
	if up {
		d.pending = append(d.pending, data...)
		return d.take(false)
	}
	switch {
	case bytes.HasPrefix(data, upgradePrefix):
		return []tap.Entry{{Kind: tap.KindFirmware, Name: "firmware offer", Size: len(data),
			Body: tap.Clean(bytes.TrimSpace(data[len(upgradePrefix):]), upgradeLine)}}
	case len(data) > 0 && data[0] == '{':
		return []tap.Entry{{Kind: tap.KindHello, Name: "accept", Size: len(data),
			Body: tap.Clean(bytes.TrimSpace(data), answerLine)}}
	}
	out := d.take(true) // what was not completed before the next request is lost
	return append(out, frameEntry(data, "request", describeRequest(data)))
}

// take turns what has arrived into entries; with all set, what is left as well.
func (d *describer) take(all bool) (out []tap.Entry) {
	for len(d.pending) > 0 {
		b := d.pending
		n, entry, wait := next(b)
		if wait && !all && len(b) <= maxPending {
			break
		}
		if wait || n == 0 {
			n, entry = len(b), noise(b)
		}
		out = append(out, entry)
		d.pending = b[n:]
	}
	if len(d.pending) == 0 {
		d.pending = nil
	}
	return out
}

// next recognises what b begins with. wait: it may be the start of something.
func next(b []byte) (n int, e tap.Entry, wait bool) {
	switch {
	case b[0] == 0xFF:
		switch {
		case bytes.HasPrefix(b, heartbeat):
			return len(heartbeat), tap.Entry{Kind: tap.KindControl, Name: "keep-alive", Size: len(heartbeat)}, false
		case bytes.HasPrefix(heartbeat, b) || bytes.HasPrefix(reportPrefix, b):
			return 0, e, true
		case bytes.HasPrefix(b, reportPrefix):
			end := bytes.IndexByte(b[:min(len(b), maxReport)], '\n')
			if end < 0 {
				return 0, e, len(b) < maxReport
			}
			return end + 1, tap.Entry{Kind: tap.KindFirmware, Name: "upgrade report", Size: end + 1,
				Body: tap.Clean(b[len(reportPrefix):end], reportLine)}, false
		}
		return 0, e, false
	case len(b) < 3:
		return 0, e, true
	}
	switch fn := b[1]; {
	case fn&0x80 != 0:
		n = 5
	case fn >= 1 && fn <= 4:
		n = 5 + int(b[2])
	case fn == 5 || fn == 6 || fn == 15 || fn == 16:
		n = 8
	default:
		return 0, e, false
	}
	if len(b) < n {
		return 0, e, true
	}
	if !intact(b[:n]) {
		return 0, e, false
	}
	return n, frameEntry(b[:n], "answer", describeAnswer(b[:n])), false
}

func intact(b []byte) bool {
	return len(b) >= 4 && binary.LittleEndian.Uint16(b[len(b)-2:]) == modbus.CRC(b[:len(b)-2])
}

func frameEntry(b []byte, name string, body any) tap.Entry {
	return tap.Entry{Kind: tap.KindFrame, Name: "modbus " + name, Size: len(b), Hex: hex.EncodeToString(b), Body: body}
}

// noise is what is no frame. Only its length is shown if it could be text.
func noise(b []byte) tap.Entry {
	e := tap.Entry{Kind: tap.KindFrame, Name: "not a frame", Size: len(b)}
	run := 0
	for _, c := range b {
		if c < 0x20 || c > 0x7e {
			run = 0
			continue
		}
		if run++; run >= textRun {
			e.Body = map[string]any{"text": "not shown"}
			return e
		}
	}
	e.Hex = hex.EncodeToString(b[:min(len(b), maxPending)])
	return e
}

func registers(b []byte) []int {
	out := make([]int, 0, len(b)/2)
	for ; len(b) >= 2; b = b[2:] {
		out = append(out, int(binary.BigEndian.Uint16(b)))
	}
	return out
}

func describeRequest(b []byte) any {
	if !intact(b) || len(b) < 8 {
		return map[string]any{"crc": "wrong or incomplete"}
	}
	out := map[string]any{"unit": int(b[0]), "function": int(b[1]), "address": int(binary.BigEndian.Uint16(b[2:]))}
	switch b[1] {
	case 5, 6:
		out["value"] = int(binary.BigEndian.Uint16(b[4:]))
	default:
		out["quantity"] = int(binary.BigEndian.Uint16(b[4:]))
		if b[1] == 16 && len(b) > 9 {
			out["values"] = registers(b[7 : len(b)-2])
		}
	}
	return out
}

func describeAnswer(b []byte) any {
	out := map[string]any{"unit": int(b[0]), "function": int(b[1] &^ 0x80)}
	switch {
	case b[1]&0x80 != 0:
		out["exception"] = int(b[2])
		out["meaning"] = modbus.ExceptionName(b[2])
	case b[1] == 3 || b[1] == 4:
		out["registers"] = registers(b[3 : len(b)-2])
	case b[1] == 1 || b[1] == 2:
		out["bits"] = hex.EncodeToString(b[3 : len(b)-2])
	case b[1] == 5 || b[1] == 6:
		out["address"] = int(binary.BigEndian.Uint16(b[2:]))
		out["value"] = int(binary.BigEndian.Uint16(b[4:]))
	default:
		out["address"] = int(binary.BigEndian.Uint16(b[2:]))
		out["quantity"] = int(binary.BigEndian.Uint16(b[4:]))
	}
	return out
}

// showHello shows the opening line of a connection that was accepted. It is
// read before the connection is one, so its frames do not include it.
func (a *adapter) showHello(device core.DeviceRef, h hello) {
	w := a.tap.Watched(device.TenantID, device.DeviceID)
	if w == nil {
		return
	}
	raw, err := json.Marshal(h)
	if err != nil {
		return
	}
	w.Emit(tap.Entry{Direction: tap.Up, Transport: transportTCP, Kind: tap.KindHello, Name: "hello",
		Body: tap.Clean(raw, helloLine)})
}
