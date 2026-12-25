package anthropic

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress/egresstest"
)

// The SDK reads the body of an error whole.
func TestErrorBodyIsBounded(t *testing.T) {
	chunk := []byte(strings.Repeat("a", 1<<20))
	s := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		for range 400 {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	})
	p := newProvider(t, s)
	var err error
	peak := egresstest.PeakHeap(func() {
		_, err = p.Stream(context.Background(), ask("x"), nil)
	})
	t.Logf("peak heap +%d MiB, error: %.200v", peak>>20, err)
	require.ErrorContains(t, err, "limit")
	require.Less(t, len(err.Error()), 500)
	require.Less(t, peak, uint64(128<<20))
}

func TestStreamsAreBounded(t *testing.T) {
	big := strings.Repeat("a", 100<<10)
	for name, tc := range map[string]struct{ block, delta, want string }{
		"text":      {`{"type":"text","text":""}`, `{"type":"text_delta","text":"` + big + `"}`, "text of the reply"},
		"reasoning": {`{"type":"thinking","thinking":"","signature":""}`, `{"type":"thinking_delta","thinking":"` + big + `"}`, "reasoning"},
		"arguments": {`{"type":"tool_use","id":"t","name":"f","input":{}}`, `{"type":"input_json_delta","partial_json":"` + big + `"}`, "tool calls"},
		"one event": {`{"type":"text","text":""}`, `{"type":"text_delta","text":"` + strings.Repeat(big, 20) + `"}`, "an event of the stream"},
	} {
		t.Run(name, func(t *testing.T) {
			events := []string{start, blockStart(0, tc.block)}
			for range 40 {
				events = append(events, blockDelta(0, tc.delta))
			}
			s := serve(t, stream(events...))
			_, err := newProvider(t, s).Stream(context.Background(), ask("x"), nil)
			require.ErrorIs(t, err, provider.ErrBadResponse)
			require.ErrorIs(t, err, egress.ErrTooLarge)
			require.ErrorContains(t, err, tc.want)
			require.Less(t, len(err.Error()), 500)
		})
	}
}
