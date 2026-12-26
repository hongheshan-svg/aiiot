package xiaozhi

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
)

// Binary framings of the Protocol-Version header (protocols/protocol.h).
const (
	framingRaw = 1
	framing2   = 2 // version, type, reserved, timestamp, size; 16 bytes
	framing3   = 3 // type, reserved, size; 4 bytes

	header2 = 16
	header3 = 4
)

// Defaults of the firmware's microphone stream.
const (
	upSampleRate    = 16000
	upFrameDuration = 60 // ms
)

// maxText bounds free text taken from a device, in bytes.
const maxText = 256

type session struct {
	c       *transport.Conn
	log     *slog.Logger
	framing int
	media   core.MediaParams
	lang    string
	mcp     bool // the device declared MCP
}

var _ protocol.Session = (*session)(nil)

// inbound is the union of the messages of the device.
type inbound struct {
	Type      string          `json:"type"`
	State     string          `json:"state"`
	Mode      string          `json:"mode"`
	Text      string          `json:"text"`
	Reason    string          `json:"reason"`
	Transport string          `json:"transport"`
	Payload   json.RawMessage `json:"payload"`
	Features  struct {
		MCP bool `json:"mcp"`
	} `json:"features"`
	AudioParams *audioParams `json:"audio_params"`
}

type audioParams struct {
	Format        string `json:"format"`
	SampleRate    int    `json:"sample_rate"`
	Channels      int    `json:"channels"`
	FrameDuration int    `json:"frame_duration"` // ms
}

// uplink validates what the device declares about its audio.
func uplink(p *audioParams) (core.AudioParams, error) {
	v := audioParams{}
	if p != nil {
		v = *p
	}
	if v.Format == "" {
		v.Format = "opus"
	}
	if v.SampleRate == 0 {
		v.SampleRate = upSampleRate
	}
	if v.Channels == 0 {
		v.Channels = 1
	}
	if v.FrameDuration == 0 {
		v.FrameDuration = upFrameDuration
	}
	if v.Format != "opus" || !slices.Contains([]int{8000, 12000, 16000, 24000, 48000}, v.SampleRate) ||
		v.Channels < 1 || v.Channels > 2 || !slices.Contains([]int{10, 20, 40, 60, 80, 100, 120}, v.FrameDuration) {
		return core.AudioParams{}, errors.New("unsupported audio_params")
	}
	return core.AudioParams{Codec: core.CodecOpus, SampleRate: v.SampleRate, Channels: v.Channels,
		FrameDuration: time.Duration(v.FrameDuration) * time.Millisecond}, nil
}

// Open implements protocol.Adapter: the device says hello first and waits for
// ours. The runtime bounds how long this may take.
func (a *adapter) Open(_ context.Context, c *transport.Conn, p protocol.Peer) (protocol.Session, error) {
	if c.Kind() == transport.KindMQTT {
		return a.openMQTT(c, p) // says hello with each conversation
	}
	f, err := c.Recv()
	if err != nil {
		return nil, err
	}
	var in inbound
	if f.Lane != transport.Control || json.Unmarshal(f.Data, &in) != nil || in.Type != "hello" ||
		(in.Transport != "" && in.Transport != "websocket") {
		return nil, errors.New("xiaozhi: the first message is not a websocket hello")
	}
	up, err := uplink(in.AudioParams)
	if err != nil {
		return nil, fmt.Errorf("xiaozhi: %w", err)
	}
	framing, err := strconv.Atoi(c.Handshake().Header.Get("Protocol-Version"))
	if err != nil || (framing != framing2 && framing != framing3) {
		framing = framingRaw // as the firmware does with other values
	}
	s := &session{
		c: c, log: a.log.With("connection", c.ID()), framing: framing, mcp: in.Features.MCP, lang: p.Device.Language,
		media: core.MediaParams{Up: up, Down: core.AudioParams{
			Codec: core.CodecOpus, SampleRate: a.cfg.SampleRate, Channels: 1, FrameDuration: a.cfg.FrameDuration,
		}},
	}
	err = s.control(struct {
		Type        string      `json:"type"`
		Version     int         `json:"version"`
		Transport   string      `json:"transport"`
		SessionID   string      `json:"session_id"`
		AudioParams audioParams `json:"audio_params"`
	}{"hello", framing, "websocket", c.ID(), audioParams{
		"opus", a.cfg.SampleRate, 1, int(a.cfg.FrameDuration / time.Millisecond),
	}})
	if err != nil {
		return nil, err
	}
	return s, nil
}

// Media implements protocol.Session.
func (s *session) Media() (core.MediaParams, bool) { return s.media, true }

// Language implements protocol.Session.
func (s *session) Language() string { return s.lang }

// Recv implements protocol.Session. Messages that are unknown or malformed are
// skipped; only a binary frame whose header does not fit it ends the session,
// because nothing that follows can then be trusted.
func (s *session) Recv() (core.Message, error) {
	for {
		f, err := s.c.Recv()
		if err != nil {
			return nil, err
		}
		if f.Lane == transport.Media {
			frame, err := s.unframe(f.Data)
			if err != nil {
				return nil, err
			}
			if len(frame.Payload) == 0 {
				continue
			}
			return frame, nil
		}
		if m := s.message(f.Data); m != nil {
			return m, nil
		}
	}
}

// unframe takes every binary frame for audio: the firmware sends nothing else,
// and the type field of its headers is not used.
func (s *session) unframe(b []byte) (core.MediaFrame, error) {
	var header, size int
	var frame core.MediaFrame
	switch s.framing {
	case framing2:
		header = header2
		if len(b) >= header {
			frame.Timestamp = time.Duration(binary.BigEndian.Uint32(b[8:])) * time.Millisecond
			size = int(binary.BigEndian.Uint32(b[12:]))
		}
	case framing3:
		header = header3
		if len(b) >= header {
			size = int(binary.BigEndian.Uint16(b[2:]))
		}
	default:
		size = len(b)
	}
	if len(b) < header || size < 0 || size > len(b)-header {
		return frame, fmt.Errorf("xiaozhi: broken binary frame of %d bytes for framing %d", len(b), s.framing)
	}
	frame.Payload = b[header : header+size]
	return frame, nil
}

// message translates a text message, or returns nil to skip it.
func (s *session) message(b []byte) core.Message {
	var in inbound
	if json.Unmarshal(b, &in) != nil {
		s.log.Debug("skipped a malformed message", "size", len(b))
		return nil
	}
	switch in.Type {
	case "listen":
		switch in.State {
		case "start":
			switch mode := core.ListenMode(in.Mode); mode {
			case core.ListenAuto, core.ListenManual, core.ListenRealtime:
				return core.MediaOpen{Direction: core.Up, Mode: mode}
			}
		case "stop":
			return core.MediaClose{Direction: core.Up}
		case "detect":
			return core.WakeWord{Text: truncate(in.Text)}
		}
	case "abort":
		return core.MediaAbort{Reason: truncate(in.Reason)}
	case "mcp":
		if isObject(in.Payload) {
			return core.MCP{Payload: in.Payload}
		}
	}
	s.log.Debug("skipped a message", "size", len(b))
	return nil
}

func truncate(s string) string {
	if len(s) <= maxText {
		return s
	}
	n := maxText
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func isObject(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) > 0 && t[0] == '{' && json.Valid(t)
}

func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

func (s *session) control(v any) error {
	b, err := encode(v)
	if err != nil {
		return fmt.Errorf("xiaozhi: encode: %w", err)
	}
	return s.c.Send(transport.Frame{Lane: transport.Control, Data: b})
}

type outbound struct {
	SessionID string `json:"session_id"`
	Type      string `json:"type"`
	State     string `json:"state,omitempty"`
	Text      string `json:"text,omitempty"`
	Emotion   string `json:"emotion,omitempty"`
}

// Send implements protocol.Session.
func (s *session) Send(m core.Message) error {
	out := outbound{SessionID: s.c.ID()}
	switch m := m.(type) {
	case core.MediaFrame:
		if m.Track != core.TrackAudio { // the firmware would play it
			return core.ErrUnsupported
		}
		return s.audio(m)
	case core.MediaOpen:
		if m.Direction != core.Down || m.Track != core.TrackAudio {
			return core.ErrUnsupported
		}
		out.Type, out.State = "tts", "start"
	case core.MediaClose:
		if m.Direction != core.Down || m.Track != core.TrackAudio {
			return core.ErrUnsupported
		}
		out.Type, out.State = "tts", "stop"
	case core.Transcript:
		switch m.Role {
		case core.RoleUser:
			out.Type, out.Text = "stt", m.Text
		case core.RoleAssistant:
			out.Type, out.State, out.Text = "tts", "sentence_start", m.Text
		default:
			return core.ErrUnsupported
		}
	case core.Emotion:
		out.Type, out.Emotion, out.Text = "llm", m.Name, m.Text
	case core.MCP:
		return s.sendMCP(m)
	case core.FirmwareCheck:
		// The firmware restarts, and checks in as it starts.
		return s.native(core.Native{Name: "system", Payload: json.RawMessage(`{"command":"reboot"}`)})
	case core.Native:
		return s.native(m)
	default:
		return core.ErrUnsupported
	}
	return s.control(out)
}

func (s *session) audio(m core.MediaFrame) error {
	var b []byte
	switch s.framing {
	case framing2:
		b = make([]byte, header2, header2+len(m.Payload))
		binary.BigEndian.PutUint16(b, framing2)
		binary.BigEndian.PutUint32(b[8:], uint32(m.Timestamp/time.Millisecond))
		binary.BigEndian.PutUint32(b[12:], uint32(len(m.Payload)))
		b = append(b, m.Payload...)
	case framing3:
		if len(m.Payload) > 0xffff {
			return fmt.Errorf("%w: %d bytes of audio", transport.ErrTooLarge, len(m.Payload))
		}
		b = make([]byte, header3, header3+len(m.Payload))
		binary.BigEndian.PutUint16(b[2:], uint16(len(m.Payload)))
		b = append(b, m.Payload...)
	default:
		b = m.Payload
	}
	return s.c.Send(transport.Frame{Lane: transport.Media, Data: b})
}

// sendMCP puts the payload into the envelope byte for byte.
func (s *session) sendMCP(m core.MCP) error {
	if !s.mcp {
		return core.ErrUnsupported
	}
	if !isObject(m.Payload) {
		return errors.New("xiaozhi: an mcp payload must be a JSON object")
	}
	id, err := encode(s.c.ID())
	if err != nil {
		return fmt.Errorf("xiaozhi: encode: %w", err)
	}
	b := slices.Concat([]byte(`{"session_id":`), id, []byte(`,"type":"mcp","payload":`), m.Payload, []byte(`}`))
	return s.c.Send(transport.Frame{Lane: transport.Control, Data: b})
}

// native sends a message of the firmware's own vocabulary. The payload is an
// object whose members stand beside "type", such as {"command":"reboot"} for
// system, or {"payload":{...}} for custom.
func (s *session) native(m core.Native) error {
	switch m.Name {
	case "system", "alert", "notify", "custom":
	default:
		return core.ErrUnsupported
	}
	members := map[string]json.RawMessage{}
	if len(m.Payload) > 0 && (!isObject(m.Payload) || json.Unmarshal(m.Payload, &members) != nil) {
		return errors.New("xiaozhi: a native payload must be a JSON object")
	}
	for key, v := range map[string]string{"session_id": s.c.ID(), "type": m.Name} {
		b, err := encode(v)
		if err != nil {
			return fmt.Errorf("xiaozhi: encode: %w", err)
		}
		members[key] = b
	}
	return s.control(members)
}

// Close implements protocol.Session. The WebSocket protocol has no goodbye.
func (s *session) Close(reason core.CloseReason) { s.c.Close(reason) }
