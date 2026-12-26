package xiaozhi

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
)

// mqttVersion is the version of the hello of MQTT with UDP.
const mqttVersion = 3

// mqttSession is one MQTT connection, which outlives its conversations: the
// device opens each with a hello, and either side ends it with a goodbye. The
// messages are those of the WebSocket protocol, so session translates them.
type mqttSession struct {
	// A device can send hellos at will: what is wrong with them is told once.
	complaints *transport.Throttle
	device     string
	*session
	link transport.DatagramLink

	mu     sync.Mutex
	open   bool
	untold bool // a conversation has ended that Recv has not reported
	params core.MediaParams
	// Used by Recv only: a hello that waits for the end of the previous
	// conversation to be reported.
	held []byte
}

var _ protocol.ConversationSession = (*mqttSession)(nil)

func (a *adapter) openMQTT(c *transport.Conn, p protocol.Peer) (protocol.Session, error) {
	link, ok := c.Datagram()
	if !ok {
		return nil, errors.New("xiaozhi: the connection carries no datagrams")
	}
	_, flags, err := a.credential(c.Handshake())
	if err != nil && !errors.Is(err, errExpired) { // Authenticate has decided about that
		return nil, err
	}
	return &mqttSession{link: link, complaints: &a.complaints, device: p.Device.DeviceID.String(), session: &session{
		c: c, log: a.log.With("connection", c.ID()), mcp: flags&credentialMCP != 0, lang: p.Device.Language,
		media: core.MediaParams{Down: core.AudioParams{
			Codec: core.CodecOpus, SampleRate: a.cfg.SampleRate, Channels: 1, FrameDuration: a.cfg.FrameDuration,
		}},
	}}, nil
}

// Media implements protocol.Session: there is audio while a conversation is open.
func (s *mqttSession) Media() (core.MediaParams, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.params, s.open
}

// InConversation implements protocol.ConversationSession.
func (s *mqttSession) InConversation() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.open
}

// EndConversation implements protocol.ConversationSession.
func (s *mqttSession) EndConversation(core.CloseReason) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.open {
		return
	}
	s.open, s.untold = false, true
	s.c.DiscardMedia()
	s.goodbye()
	s.link.CloseMedia(true) // Recv reads an empty message and reports it
}

func (s *mqttSession) goodbye() {
	if err := s.control(outbound{SessionID: s.c.ID(), Type: "goodbye"}); err != nil {
		s.log.Debug("could not say goodbye", "error", err)
	}
}

var ended = core.MediaClose{Direction: core.Up, End: true}

// Recv implements protocol.Session.
func (s *mqttSession) Recv() (core.Message, error) {
	for {
		if b := s.held; b != nil {
			s.held = nil
			s.hello(b)
			continue
		}
		f, err := s.c.Recv()
		if err != nil {
			return nil, err
		}
		if f.Lane == transport.Media {
			if len(f.Data) == 0 || !s.InConversation() {
				continue
			}
			return core.MediaFrame{Payload: f.Data, Timestamp: f.Timestamp, Lost: f.Lost}, nil
		}
		if len(f.Data) == 0 { // the link's note that the audio has been closed
			if s.report() {
				return ended, nil
			}
			continue
		}
		var in inbound
		if json.Unmarshal(f.Data, &in) != nil {
			s.log.Debug("skipped a malformed message", "size", len(f.Data))
			continue
		}
		switch in.Type {
		case "hello":
			s.mu.Lock()
			if s.open {
				s.open = false
				s.link.CloseMedia(false)
				s.untold = true
			}
			s.mu.Unlock()
			if s.report() {
				s.held = f.Data
				return ended, nil
			}
			s.hello(f.Data)
		case "goodbye":
			var g struct {
				SessionID string `json:"session_id"`
			}
			_ = json.Unmarshal(f.Data, &g)
			s.mu.Lock()
			over := s.open && (g.SessionID == "" || g.SessionID == s.c.ID())
			if over {
				s.open = false
				s.link.CloseMedia(false)
			}
			s.mu.Unlock()
			if over {
				return ended, nil
			}
		default:
			// Everything but MCP belongs to a conversation.
			if in.Type != "mcp" && !s.InConversation() {
				continue
			}
			if m := s.message(f.Data); m != nil {
				return m, nil
			}
		}
	}
}

// report takes the duty to report an ended conversation.
func (s *mqttSession) report() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	untold := s.untold
	s.untold = false
	return untold
}

// hello opens a conversation and answers with where its audio goes.
func (s *mqttSession) hello(b []byte) {
	var in struct {
		inbound
		Features struct {
			UDPProbe bool `json:"udp_probe"`
		} `json:"features"`
	}
	if json.Unmarshal(b, &in) != nil || in.Transport != "udp" {
		s.log.Debug("skipped a hello that is not for udp")
		return
	}
	up, err := uplink(in.AudioParams)
	if err != nil {
		if s.complaints.Allow(s.device) {
			s.log.Warn("skipped a hello", "error", err)
		}
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	offer, err := s.link.OpenMedia(in.Features.UDPProbe, up.FrameDuration)
	if err != nil {
		if s.complaints.Allow(s.device) {
			s.log.Warn("could not open a media lane", "error", err)
		}
		return
	}
	type udpOffer struct {
		Server string `json:"server"`
		Port   int    `json:"port"`
		Key    string `json:"key"`
		Nonce  string `json:"nonce"`
	}
	type features struct {
		UDPProbe bool `json:"udp_probe"`
	}
	answer := struct {
		Type        string      `json:"type"`
		Version     int         `json:"version"`
		Transport   string      `json:"transport"`
		SessionID   string      `json:"session_id"`
		AudioParams audioParams `json:"audio_params"`
		UDP         udpOffer    `json:"udp"`
		Features    *features   `json:"features,omitempty"`
	}{
		Type: "hello", Version: mqttVersion, Transport: "udp", SessionID: s.c.ID(),
		AudioParams: audioParams{"opus", s.media.Down.SampleRate, 1, int(s.media.Down.FrameDuration / time.Millisecond)},
		UDP:         udpOffer{offer.Host, offer.Port, hex.EncodeToString(offer.Key), hex.EncodeToString(offer.Nonce)},
	}
	if in.Features.UDPProbe {
		answer.Features = &features{true}
	}
	// Set before the answer is out, so that what follows it finds it.
	s.params = core.MediaParams{Up: up, Down: s.media.Down}
	s.open = true
	if err := s.control(answer); err != nil {
		s.log.Debug("could not answer a hello", "error", err)
		s.open = false
		s.link.CloseMedia(false)
	}
}

// Send implements protocol.Session. Without a conversation only what does not
// disturb an idle device is sent: tool calls, restarts and alerts.
func (s *mqttSession) Send(m core.Message) error {
	switch m := m.(type) {
	case core.MCP, core.Native, core.FirmwareCheck:
		return s.session.Send(m)
	default:
		if !s.InConversation() {
			return core.ErrUnsupported
		}
		if f, ok := m.(core.MediaFrame); ok {
			if f.Track != core.TrackAudio {
				return core.ErrUnsupported
			}
			return s.c.Send(transport.Frame{Lane: transport.Media, Data: f.Payload, Timestamp: f.Timestamp})
		}
		return s.session.Send(m)
	}
}

// Close implements protocol.Session.
func (s *mqttSession) Close(reason core.CloseReason) {
	s.mu.Lock()
	if s.open {
		s.open = false
		s.goodbye()
		s.link.CloseMedia(false)
	}
	s.mu.Unlock()
	s.c.Close(reason)
}
