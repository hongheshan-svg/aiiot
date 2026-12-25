package fake

import (
	"context"
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
)

func events(t *testing.T, s asr.Session) (out []asr.Event) {
	t.Helper()
	for {
		ev, err := s.Recv()
		if err == io.EOF {
			return out
		}
		require.NoError(t, err)
		out = append(out, ev)
	}
}

func TestScript(t *testing.T) {
	p := New(SayAndStop("hi", 100*time.Millisecond), Script{OpenErr: asr.ErrAuth})
	s, err := p.Open(t.Context(), asr.Options{UserID: "d"})
	require.NoError(t, err)
	require.NoError(t, s.Write(make([]int16, 1600)))
	ev, err := s.Recv()
	require.NoError(t, err)
	require.Equal(t, asr.Partial, ev.Type)
	ev, err = s.Recv()
	require.NoError(t, err)
	require.Equal(t, asr.EndOfUtterance, ev.Type)
	require.NoError(t, s.Finish())
	require.ErrorIs(t, s.Write(nil), asr.ErrFinished)
	require.Equal(t, []asr.Event{{Type: asr.Final, Text: "hi"}}, events(t, s))
	require.Equal(t, 100*time.Millisecond, s.Usage().Audio)
	require.NoError(t, s.Close())

	got := p.Sessions()[0]
	require.Len(t, got.Audio(), 1600)
	require.True(t, got.Finished())
	require.True(t, got.Closed())
	for range 2 {
		_, err = p.Open(t.Context(), asr.Options{})
		require.ErrorIs(t, err, asr.ErrAuth)
	}
}

func TestErrorDelayAndCancel(t *testing.T) {
	p := New(
		Script{Steps: []Step{{Delay: 10 * time.Millisecond, Err: asr.ErrTimeout}}},
		Script{Steps: []Step{{Delay: time.Hour}}},
	)
	s, err := p.Open(t.Context(), asr.Options{})
	require.NoError(t, err)
	_, err = s.Recv()
	require.ErrorIs(t, err, asr.ErrTimeout)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	s, err = p.Open(ctx, asr.Options{})
	require.NoError(t, err)
	_, err = s.Recv()
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestRegistered(t *testing.T) {
	p, err := asr.Open(t.Context(), "fake", json.RawMessage(`{"text":"yes"}`), driver.Env{})
	require.NoError(t, err)
	s, err := p.Open(t.Context(), asr.Options{})
	require.NoError(t, err)
	require.NoError(t, s.Finish()) // without audio
	require.Equal(t, []asr.Event{{Type: asr.Partial, Text: "yes"}, {Type: asr.Final, Text: "yes"}}, events(t, s))

	s, err = New().Open(t.Context(), asr.Options{})
	require.NoError(t, err)
	require.NoError(t, s.Finish())
	require.Equal(t, []asr.Event{{Type: asr.Final}}, events(t, s))
}
