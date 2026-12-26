package telemetry

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushevent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// Raising writes the outbox of the push, once for each alarm, in the same
// transaction.
func TestRaisingWritesTheOutbox(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		w.rule(func(r *Rule) {
			r.ProductID, r.Property, r.Comparison, r.Threshold, r.ClearThreshold = w.product.ID, "temperature", ">", 80, nil
		})
		c := w.rules()
		w.send(c, report(1e9, "temperature", "81"))
		w.send(c, report(2e9, "temperature", "82"))
		w.send(c, report(3e9, "temperature", "60"))
		w.send(c, report(4e9, "temperature", "90"))
		events := s.Client(w.ctx).PushEvent.Query().AllX(w.ctx)
		require.Len(t, events, 2, "one for each alarm, none for a value or a clearing")
		for _, e := range events {
			require.Equal(t, pushevent.StageFirst, e.Stage)
			require.True(t, e.Pending)
		}
	})
}
