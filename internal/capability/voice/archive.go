package voice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/text"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatsession"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/familymember"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/usagerecord"
)

// MemoryKey says whose memory is meant. A zero id means none.
type MemoryKey struct {
	DeviceID uuid.UUID
	AgentID  uuid.UUID
	// UserID is the owner of the device, so that a new owner starts afresh.
	UserID uuid.UUID
	// MemberID is a member of the family, for what the agent knows about that
	// person; zero is what it knows about the device's conversations.
	MemberID uuid.UUID
}

// Exchange is what was said in one turn, as the model remembers it. Either side
// may be empty.
type Exchange struct {
	User      string
	Assistant string
	// Member who spoke, if known.
	Member uuid.UUID
}

// Memory is what an agent remembers from earlier conversations.
type Memory struct {
	Summary string
	Recent  []Exchange // oldest first
}

// Chat is one connection's conversation with one agent: a ChatSession.
type Chat struct {
	ID        uuid.UUID
	Key       MemoryKey // without a member
	StartedAt time.Time
}

// Entry is one ChatMessage.
type Entry struct {
	ID       uuid.UUID
	At       time.Time
	Role     chatmessage.Role
	Text     string
	Emotion  string
	ToolName string
	Latency  map[string]int64
	// Member who said it, if known, and what the member is called.
	Member     uuid.UUID
	MemberName string
}

// Usage is what vendors charge for.
type Usage struct {
	RecognizedSeconds     float64
	SynthesizedCharacters int64
	InputTokens           int64
	OutputTokens          int64
	// Platform: done with the platform's account, not the tenant's own.
	Platform bool
}

// Archive stores conversations. All methods may be called again with the same
// arguments after an error. Contexts are bound to the tenant.
type Archive interface {
	// Recall returns the memory of an agent, with up to turns recent exchanges.
	// It is called when a device connects, not during a turn.
	Recall(ctx context.Context, k MemoryKey, turns int) (Memory, error)
	// SaveTurn stores the messages of a turn, and the chat with the first.
	SaveTurn(ctx context.Context, c Chat, entries []Entry) error
	// SaveSummary replaces the summary of what k refers to. The chat has been
	// saved before.
	SaveSummary(ctx context.Context, c Chat, k MemoryKey, summary string) error
	// EndChat closes a saved chat.
	EndChat(ctx context.Context, c Chat, at time.Time) error
	// AddUsage adds to the usage of a device on a day (YYYY-MM-DD in the time
	// zone of the tenant).
	AddUsage(ctx context.Context, deviceID uuid.UUID, day string, u Usage) error
}

// archive is the Archive in the database. A message keeps who said it. There is
// no memory of a member of its own yet: that needs summaries by member, for
// which there is no table.
type archive struct {
	store *store.Store
	// dropped holds, by chat id, the first turn that was dropped.
	dropped *sync.Map
	// withheld holds the ids of the chats of which a turn was not stored because
	// the owner's account was disabled.
	withheld *sync.Map
}

// NewArchive returns the Archive that uses the chat and usage tables.
func NewArchive(s *store.Store) Archive {
	return archive{store: s, dropped: new(sync.Map), withheld: new(sync.Map)}
}

// errOwnerDisabled: nothing said to the devices of a disabled account is stored.
// It does not leave the archive: the toy keeps working.
var errOwnerDisabled = errors.New("voice: the owner's account is disabled")

// errOwnerGone: the account the conversation belongs to has been deleted, or
// the device taken from it.
var errOwnerGone = errors.New("voice: the turn is dropped: the owner the conversation started with is gone")

// recallChats is how many of the latest chats are searched for recent turns.
const recallChats = 20

func (a archive) Recall(ctx context.Context, k MemoryKey, turns int) (Memory, error) {
	if k.MemberID != uuid.Nil {
		return Memory{}, nil
	}
	c := a.store.Client(ctx)
	q := c.ChatSession.Query().Where(chatsession.DeviceID(k.DeviceID))
	if k.AgentID != uuid.Nil {
		q.Where(chatsession.AgentID(k.AgentID))
	} else {
		q.Where(chatsession.AgentIDIsNil())
	}
	if k.UserID != uuid.Nil {
		q.Where(chatsession.UserID(k.UserID))
	} else {
		q.Where(chatsession.UserIDIsNil())
	}
	chats, err := q.Order(chatsession.ByID(sql.OrderDesc())).Limit(recallChats).All(ctx)
	if err != nil {
		return Memory{}, fmt.Errorf("voice: recall chats: %w", err)
	}
	var m Memory
	var ids []uuid.UUID
	for _, s := range chats {
		ids = append(ids, s.ID)
		if m.Summary == "" {
			m.Summary = s.Summary
		}
	}
	if len(ids) == 0 {
		return m, nil
	}
	messages, err := c.ChatMessage.Query().
		Where(chatmessage.SessionIDIn(ids...), chatmessage.RoleIn(chatmessage.RoleUser, chatmessage.RoleAssistant)).
		Order(chatmessage.ByID(sql.OrderDesc())).Limit(2 * turns).All(ctx)
	if err != nil {
		return Memory{}, fmt.Errorf("voice: recall messages: %w", err)
	}
	slices.Reverse(messages)
	for _, msg := range messages {
		if msg.Role == chatmessage.RoleUser {
			m.Recent = append(m.Recent, Exchange{User: msg.Text})
			continue
		}
		answer, p, isPhrase := scripted(msg.Text)
		n := len(m.Recent)
		if n == 0 || m.Recent[n-1].Assistant != "" {
			m.Recent = append(m.Recent, Exchange{})
			n++
		}
		m.Recent[n-1].Assistant = text.Join(m.Recent[n-1].Assistant, answer)
		if isPhrase && p != phraseTrouble {
			m.Recent = m.Recent[:n-1] // the model must not see refused turns again
		}
	}
	m.Recent = slices.DeleteFunc(m.Recent, func(e Exchange) bool { return e.User == "" && e.Assistant == "" })
	return m, nil
}

func (a archive) SaveTurn(ctx context.Context, c Chat, entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}
	err := a.saveTurn(ctx, c, entries)
	if errors.Is(err, errOwnerDisabled) {
		a.withheld.Store(c.ID, true)
		return nil
	}
	if store.IsBadReference(err) && c.Key.AgentID != uuid.Nil {
		c.Key.AgentID = uuid.Nil // the agent was deleted during the conversation
		err = a.saveTurn(ctx, c, entries)
	}
	if errors.Is(err, errOwnerGone) {
		// The first dropped turn of a chat is an error, which the recorder
		// logs and counts; the ones after it are dropped without a word.
		if first, _ := a.dropped.LoadOrStore(c.ID, entries[0].ID); first != entries[0].ID {
			return nil
		}
	}
	return err
}

// bindingSkew is how far the clock of the node that binds devices may be ahead
// of the one that holds their connections.
const bindingSkew = time.Minute

// stillOwner reports, inside a transaction, that the binding a chat started
// with is still there, and keeps it so until the transaction ends: deleting the
// account and unbinding the device wait. A binding made after the chat started
// is another one, even of the same user.
func stillOwner(ctx context.Context, db *ent.Client, chat Chat) error {
	k := chat.Key
	if k.UserID == uuid.Nil {
		return nil
	}
	err := iam.LockUser(ctx, db, k.UserID)
	if errors.Is(err, iam.ErrTokenInvalid) {
		// Only an active account can be locked.
		disabled, err := iam.UserDisabled(ctx, db, k.UserID)
		if err != nil {
			return err
		}
		if disabled {
			return errOwnerDisabled
		}
		return errOwnerGone
	}
	if err != nil {
		return err
	}
	// Writing the binding locks it against unbinding.
	n, err := db.DeviceBinding.Update().Where(devicebinding.DeviceID(k.DeviceID), devicebinding.UserID(k.UserID),
		devicebinding.RoleEQ(devicebinding.RoleOwner),
		devicebinding.CreatedAtLTE(chat.StartedAt.Add(bindingSkew))).SetUpdatedAt(time.Now().UTC().Truncate(time.Microsecond)).Save(ctx)
	if err != nil {
		return err
	}
	if n != 1 {
		return errOwnerGone
	}
	return nil
}

func optional(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func (a archive) saveTurn(ctx context.Context, c Chat, entries []Entry) error {
	return a.store.WithTx(ctx, func(ctx context.Context, db *ent.Client) error {
		saved, err := db.ChatMessage.Query().Where(chatmessage.ID(entries[0].ID)).Exist(ctx)
		if err != nil || saved {
			return err
		}
		if err := stillOwner(ctx, db, c); err != nil {
			return err
		}
		exists, err := db.ChatSession.Query().Where(chatsession.ID(c.ID)).Exist(ctx)
		if err != nil {
			return err
		}
		if !exists {
			err := db.ChatSession.Create().SetID(c.ID).SetDeviceID(c.Key.DeviceID).SetStartedAt(c.StartedAt).
				SetNillableAgentID(optional(c.Key.AgentID)).SetNillableUserID(optional(c.Key.UserID)).Exec(ctx)
			if err != nil {
				return fmt.Errorf("voice: save chat: %w", err)
			}
		}
		// A member deleted meanwhile is named and not referred to.
		var spoke []uuid.UUID
		for _, e := range entries {
			if e.Member != uuid.Nil {
				spoke = append(spoke, e.Member)
			}
		}
		var members []uuid.UUID
		if len(spoke) > 0 {
			if members, err = db.FamilyMember.Query().Where(familymember.IDIn(spoke...)).IDs(ctx); err != nil {
				return fmt.Errorf("voice: who spoke: %w", err)
			}
		}
		rows := make([]*ent.ChatMessageCreate, len(entries))
		for i, e := range entries {
			rows[i] = db.ChatMessage.Create().SetID(e.ID).SetCreatedAt(e.At).SetSessionID(c.ID).SetRole(e.Role).
				SetText(e.Text).SetEmotion(e.Emotion).SetToolName(e.ToolName).SetSpeakerName(e.MemberName)
			if slices.Contains(members, e.Member) {
				rows[i].SetSpeakerMemberID(e.Member)
			}
			if len(e.Latency) > 0 {
				rows[i].SetLatencyMs(e.Latency)
			}
		}
		if err := db.ChatMessage.CreateBulk(rows...).Exec(ctx); err != nil {
			return fmt.Errorf("voice: save messages: %w", err)
		}
		return db.ChatSession.Update().Where(chatsession.ID(c.ID)).AddTurnCount(1).Exec(ctx)
	})
}

func (a archive) SaveSummary(ctx context.Context, c Chat, k MemoryKey, summary string) error {
	if k.MemberID != uuid.Nil {
		return nil
	}
	// A summary is made of what the conversation holds, which may include what
	// was said while the account was disabled.
	if _, ok := a.withheld.Load(c.ID); ok {
		return nil
	}
	if k.UserID != uuid.Nil {
		disabled, err := iam.UserDisabled(ctx, a.store.Client(ctx), k.UserID)
		if err != nil {
			return err
		}
		if disabled {
			a.withheld.Store(c.ID, true)
			return nil
		}
	}
	return a.store.Client(ctx).ChatSession.Update().Where(chatsession.ID(c.ID)).SetSummary(summary).Exec(ctx)
}

func (a archive) EndChat(ctx context.Context, c Chat, at time.Time) error {
	return a.store.Client(ctx).ChatSession.Update().Where(chatsession.ID(c.ID)).SetEndedAt(at).Exec(ctx)
}

func (a archive) AddUsage(ctx context.Context, deviceID uuid.UUID, day string, u Usage) error {
	c := a.store.Client(ctx)
	// Update first, create if there is nothing yet, and if somebody else was
	// faster update after all.
	source := usagerecord.SourceTenant
	if u.Platform {
		source = usagerecord.SourcePlatform
	}
	for range 2 {
		n, err := c.UsageRecord.Update().Where(usagerecord.Day(day), usagerecord.DeviceID(deviceID), usagerecord.SourceEQ(source)).
			AddAsrSeconds(u.RecognizedSeconds).AddTtsChars(u.SynthesizedCharacters).
			AddLlmInputTokens(u.InputTokens).AddLlmOutputTokens(u.OutputTokens).Save(ctx)
		if err != nil || n > 0 {
			return err
		}
		err = c.UsageRecord.Create().SetDay(day).SetDeviceID(deviceID).SetSource(source).
			SetAsrSeconds(u.RecognizedSeconds).SetTtsChars(u.SynthesizedCharacters).
			SetLlmInputTokens(u.InputTokens).SetLlmOutputTokens(u.OutputTokens).Exec(ctx)
		if !store.IsDuplicate(err) {
			return err
		}
	}
	return fmt.Errorf("voice: usage of device %s on %s keeps changing", deviceID, day)
}
