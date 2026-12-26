package device

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
)

// staleBatch bounds one query and update of a sweep, so that the death of a
// node with many devices does not become one very large statement.
const staleBatch = 500

// PresenceSweeper marks offline the devices that are online and whose node has
// stopped saying so: it has died, or lost the database, and nothing else will.
// A connection that is alive after all takes its device back when it renews.
//
// Wall clocks of nodes differ, so they only tell which devices to suspect. A
// device is taken for gone when the sweeper has itself watched its last_seen_at
// stand still, by its own monotonic clock. The zero value is ready; it is not
// for concurrent use, but several nodes may sweep at once, each with its own.
type PresenceSweeper struct {
	silent map[uuid.UUID]silence
}

type silence struct{ lastSeen, since time.Time }

// Sweep looks once. interval is how long a node leaves between two renewals at
// most: a device not seen for one and a half of it by this clock is a suspect,
// and goes offline if it is still unchanged that much later. ctx is bound to a
// tenant, or a bypass to sweep all of them.
func (p *PresenceSweeper) Sweep(ctx context.Context, s *store.Store, now time.Time, interval time.Duration) (int, error) {
	n, err := p.sweep(ctx, s, now, interval+interval/2)
	if err != nil {
		// What stood still may have done so because the database was away.
		p.silent = nil
		return n, fmt.Errorf("device: sweep presence: %w", err)
	}
	return n, nil
}

func (p *PresenceSweeper) sweep(ctx context.Context, s *store.Store, now time.Time, patience time.Duration) (int, error) {
	suspect := entdevice.And(entdevice.Online(true), entdevice.LastSeenAtLT(now.Add(-patience)))
	silent := map[uuid.UUID]silence{}
	var gone []uuid.UUID
	var latest time.Time // of those that are gone
	after := uuid.Nil
	for {
		rows, err := s.Client(ctx).Device.Query().Where(suspect, entdevice.IDGT(after)).
			Order(entdevice.ByID()).Limit(staleBatch).
			Select(entdevice.FieldID, entdevice.FieldLastSeenAt).All(ctx)
		if err != nil {
			return 0, err
		}
		for _, row := range rows {
			seen, ok := p.silent[row.ID]
			if !ok || !seen.lastSeen.Equal(*row.LastSeenAt) {
				seen = silence{lastSeen: *row.LastSeenAt, since: now}
			}
			if now.Sub(seen.since) < patience {
				silent[row.ID] = seen
				continue
			}
			gone = append(gone, row.ID)
			if row.LastSeenAt.After(latest) {
				latest = *row.LastSeenAt
			}
		}
		if len(rows) < staleBatch {
			break
		}
		after = rows[len(rows)-1].ID
	}
	p.silent = silent
	total := 0
	for batch := range slices.Chunk(gone, staleBatch) {
		// Not those that have renewed since they were read.
		n, err := s.Client(ctx).Device.Update().
			Where(entdevice.IDIn(batch...), entdevice.Online(true), entdevice.LastSeenAtLTE(latest)).
			SetOnline(false).ClearConnectionID().SetLinkEncrypted(false).Save(ctx)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}
