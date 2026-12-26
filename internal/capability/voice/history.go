package voice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/moderation"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
)

const (
	loadTimeout    = 5 * time.Second
	summaryTimeout = 30 * time.Second
	summaryTokens  = 1024
)

// profile is what a conversation works with at the moment: the settings, the
// family and the memory that belongs to the agent. Each turn uses one profile
// from start to end.
type profile struct {
	*SettingsValue
	lock   speaker.Lock // off unless speakers can be recognised
	family []speaker.Member
	// revision is that of the family when it was loaded.
	revision uint64
	history  *history
	loaded   time.Time
}

// loader keeps the profile up to date without anybody waiting for it, except
// for the very first one.
type loader struct {
	d   *Deps
	s   capability.Session
	ctx context.Context
	run func(func()) // starts a goroutine of the conversation

	mu      sync.Mutex
	current *profile
	err     error         // of the last attempt, while there is no current one
	busy    chan struct{} // closed when the running load ends; nil if none runs
}

// familyChanges is implemented by Members whose families can change under a
// running conversation: a member or a voiceprint removed must stop being used.
type familyChanges interface {
	Revision(userID uuid.UUID) uint64
}

// stale reports whether the family of p is out of date.
func (l *loader) stale(p *profile) bool {
	r, ok := l.d.Members.(familyChanges)
	return ok && p.SettingsValue != nil && r.Revision(p.UserID) != p.revision
}

// peek returns the current profile, or nil if there is none yet.
func (l *loader) peek() *profile {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.current
}

// refresh starts a load unless the profile is recent.
func (l *loader) refresh() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.busy != nil || l.current != nil && time.Since(l.current.loaded) < l.d.Config.SettingsMaxAge && !l.stale(l.current) {
		return
	}
	busy := make(chan struct{})
	l.busy = busy
	old := l.current
	l.run(func() {
		var p *profile
		err := errors.New("voice: loading the settings panicked")
		defer func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			l.busy = nil
			close(busy)
			if err == nil {
				l.current, l.err = p, nil
				return
			}
			l.err = err
			if l.ctx.Err() == nil {
				l.s.Log().Error("could not load the settings of the conversation", "error", err, "using_old", old != nil)
			}
		}()
		p, err = l.load(old)
	})
}

// get returns the profile, waiting for the first one.
func (l *loader) get(ctx context.Context) (*profile, error) {
	for range 2 {
		l.mu.Lock()
		current, busy, err := l.current, l.busy, l.err
		l.mu.Unlock()
		if current != nil && l.stale(current) {
			l.refresh()
			l.mu.Lock()
			busy = l.busy
			l.mu.Unlock()
			if busy != nil {
				select {
				case <-busy:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			// The old one if the load failed.
			return l.peek(), nil
		}
		switch {
		case current != nil:
			return current, nil
		case busy != nil:
			select {
			case <-busy:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		case err != nil:
			return nil, err
		default:
			l.refresh()
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.current == nil && l.err == nil {
		return nil, errors.New("voice: no settings")
	}
	return l.current, l.err
}

func (l *loader) load(old *profile) (*profile, error) {
	ctx, cancel := context.WithTimeout(l.ctx, loadTimeout)
	defer cancel()
	v, err := l.d.Settings.Load(ctx, l.s.Device(), l.s.Language())
	if err != nil {
		return nil, err
	}
	p := &profile{SettingsValue: v, lock: speaker.LockOff, loaded: time.Now()}
	if l.d.recognizesSpeakers() {
		// Read first, so that a change during the load is noticed.
		if r, ok := l.d.Members.(familyChanges); ok {
			p.revision = r.Revision(v.UserID)
		}
		if p.family, err = l.d.Members.Members(ctx, l.s.Device()); err != nil {
			return nil, fmt.Errorf("voice: load family: %w", err)
		}
		// Where nobody is enrolled, a lock would silence the device for good.
		if l.d.Locks != nil && len(p.family) > 0 {
			if p.lock, err = l.d.Locks.Lock(ctx, l.s.Device()); err != nil {
				return nil, fmt.Errorf("voice: load lock: %w", err)
			}
		}
	}
	key := MemoryKey{DeviceID: l.s.Device().DeviceID, AgentID: v.AgentID, UserID: v.UserID}
	if old != nil && old.history.chat.Key == key {
		p.history = old.history
	} else {
		p.history = newHistory(key)
	}
	if l.d.recognizesSpeakers() {
		p.history.forget(p.family)
	}
	if v.Remember {
		if err := p.history.recall(ctx, l.d, p); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// history is what the model remembers: the latest turns word for word and a
// summary of what was before. It belongs to one device, agent and owner.
type history struct {
	chat Chat

	mu        sync.Mutex
	recalled  map[uuid.UUID]bool // members (zero: everyone) whose memory is loaded
	summaries map[uuid.UUID]string
	revisions map[uuid.UUID]int // of the members as last seen
	turns     []Exchange
	folding   bool
	forgot    int // how often somebody was forgotten
}

func newHistory(k MemoryKey) *history {
	return &history{
		chat:     Chat{ID: store.NewID(), Key: k, StartedAt: time.Now().UTC().Truncate(time.Microsecond)},
		recalled: map[uuid.UUID]bool{}, summaries: map[uuid.UUID]string{},
		revisions: map[uuid.UUID]int{},
	}
}

// recall loads what is stored and has not been loaded before.
func (h *history) recall(ctx context.Context, d *Deps, p *profile) error {
	ids := []uuid.UUID{uuid.Nil}
	for _, m := range p.family {
		ids = append(ids, m.ID)
	}
	for _, id := range ids {
		h.mu.Lock()
		known := h.recalled[id]
		h.mu.Unlock()
		if known {
			continue
		}
		k := h.chat.Key
		k.MemberID = id
		m, err := d.Archive.Recall(ctx, k, d.Config.MemoryTurns)
		if err != nil {
			return err
		}
		// The list of blocked words may have grown since.
		recent := slices.DeleteFunc(m.Recent, func(e Exchange) bool {
			v, err := d.Moderator.Check(ctx, moderation.Request{Direction: moderation.Heard, Text: e.User, Language: p.Language, Child: true})
			return err != nil || v.Blocked
		})
		for i := range recent {
			if n := slices.IndexFunc(p.family, func(m speaker.Member) bool { return m.ID == recent[i].Owner }); n >= 0 {
				recent[i].Revision = p.family[n].Revision
			}
		}
		h.mu.Lock()
		h.recalled[id] = true
		h.summaries[id] = m.Summary
		if id == uuid.Nil {
			h.turns = append(recent, h.turns...)
		}
		h.mu.Unlock()
	}
	return nil
}

// forget drops what is held of anybody who is not one of the family any more:
// a member or a voiceprint removed is not to be heard of again.
func (h *history) forget(family []speaker.Member) {
	now := map[uuid.UUID]int{uuid.Nil: 0}
	for _, m := range family {
		now[m.ID] = m.Revision
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	// A member as they were: there, with the same voiceprint.
	same := func(id uuid.UUID, revision int) bool {
		r, ok := now[id]
		return ok && r == revision
	}
	n := len(h.turns)
	h.turns = slices.DeleteFunc(h.turns, func(e Exchange) bool {
		_, there := now[e.Member]
		return !there || e.Owner != uuid.Nil && !same(e.Owner, e.Revision)
	})
	forgot := n != len(h.turns)
	for id := range h.recalled {
		if !same(id, h.revisions[id]) {
			delete(h.recalled, id)
			delete(h.summaries, id)
			forgot = true
		}
	}
	h.revisions = now
	if forgot {
		h.forgot++
	}
}

func (h *history) add(e Exchange) {
	if e.User == "" && e.Assistant == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.turns = append(h.turns, e)
}

// snapshot returns what the model is given when member is surely speaking, or
// nobody in particular for zero: the summary of the household, the member's
// own, and the turns that are not another's.
func (h *history) snapshot(member uuid.UUID) (all, own string, turns []Exchange) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if member != uuid.Nil {
		own = h.summaries[member]
	}
	turns = slices.DeleteFunc(slices.Clone(h.turns), func(e Exchange) bool { return e.Private && e.Owner != member })
	return h.summaries[uuid.Nil], own, turns
}

// fold replaces the older half of the turns by summaries once there are more
// than limit. summarise may take long; meanwhile the turns stay in use, and
// they stay for good if it fails, up to twice the limit.
func (h *history) fold(limit int, summarise func(old string, turns []Exchange, member uuid.UUID) (string, error), save func(member uuid.UUID, summary string)) error {
	h.mu.Lock()
	if h.folding || len(h.turns) <= limit {
		h.mu.Unlock()
		return nil
	}
	h.folding = true
	n := len(h.turns) - limit/2
	turns := slices.Clone(h.turns[:n])
	old := map[uuid.UUID]string{}
	groups := map[uuid.UUID][]Exchange{}
	for _, t := range turns {
		groups[t.Owner] = append(groups[t.Owner], t)
	}
	for id := range groups {
		old[id] = h.summaries[id]
	}
	forgot := h.forgot
	h.mu.Unlock()

	fresh := map[uuid.UUID]string{}
	var errs []error
	for id, g := range groups {
		s, err := summarise(old[id], g, id)
		if err == nil && s == "" {
			err = errors.New("voice: empty summary")
		}
		if err != nil {
			errs = append(errs, err)
			break
		}
		fresh[id] = s
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	h.folding = false
	if h.forgot != forgot {
		return nil // what was summarised may hold what is to be forgotten
	}
	if len(errs) > 0 {
		if extra := len(h.turns) - 2*limit; extra > 0 {
			h.turns = slices.Clone(h.turns[extra:])
		}
		return errors.Join(errs...)
	}
	h.turns = slices.Clone(h.turns[n:]) // turns are only appended meanwhile
	for id, s := range fresh {
		h.summaries[id] = s
		save(id, s)
	}
	return nil
}

// messages turns exchanges into what a model accepts: alternating roles,
// starting with the user.
func messages(turns []Exchange, name func(uuid.UUID) string, now string) []llm.Message {
	var out []llm.Message
	add := func(role llm.Role, text string) {
		if text == "" {
			return
		}
		if n := len(out); n > 0 && out[n-1].Role == role {
			out[n-1].Text += "\n" + text
			return
		}
		if len(out) == 0 && role == llm.RoleAssistant {
			out = append(out, llm.Message{Role: llm.RoleUser, Text: "(The user has just switched you on.)"})
		}
		out = append(out, llm.Message{Role: role, Text: text})
	}
	for _, t := range turns {
		user := t.User
		if n := name(t.Member); n != "" && user != "" {
			user = "[" + n + "] " + user
		}
		add(llm.RoleUser, user)
		add(llm.RoleAssistant, t.Assistant)
	}
	add(llm.RoleUser, now)
	return out
}

func transcript(turns []Exchange) string {
	var b strings.Builder
	for _, t := range turns {
		if t.User != "" {
			b.WriteString("User: " + t.User + "\n")
		}
		if t.Assistant != "" {
			b.WriteString("You: " + t.Assistant + "\n")
		}
	}
	return b.String()
}
