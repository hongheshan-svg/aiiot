package fake

import (
	"context"
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
)

func speak(t *testing.T, p tts.Provider, texts ...string) (s tts.Session, events []tts.Event, err error) {
	t.Helper()
	s, err = p.Open(t.Context(), tts.Options{Voice: "v", Language: "sw-KE", SampleRate: 16000})
	require.NoError(t, err)
	for _, text := range texts {
		require.NoError(t, s.Write(text))
	}
	require.NoError(t, s.Finish())
	for {
		ev, err := s.Recv()
		if err != nil {
			return s, events, err
		}
		events = append(events, ev)
	}
}

func TestProportionalAndDeterministic(t *testing.T) {
	p := New(Script{})
	s, events, err := speak(t, p, "ab", " ", "你好吗")
	require.ErrorIs(t, err, io.EOF)
	lengths := map[int]int{}
	var texts []string
	for _, ev := range events {
		if ev.Type == tts.Segment {
			texts = append(texts, ev.Text)
		}
		lengths[ev.Index] += len(ev.PCM)
	}
	require.Equal(t, []string{"ab", "你好吗"}, texts)
	require.Equal(t, map[int]int{0: 6400, 1: 9600}, lengths) // 200 ms per character
	require.Equal(t, 5, s.Usage().Characters)
	_, again, _ := speak(t, p, "ab", "你好吗")
	require.Equal(t, events, again)
	require.Equal(t, []string{"ab", "你好吗"}, p.Sessions()[0].Texts())
	require.True(t, p.Sessions()[0].Finished())
	require.Equal(t, "sw-KE", p.Sessions()[0].Options.Language)
}

func TestErrorsAndCancel(t *testing.T) {
	_, events, err := speak(t, New(Script{Err: provider.ErrRateLimited, FailAt: 1, PerChar: time.Millisecond}), "a", "b")
	require.ErrorIs(t, err, provider.ErrRateLimited)
	require.Len(t, events, 2)

	_, err = New(Script{OpenErr: provider.ErrAuth}).Open(t.Context(), tts.Options{SampleRate: 16000})
	require.ErrorIs(t, err, provider.ErrAuth)

	ctx, cancel := context.WithCancel(t.Context())
	p := New(Script{ChunkDelay: time.Hour})
	s, err := p.Open(ctx, tts.Options{SampleRate: 16000})
	require.NoError(t, err)
	require.NoError(t, s.Write("hello"))
	_, err = s.Recv()
	require.NoError(t, err)
	cancel()
	_, err = s.Recv()
	require.ErrorIs(t, err, context.Canceled)
	require.NoError(t, s.Close())
	require.True(t, p.Sessions()[0].Closed())
}

func TestRegistered(t *testing.T) {
	p, err := tts.Open(t.Context(), "fake", provider.Config{Settings: json.RawMessage(`{"per_char_ms":10}`)}, provider.Env{})
	require.NoError(t, err)
	_, events, err := speak(t, p, "abc")
	require.ErrorIs(t, err, io.EOF)
	require.Len(t, events, 2)
	require.Len(t, events[1].PCM, 480)
}

// A configured provider lives as long as the server: it keeps no sessions.
func TestConfiguredKeepsNoSessions(t *testing.T) {
	p, err := tts.Open(t.Context(), "fake", provider.Config{}, provider.Env{})
	require.NoError(t, err)
	s, err := p.Open(t.Context(), tts.Options{SampleRate: 16000})
	require.NoError(t, err)
	require.NoError(t, s.Close())
	require.Empty(t, p.(*Provider).Sessions())
}
