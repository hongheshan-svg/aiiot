package fake

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
)

func TestScript(t *testing.T) {
	ctx := context.Background()
	call := llm.ToolCall{ID: "1", Name: "self.light.on", Arguments: json.RawMessage(`{}`)}
	p := New(Text("Hi ", "there."), Calls(call), Declined(), Failed(&provider.Error{Kind: provider.KindOverloaded}))

	var got []string
	on := func(d string) error { got = append(got, d); return nil }
	r, err := p.Stream(ctx, llm.Request{System: "s"}, on)
	require.NoError(t, err)
	require.Equal(t, []string{"Hi ", "there."}, got)
	require.Equal(t, "Hi there.", r.Message.Text)
	require.Equal(t, llm.StopEnd, r.StopReason)

	r, err = p.Stream(ctx, llm.Request{}, nil)
	require.NoError(t, err)
	require.Equal(t, llm.StopToolUse, r.StopReason)
	require.Equal(t, []llm.ToolCall{call}, r.Message.ToolCalls)

	r, err = p.Stream(ctx, llm.Request{}, nil)
	require.NoError(t, err)
	require.Equal(t, llm.StopDeclined, r.StopReason)

	_, err = p.Stream(ctx, llm.Request{}, nil)
	require.ErrorIs(t, err, provider.ErrOverloaded)
	_, err = p.Stream(ctx, llm.Request{}, nil)
	require.ErrorIs(t, err, ErrExhausted)
	require.Len(t, p.Requests(), 5)
	require.Equal(t, "s", p.Requests()[0].System)
}

func TestCancelDuringDelay(t *testing.T) {
	p := New(Turn{Chunks: []Chunk{{Text: "a"}, {Text: "b", DelayMS: 60_000}}})
	ctx, cancel := context.WithCancel(context.Background())
	var got []string
	start := time.Now()
	_, err := p.Stream(ctx, llm.Request{}, func(d string) error {
		got = append(got, d)
		cancel()
		return nil
	})
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, []string{"a"}, got)
	require.Less(t, time.Since(start), 10*time.Second)

	boom := errors.New("boom")
	_, err = New(Text("a", "b")).Stream(context.Background(), llm.Request{}, func(string) error { return boom })
	require.ErrorIs(t, err, boom)
}

func TestRegisteredScript(t *testing.T) {
	p, err := llm.Open(context.Background(), Name, provider.Config{Settings: json.RawMessage(
		`{"turns":[{"chunks":[{"text":"one","delay_ms":1}]},{"error":"auth"}]}`)}, provider.Env{})
	require.NoError(t, err)
	for range 2 { // the script repeats
		r, err := p.Stream(context.Background(), llm.Request{}, nil)
		require.NoError(t, err)
		require.Equal(t, "one", r.Message.Text)
		_, err = p.Stream(context.Background(), llm.Request{}, nil)
		require.ErrorIs(t, err, provider.ErrAuth)
	}

	p, err = llm.Open(context.Background(), Name, provider.Config{}, provider.Env{})
	require.NoError(t, err)
	r, err := p.Stream(context.Background(), llm.Request{}, nil)
	require.NoError(t, err)
	require.Equal(t, DefaultReply, r.Message.Text)
}

// A configured provider lives as long as the server: it keeps no requests.
func TestConfiguredKeepsNoRequests(t *testing.T) {
	p, err := llm.Open(t.Context(), Name, provider.Config{}, provider.Env{})
	require.NoError(t, err)
	_, err = p.Stream(t.Context(), llm.Request{}, nil)
	require.NoError(t, err)
	require.Empty(t, p.(*Provider).Requests())
}
