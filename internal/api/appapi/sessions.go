package appapi

import (
	"context"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
)

// signedFor is how long a link to a recording or a sample works.
const signedFor = time.Hour

type sessionBody struct {
	ID        uuid.UUID     `json:"id"`
	DeviceID  uuid.UUID     `json:"device_id"`
	Agent     *agentSummary `json:"agent"`
	StartedAt time.Time     `json:"started_at"`
	EndedAt   *time.Time    `json:"ended_at"`
	TurnCount int           `json:"turn_count"`
	Summary   *string       `json:"summary"`
}

type messageBody struct {
	ID              uuid.UUID  `json:"id"`
	SessionID       uuid.UUID  `json:"session_id"`
	Role            string     `json:"role"`
	Text            string     `json:"text"`
	AudioURL        *string    `json:"audio_url"`
	Emotion         *string    `json:"emotion"`
	ToolName        *string    `json:"tool_name"`
	SpeakerMemberID *uuid.UUID `json:"speaker_member_id"`
	SpeakerName     *string    `json:"speaker_name"`
	CreatedAt       time.Time  `json:"created_at"`
}

func (d *Deps) sessionView(ctx context.Context, s *ent.ChatSession) (sessionBody, error) {
	out := sessionBody{ID: s.ID, DeviceID: s.DeviceID, StartedAt: s.StartedAt.UTC(), EndedAt: utc(s.EndedAt),
		TurnCount: s.TurnCount, Summary: nullable(s.Summary)}
	if a := s.Edges.Agent; a != nil {
		avatar, err := d.address(ctx, a.AvatarURL)
		if err != nil {
			return out, err
		}
		out.Agent = &agentSummary{ID: a.ID, Name: a.Name, AvatarURL: avatar}
	}
	return out, nil
}

// playable is the audio the contract lets a recording be.
func playable(key string) bool {
	switch strings.ToLower(path.Ext(key)) {
	case ".mp3", ".wav", ".aac", ".m4a":
		return true
	}
	return false
}

func (d *Deps) messageView(ctx context.Context, m *ent.ChatMessage) (messageBody, error) {
	out := messageBody{ID: m.ID, SessionID: m.SessionID, Role: string(m.Role), Text: m.Text,
		Emotion: nullable(m.Emotion), ToolName: nullable(m.ToolName), CreatedAt: m.CreatedAt.UTC()}
	// What a tool returned is for the model, not for people.
	if m.Role == chatmessage.RoleTool {
		out.Text = ""
	}
	if m.AudioKey != nil && playable(*m.AudioKey) {
		u, err := d.Infra.Blob.SignedURL(ctx, *m.AudioKey, signedFor)
		if err != nil {
			return out, err
		}
		out.AudioURL = &u
	}
	return out, nil
}

// chatSession is the conversation in the path as the caller may see it.
func (d *Deps) chatSession(c *UserCall) (*ent.ChatSession, bool, error) {
	id, err := c.PathID("session_id", "chat.session_not_found")
	if err != nil {
		return nil, false, err
	}
	s, owner, err := d.svc.chats.Get(c.Context(), c.User.ID, id)
	return s, owner, rest.Visible(err, "chat.session_not_found")
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.User(http.MethodGet, "/devices/{device_id}/sessions", func(c *UserCall) (rest.Response, error) {
			a, err := d.access(c)
			if err != nil {
				return rest.Response{}, err
			}
			p, err := c.Page("sessions", c.User.ID.String(), a.Device.ID.String())
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := d.svc.chats.List(c.Context(), c.User.ID, a.Device.ID, p.After, p.Fetch())
			if err != nil {
				return rest.Response{}, rest.Visible(err, "device.not_found")
			}
			out, err := pageEach(p, rows, func(s *ent.ChatSession) uuid.UUID { return s.ID },
				func(s *ent.ChatSession) (sessionBody, error) { return d.sessionView(c.Context(), s) })
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.User(http.MethodGet, "/sessions/{session_id}", func(c *UserCall) (rest.Response, error) {
			s, _, err := d.chatSession(c)
			if err != nil {
				return rest.Response{}, err
			}
			out, err := d.sessionView(c.Context(), s)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.User(http.MethodGet, "/sessions/{session_id}/messages", func(c *UserCall) (rest.Response, error) {
			s, _, err := d.chatSession(c)
			if err != nil {
				return rest.Response{}, err
			}
			p, err := c.Page("messages", c.User.ID.String(), s.ID.String())
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := d.svc.chats.Messages(c.Context(), s.ID, p.After, p.Fetch())
			if err != nil {
				return rest.Response{}, err
			}
			out, err := pageEach(p, rows, func(m *ent.ChatMessage) uuid.UUID { return m.ID },
				func(m *ent.ChatMessage) (messageBody, error) { return d.messageView(c.Context(), m) })
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.User(http.MethodDelete, "/sessions/{session_id}", func(c *UserCall) (rest.Response, error) {
			s, owner, err := d.chatSession(c)
			if err != nil {
				return rest.Response{}, err
			}
			if !owner {
				return rest.Response{}, rest.E(http.StatusForbidden, "device.owner_required")
			}
			if err := d.svc.chats.Delete(c.Context(), s.ID); err != nil {
				return rest.Response{}, err
			}
			return rest.NoContent()
		})
	})
}
