package session

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// waitingBatch is how many devices one query of DeliverWaiting names.
const waitingBatch = 2000

// DeliverWaiting looks for commands that wait for a device with a session on
// this node, or for one behind it, and has those sessions deliver them. A
// command is normally announced to its session; this is for the announcements
// that were lost, or never made because whoever stored the command has no bus.
// It asks once for every waitingBatch sessions, not once per session.
func (r *Runtime) DeliverWaiting(ctx context.Context) error {
	r.mu.Lock()
	held := make(map[uuid.UUID][]*session, len(r.sessions))
	for s := range r.sessions {
		id := s.peer.Device.DeviceID
		held[id] = append(held[id], s)
	}
	r.mu.Unlock()
	ctx = tenancy.Bypass(ctx, tenancy.Background) // the sessions of all tenants
	for batch := range slices.Chunk(slices.Collect(maps.Keys(held)), waitingBatch) {
		query, cancel := context.WithTimeout(ctx, storeTimeout)
		commands, err := r.store.Client(query).PendingCommand.Query().Where(
			pendingcommand.StatusEQ(pendingcommand.StatusPending), pendingcommand.ExpiresAtGT(time.Now()),
			pendingcommand.HasDeviceWith(entdevice.StatusNEQ(entdevice.StatusDisabled),
				entdevice.Or(entdevice.IDIn(batch...), entdevice.ParentIDIn(batch...))),
		).WithDevice().All(query)
		cancel()
		if err != nil {
			return fmt.Errorf("session: waiting commands: %w", err)
		}
		for _, c := range commands {
			id := c.Edges.Device.ID
			if parent := c.Edges.Device.ParentID; parent != nil {
				id = *parent
			}
			for _, s := range held[id] {
				select {
				case s.nudge <- struct{}{}:
				default: // it will look anyway
				}
			}
		}
	}
	return nil
}
