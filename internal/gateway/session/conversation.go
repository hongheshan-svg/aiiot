package session

// Connections that stay open between conversations, as with MQTT.

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// renewBatch is how many devices one statement of renewBatches names.
const renewBatch = 500

var _ capability.PersistentSession = (*session)(nil)

func (s *session) conversations() (protocol.ConversationSession, bool) {
	c, ok := s.protocol().(protocol.ConversationSession)
	return c, ok
}

// Persistent implements capability.PersistentSession.
func (s *session) Persistent() bool {
	_, ok := s.conversations()
	return ok
}

func (s *session) inConversation() bool {
	c, ok := s.conversations()
	return ok && c.InConversation()
}

// endConversation hangs up without closing the connection, if that is what
// closing for this reason means for it. The capabilities and the upgrade check
// learn of it from the message with which the protocol reports the end.
func (s *session) endConversation(reason core.CloseReason) bool {
	if reason != core.ReasonFinished && reason != core.ReasonIdle {
		return false
	}
	c, ok := s.conversations()
	if ok {
		c.EndConversation(reason)
	}
	return ok
}

// renewRequest asks a session to renew, which a newer connection's
// announcement does as well. It expects no answer.
var renewRequest = bus.NewMsg("", nil, []byte(`{"op":"replaced"}`), nil)

// renewInBatches makes sure that renewBatches runs, if this session relies on
// it: a node may hold a hundred thousand idle connections, so their presence is
// written many at a time and not by a timer and a statement each.
func (s *session) renewInBatches() {
	if !s.conn.KeepsAlive() {
		return
	}
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	if !s.r.batching && !s.r.draining {
		s.r.batching = true
		go s.r.renewBatches()
	}
}

// renewBatches runs while there are sessions that rely on it.
func (r *Runtime) renewBatches() {
	for {
		wait := time.Duration(float64(r.limits.PresenceInterval) * (0.75 + rand.Float64()/4))
		select {
		case <-time.After(wait):
		case <-r.empty:
			return
		}
		type group struct {
			tenant    uuid.UUID
			encrypted bool
		}
		groups := map[group][]*session{}
		r.mu.Lock()
		for s := range r.sessions {
			if s.conn.KeepsAlive() {
				g := group{s.peer.Device.TenantID, s.conn.Encrypted()}
				groups[g] = append(groups[g], s)
			}
		}
		if len(groups) == 0 {
			r.batching = false
			r.mu.Unlock()
			return
		}
		r.mu.Unlock()
		for g, sessions := range groups {
			for batch := range slices.Chunk(sessions, renewBatch) {
				r.renewAll(g.tenant, g.encrypted, batch)
			}
		}
	}
}

// renewAll is renew for many sessions of one tenant at once. Whoever is not the
// current connection of its device any more finds out on its own.
func (r *Runtime) renewAll(tenant uuid.UUID, encrypted bool, sessions []*session) {
	ctx, cancel := context.WithTimeout(tenancy.WithTenant(context.Background(), tenant), storeTimeout)
	defer cancel()
	connections := make([]string, len(sessions))
	ids := make([]uuid.UUID, len(sessions))
	for i, s := range sessions {
		connections[i], ids[i] = s.ID(), s.peer.Device.DeviceID
	}
	client := r.store.Client(ctx)
	if err := tenantActive(ctx, client); errors.Is(err, errRevoked) {
		for _, s := range sessions {
			s.Close(core.ReasonUnauthorized)
		}
		return
	} else if err != nil {
		r.log.Warn("could not renew presence", "devices", len(sessions), "error", err)
		return
	}
	c := client.Device
	// Each was let in by an epoch of its own, which one statement cannot say.
	rows, err := c.Query().Where(entdevice.IDIn(ids...)).
		Select(entdevice.FieldID, entdevice.FieldCredentialEpoch, entdevice.FieldStatus).All(ctx)
	if err != nil {
		r.log.Warn("could not renew presence", "devices", len(sessions), "error", err)
		return
	}
	closed, err := c.Query().Where(entdevice.IDIn(ids...),
		entdevice.Not(entdevice.HasProductWith(product.StatusEQ(product.StatusActive)))).IDs(ctx)
	if err != nil {
		r.log.Warn("could not renew presence", "devices", len(sessions), "error", err)
		return
	}
	stands := map[uuid.UUID]int64{}
	for _, row := range rows {
		if row.Status == entdevice.StatusActive && !slices.Contains(closed, row.ID) {
			stands[row.ID] = row.CredentialEpoch
		}
	}
	// A deleted device has no row, and no epoch to match.
	sessions = slices.DeleteFunc(slices.Clone(sessions), func(s *session) bool {
		epoch, ok := stands[s.peer.Device.DeviceID]
		if ok && epoch == s.peer.Device.Epoch.Number {
			return false
		}
		s.Close(core.ReasonUnauthorized)
		return true
	})
	if len(sessions) == 0 {
		return
	}
	connections, ids = connections[:0], ids[:0]
	for _, s := range sessions {
		connections, ids = append(connections, s.ID()), append(ids, s.peer.Device.DeviceID)
	}
	current := []predicate.Device{entdevice.IDIn(ids...), entdevice.ConnectionIDIn(connections...),
		entdevice.ParentIDIsNil(), entdevice.StatusEQ(entdevice.StatusActive)}
	n, err := c.Update().Where(current...).SetOnline(true).SetLinkEncrypted(encrypted).SetLastSeenAt(time.Now()).Save(ctx)
	if err != nil {
		r.log.Warn("could not renew presence", "devices", len(sessions), "error", err)
		return
	}
	if n < len(sessions) {
		var held []struct {
			ConnectionID string `json:"connection_id"`
		}
		if err := c.Query().Where(current...).Select(entdevice.FieldConnectionID).Scan(ctx, &held); err != nil {
			r.log.Warn("could not look for replaced connections", "error", err)
			return
		}
		there := map[string]bool{}
		for _, h := range held {
			there[h.ConnectionID] = true
		}
		for _, s := range sessions {
			if !there[s.ID()] {
				// As when another connection announces itself: renew decides.
				s.receive(renewRequest)
			}
		}
	}
	if r.upgrades == nil {
		return
	}
	due, err := r.upgrades.Due(ctx, ids)
	if err != nil {
		r.log.Warn("could not look for firmware upgrades", "error", err)
		return
	}
	for _, s := range sessions {
		if due(s.peer.Device.DeviceID) {
			select {
			case s.checkUpgrade <- struct{}{}:
			default:
			}
		}
	}
}
