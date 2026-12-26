package session

import (
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/tap"
)

// The hooks of the message stream on the hot path, for a device that nobody
// watches.
func unwatched(t testing.TB) *session {
	b := infratest.NewBus()
	hub, err := tap.NewHub(b, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(func() { hub.Close(); _ = b.Close() })
	return &session{r: &Runtime{tap: hub},
		peer: protocol.Peer{Device: core.DeviceRef{TenantID: uuid.New(), DeviceID: uuid.New()}}}
}

func TestUnwatchedHooksDoNotAllocate(t *testing.T) {
	s := unwatched(t)
	audio := transport.Frame{Lane: transport.Media, Data: make([]byte, 100)}
	var m core.Message = core.Presence{}
	require.Zero(t, testing.AllocsPerRun(1000, func() {
		s.tapFrame(true, audio)
		s.tapFrame(false, audio)
		s.tapMessage(m)
	}))
}

func BenchmarkUnwatchedFrame(b *testing.B) {
	s := unwatched(b)
	audio := transport.Frame{Lane: transport.Media, Data: make([]byte, 100)}
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			s.tapFrame(true, audio)
		}
	})
}
