package sim

import (
	"encoding/json"
	"time"
)

// Event directions.
const (
	DirSend  = "send"
	DirRecv  = "recv"
	DirLocal = "local"
)

// Event is one protocol event. It serializes to one JSON object per line.
type Event struct {
	Time      time.Time `json:"time"`
	ElapsedMS float64   `json:"t_ms"` // since the device was created
	Device    string    `json:"device"`
	Dir       string    `json:"dir"`
	// Type is a protocol message type (hello, listen, abort, stt, llm, tts,
	// mcp, system, alert, custom, notify), or ota, activation, audio, close,
	// warning, result.
	Type  string `json:"type"`
	State string `json:"state,omitempty"`
	// Size is the number of bytes on the wire.
	Size int `json:"size,omitempty"`
	// LatencyMS is measured from the end of speech, except on the server
	// hello (from the start of the connection).
	LatencyMS *float64 `json:"latency_ms,omitempty"`
	// Message is the JSON protocol message. OTA responses are not included
	// because they carry credentials.
	Message json.RawMessage `json:"message,omitempty"`
	Detail  map[string]any  `json:"detail,omitempty"`
	Error   string          `json:"error,omitempty"`
}

func millis(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func (d *Device) emit(e Event) {
	if d.cfg.OnEvent == nil {
		return
	}
	e.Time = time.Now()
	e.ElapsedMS = millis(e.Time.Sub(d.created))
	e.Device = d.cfg.Identity.MAC
	d.cfg.OnEvent(e)
}

func (d *Device) logf(format string, args ...any) {
	if d.cfg.Logf != nil {
		d.cfg.Logf("["+d.cfg.Identity.MAC+"] "+format, args...)
	}
}

func (d *Device) warnf(msg string, detail map[string]any) {
	d.logf("warning: %s", msg)
	d.emit(Event{Dir: DirLocal, Type: "warning", Error: msg, Detail: detail})
}
