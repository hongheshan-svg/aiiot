package adminapi

// Conversations are what children have said. They have a permission of their
// own, every read of messages is in the audit log, and recordings are not
// served.

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/chat"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
)

const conversationNotFound = "chat.session_not_found"

// conversationBody has no summary: that is what was said, and reading it would
// not be on record.
type conversationBody struct {
	ID         uuid.UUID  `json:"id"`
	DeviceID   uuid.UUID  `json:"device_id"`
	DeviceName string     `json:"device_name"`
	DeviceKey  string     `json:"device_key"`
	UserID     *uuid.UUID `json:"user_id"`
	AgentID    *uuid.UUID `json:"agent_id"`
	AgentName  string     `json:"agent_name"`
	StartedAt  time.Time  `json:"started_at"`
	EndedAt    *time.Time `json:"ended_at"`
	TurnCount  int        `json:"turn_count"`
}

func conversationView(s *ent.ChatSession) conversationBody {
	out := conversationBody{ID: s.ID, DeviceID: s.DeviceID, UserID: s.UserID, AgentID: s.AgentID,
		StartedAt: s.StartedAt.UTC(), EndedAt: utc(s.EndedAt), TurnCount: s.TurnCount}
	if d := s.Edges.Device; d != nil {
		out.DeviceName, out.DeviceKey = d.Name, d.DeviceKey
	}
	if a := s.Edges.Agent; a != nil {
		out.AgentName = a.Name
	}
	return out
}

type transcriptBody struct {
	ID        uuid.UUID `json:"id"`
	Role      string    `json:"role"`
	Text      string    `json:"text"`
	Emotion   string    `json:"emotion"`
	ToolName  string    `json:"tool_name"`
	CreatedAt time.Time `json:"created_at"`
	// Truncated: the message is longer than what is shown of it.
	Truncated bool `json:"truncated,omitzero"`
}

// maxTranscript bounds the characters of one message.
const maxTranscript = 4000

func transcriptView(m *ent.ChatMessage) transcriptBody {
	out := transcriptBody{ID: m.ID, Role: string(m.Role), Text: m.Text, Emotion: m.Emotion, ToolName: m.ToolName,
		CreatedAt: m.CreatedAt.UTC()}
	// What a tool returned is for the model, not for people.
	if m.Role == chatmessage.RoleTool {
		out.Text = ""
	}
	n := 0
	for i := range out.Text {
		if n == maxTranscript {
			out.Text, out.Truncated = out.Text[:i], true
			break
		}
		n++
	}
	return out
}

// conversation reads the conversation in the path.
func conversation(c *Call, chats *chat.Service) (*ent.ChatSession, error) {
	id, err := c.PathID("session_id", conversationNotFound)
	if err != nil {
		return nil, err
	}
	s, err := chats.ConsoleGet(c.Context(), id)
	return s, rest.Visible(err, conversationNotFound)
}

func init() {
	register(func(rt *Routes, d *Deps) {
		chats := &chat.Service{Store: d.Infra.Store}

		rt.Tenant(http.MethodGet, "/conversations", iam.ConversationRead, func(c *Call) (rest.Response, error) {
			var f chat.ConsoleFilter
			err := parameters(func(p *rest.Fields) {
				f.Device, f.User = queryID(c, p, "device_id"), queryID(c, p, "user_id")
				// One device or one user at a time: nobody leafs through all
				// that was said.
				if c.Query("device_id") == "" && c.Query("user_id") == "" {
					p.Add("device_id", iam.Required)
				}
			})
			if err != nil {
				return rest.Response{}, err
			}
			page, err := c.Page("conversations", c.Query("device_id"), c.Query("user_id"))
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := chats.ConsoleList(c.Context(), f, page.After, page.Fetch())
			if err != nil {
				return rest.Response{}, err
			}
			list, err := rest.Paginate(page, rows, func(s *ent.ChatSession) uuid.UUID { return s.ID }, conversationView)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})

		rt.Tenant(http.MethodGet, "/conversations/{session_id}", iam.ConversationRead, func(c *Call) (rest.Response, error) {
			s, err := conversation(c, chats)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(conversationView(s))
		})

		rt.Tenant(http.MethodGet, "/conversations/{session_id}/messages", iam.ConversationRead, func(c *Call) (rest.Response, error) {
			s, err := conversation(c, chats)
			if err != nil {
				return rest.Response{}, err
			}
			page, err := c.Page("conversation-messages", s.ID.String())
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := chats.Messages(c.Context(), s.ID, page.After, page.Fetch())
			if err != nil {
				return rest.Response{}, err
			}
			list, err := rest.Paginate(page, rows, func(m *ent.ChatMessage) uuid.UUID { return m.ID }, transcriptView)
			if err != nil {
				return rest.Response{}, err
			}
			// Before the answer: what is not on record is not shown.
			err = d.IAM.Audit(c.Context(), event(c, "conversation.read", "chat_session", s.ID,
				map[string]any{"device_id": s.DeviceID.String(), "messages": len(list.Items)}))
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})
	})
}
