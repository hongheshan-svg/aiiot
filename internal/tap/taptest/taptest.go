// Package taptest lets tests of protocol adapters see exactly what of a watched
// device would leave a gateway node.
package taptest

import (
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

// Watch is a watched device with everything published about it.
type Watch struct {
	Hub            *tap.Hub
	Device         *tap.Watched
	Tenant, ID     uuid.UUID
	stream, hidden *tap.Stream
}

// New watches a device twice on one bus: with what was said shown and hidden.
func New(t testing.TB, tenant, device uuid.UUID) *Watch {
	t.Helper()
	b := infratest.NewBus()
	log := slog.New(slog.DiscardHandler)
	hub, err := tap.NewHub(b, log)
	require.NoError(t, err)
	w := &Watch{Hub: hub, Tenant: tenant, ID: device}
	w.stream, err = tap.Open(t.Context(), b, log, tap.Target{Tenant: tenant, Device: device, Content: true})
	require.NoError(t, err)
	w.hidden, err = tap.Open(t.Context(), b, log, tap.Target{Tenant: tenant, Device: device})
	require.NoError(t, err)
	t.Cleanup(func() {
		w.stream.Close()
		w.hidden.Close()
		hub.Close()
		require.NoError(t, b.Close())
	})
	require.Eventually(t, func() bool { w.Device = hub.Watched(tenant, device); return w.Device != nil },
		5*time.Second, time.Millisecond)
	return w
}

// Sent waits until what was emitted has arrived and returns it: with what was
// said shown, and hidden.
func (w *Watch) Sent(t testing.TB) (full, hidden string) {
	t.Helper()
	w.Device.Emit(tap.Entry{Kind: tap.KindControl, Name: "taptest-end"})
	read := func(s *tap.Stream) string {
		var out strings.Builder
		deadline := time.After(5 * time.Second)
		for !strings.Contains(out.String(), "taptest-end") {
			select {
			case <-s.Ready():
			case <-deadline:
				t.Fatal("the entries did not arrive")
			}
			entries, skipped := s.Take()
			require.Zero(t, skipped)
			for _, e := range entries {
				// Written again so that "<" reads as it is.
				var v any
				require.NoError(t, json.Unmarshal(e.JSON(true), &v))
				enc := json.NewEncoder(&out)
				enc.SetEscapeHTML(false)
				require.NoError(t, enc.Encode(v))
			}
		}
		return out.String()
	}
	return read(w.stream), read(w.hidden)
}
