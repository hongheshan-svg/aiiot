package openaicompat

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress/egresstest"
)

// flood streams n deltas of which each holds the same large string.
func flood(n int, delta string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		line := []byte(`data: {"choices":[{"delta":` + delta + "}]}\n\n")
		for range n {
			if _, err := w.Write(line); err != nil {
				return
			}
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}
}

func TestResponsesAreBounded(t *testing.T) {
	big := func(n int) string { return strings.Repeat("a", n) }
	for name, delta := range map[string]string{
		"reasoning, 1 MiB a chunk":   `{"reasoning_content":"` + big(1<<20) + `"}`,
		"reasoning, 500 KiB a chunk": `{"reasoning_content":"` + big(500<<10) + `"}`,
		"text":                       `{"content":"` + big(500<<10) + `"}`,
		"tool arguments":             `{"tool_calls":[{"index":0,"id":"c","function":{"name":"f","arguments":"` + big(500<<10) + `"}}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			s := serve(t, flood(600, delta))
			p := newProvider(t, s)
			var err error
			peak := egresstest.PeakHeap(func() {
				_, err = p.Stream(context.Background(), ask("x"), nil)
			})
			t.Logf("peak heap +%d MiB, error: %.200v", peak>>20, err)
			require.ErrorContains(t, err, "limit")
			require.Less(t, len(err.Error()), 500, "the error holds no content")
			require.Less(t, peak, uint64(128<<20))
		})
	}
}

// Reasoning goes back with the tool results, and the rounds of a turn share one
// limit for it.
func TestReasoningIsReplayedUpToALimit(t *testing.T) {
	round := func(n int) http.HandlerFunc {
		return stream(
			delta(`{"reasoning_content":"`+strings.Repeat("r", n)+`"}`),
			delta(`{"tool_calls":[{"index":0,"id":"c","function":{"name":"f","arguments":"{}"}}]}`),
			finish("tool_calls"), done)
	}
	s := serve(t, round(600<<10), round(600<<10))
	p := newProvider(t, s)
	req := ask("x")
	req.Tools = []llm.Tool{{Name: "f"}}
	resp, err := p.Stream(context.Background(), req, nil)
	require.NoError(t, err)
	req.Messages = append(req.Messages, resp.Message, llm.Message{Role: llm.RoleTool, ToolResults: []llm.ToolResult{{CallID: "c", Content: "ok"}}})
	_, err = p.Stream(context.Background(), req, nil)
	require.ErrorContains(t, err, "the reasoning of the turn is over the limit of 1048576 bytes")
	sent := s.request(1).Body["messages"].([]any)[2].(map[string]any)
	require.Len(t, sent["reasoning_content"], 600<<10)
}
