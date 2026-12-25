package sim

import "encoding/json"

// ListenMode is the "mode" of listen/start.
type ListenMode string

// Listening modes of the firmware.
const (
	ModeAuto     ListenMode = "auto"     // server detects the end of speech
	ModeManual   ListenMode = "manual"   // push to talk, ends with listen/stop
	ModeRealtime ListenMode = "realtime" // full duplex, needs AEC
)

// AbortWakeWord is the only abort reason the firmware sends; the other abort
// has no reason at all.
const AbortWakeWord = "wake_word_detected"

// Features is the capability object shared by hello and the OTA request.
type Features struct {
	MCP         bool `json:"mcp"`
	MCP20260728 bool `json:"mcp_20260728"`
	UDPProbe    bool `json:"udp_probe"`
	AEC         bool `json:"aec"`
	GlyphPush   bool `json:"glyph_push"`
}

// AudioParams describes one direction of the audio stream.
type AudioParams struct {
	Format        string `json:"format"`
	SampleRate    int    `json:"sample_rate"`
	Channels      int    `json:"channels"`
	FrameDuration int    `json:"frame_duration"` // milliseconds
}

type helloMessage struct {
	Type        string      `json:"type"`
	Version     int         `json:"version"`
	Features    Features    `json:"features"`
	Transport   string      `json:"transport"`
	AudioParams AudioParams `json:"audio_params"`
}

// deviceMessage is an upstream control message, in the firmware's key order.
type deviceMessage struct {
	SessionID string          `json:"session_id"`
	Type      string          `json:"type"`
	State     string          `json:"state,omitempty"`
	Mode      ListenMode      `json:"mode,omitempty"`
	Text      string          `json:"text,omitempty"`
	Reason    string          `json:"reason,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}
