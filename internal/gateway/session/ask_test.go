package session

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
)

// A request made while the session ends says that the connection is gone, however
// far the session had got: a command claimed by a session that is being replaced
// must not be recorded as a failure of the platform.
func TestAskOfAnEndingSession(t *testing.T) {
	s := &session{ready: make(chan struct{})}
	s.ctx, s.cancel = context.WithCancelCause(t.Context())
	s.cancel(&transport.ClosedError{Reason: core.ReasonReplaced})
	close(s.ready)
	ctx, cancel := context.WithTimeout(s.ctx, time.Second)
	defer cancel()
	for range 100 {
		_, err := s.ask(ctx, core.ServiceCall{Service: "a"})
		require.ErrorIs(t, err, transport.ErrClosed)
	}
}
