package transport_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/memory"
)

func ctx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	return c
}

func control(s string) transport.Frame { return transport.Frame{Data: []byte(s)} }
func media(s string) transport.Frame {
	return transport.Frame{Lane: transport.Media, Data: []byte(s)}
}

func options() transport.Options {
	return transport.Options{MaxFrameBytes: 8, ControlQueue: 2, MediaQueue: 3, WriteTimeout: 5 * time.Second}
}

func done(t *testing.T, c *transport.Conn) {
	t.Helper()
	select {
	case <-c.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("connection was not released")
	}
}

// stall fills the writer with one frame that the peer does not take, so that
// what follows stays in the queue.
func stall(t *testing.T, c *transport.Conn, sent func() bool) {
	t.Helper()
	require.NoError(t, c.Send(control("first")))
	require.Eventually(t, sent, 5*time.Second, time.Millisecond)
}

// notifyLink reports when a write has begun.
type notifyLink struct {
	*memory.Link
	writes atomic.Int32
}

func (l *notifyLink) Write(ctx context.Context, f transport.Frame) error {
	l.writes.Add(1)
	return l.Link.Write(ctx, f)
}

func stalled(t *testing.T, o transport.Options) (*transport.Conn, *memory.Peer) {
	t.Helper()
	l, p := memory.New(nil)
	n := &notifyLink{Link: l}
	c := transport.NewConn("id", n, transport.Handshake{}, o)
	t.Cleanup(func() { c.Close(core.ReasonFinished); p.Close(); done(t, c) })
	stall(t, c, func() bool { return n.writes.Load() == 1 })
	return c, p
}

func recvAll(t *testing.T, p *memory.Peer, n int) (out []string) {
	t.Helper()
	for range n {
		f, err := p.Recv(ctx(t))
		require.NoError(t, err)
		out = append(out, f.Lane.String()+" "+string(f.Data))
	}
	return out
}

func TestSlowDeviceLosesOldestMediaAndKeepsOrder(t *testing.T) {
	var drops atomic.Int32
	o := options()
	o.Dropped = func(l transport.Lane) { require.Equal(t, transport.Media, l); drops.Add(1) }
	c, p := stalled(t, o)
	for _, f := range []transport.Frame{media("1"), media("2"), control("a"), media("3"), media("4"), media("5")} {
		require.NoError(t, c.Send(f))
	}
	require.EqualValues(t, 2, drops.Load())
	require.Equal(t, []string{"control first", "control a", "media 3", "media 4", "media 5"}, recvAll(t, p, 5))
}

func TestDiscardMedia(t *testing.T) {
	c, p := stalled(t, options())
	require.NoError(t, c.Send(media("1")))
	require.NoError(t, c.Send(control("a")))
	require.NoError(t, c.Send(media("2")))
	require.Equal(t, 2, c.DiscardMedia())
	require.NoError(t, c.Send(media("3")))
	require.Equal(t, []string{"control first", "control a", "media 3"}, recvAll(t, p, 3))
}

func TestControlOverflowCloses(t *testing.T) {
	c, _ := stalled(t, options())
	require.NoError(t, c.Send(control("a")))
	require.NoError(t, c.Send(control("b")))
	start := time.Now()
	err := c.Send(control("c"))
	require.ErrorIs(t, err, transport.ErrClosed)
	closed, ok := errors.AsType[*transport.ClosedError](err)
	require.True(t, ok)
	require.Equal(t, core.ReasonSlowConsumer, closed.Reason)
	done(t, c)
	require.Less(t, time.Since(start), time.Second, "does not wait for the stuck write")
}

func TestWriteTimeoutCloses(t *testing.T) {
	o := options()
	o.WriteTimeout = 30 * time.Millisecond
	c, _ := stalled(t, o)
	done(t, c)
	require.Equal(t, core.ReasonSlowConsumer, c.Reason())
}

func TestCloseFlushesControlOnly(t *testing.T) {
	var reasons []core.CloseReason
	o := options()
	o.OnClosing = func(r core.CloseReason) { reasons = append(reasons, r) }
	c, p := stalled(t, o)
	require.NoError(t, c.Send(media("1")))
	require.NoError(t, c.Send(control("bye")))
	c.Close(core.ReasonShutdown)
	c.Close(core.ReasonIdle)
	require.ErrorIs(t, c.Send(control("late")), transport.ErrClosed)
	require.Equal(t, []string{"control first", "control bye"}, recvAll(t, p, 2))
	_, err := p.Recv(ctx(t))
	closed, ok := errors.AsType[*transport.ClosedError](err)
	require.True(t, ok)
	require.Equal(t, core.ReasonShutdown, closed.Reason)
	require.Equal(t, []core.CloseReason{core.ReasonShutdown}, reasons, "once, the first")
	_, err = c.Recv()
	require.ErrorIs(t, err, transport.ErrClosed)
}

func TestReceive(t *testing.T) {
	params := core.MediaParams{Down: core.AudioParams{Codec: core.CodecOpus, SampleRate: 48000, Channels: 1, FrameDuration: 20 * time.Millisecond}}
	l, p := memory.New(&params)
	c := transport.NewConn("id", l, transport.Handshake{}, options())
	got, fixed := c.Media()
	require.True(t, fixed)
	require.Equal(t, params, got)
	go func() {
		_ = p.Send(t.Context(), transport.Frame{Lane: transport.Media, Data: []byte("x"), Lost: 2})
		p.Close()
	}()
	f, err := c.Recv()
	require.NoError(t, err)
	require.Equal(t, 2, f.Lost)
	require.Less(t, c.Idle(), 5*time.Second)
	_, err = c.Recv()
	require.ErrorIs(t, err, transport.ErrClosed)
	require.Equal(t, core.ReasonDeviceClosed, c.Reason())
	done(t, c)
}

func TestFrameLimit(t *testing.T) {
	c, _ := stalled(t, options())
	require.ErrorIs(t, c.Send(control("123456789")), transport.ErrTooLarge)
	require.Empty(t, c.Reason(), "the connection survives")
}

func TestHandshakeLogHidesCredentials(t *testing.T) {
	var b bytes.Buffer
	u, err := url.Parse("/ws?token=hush")
	require.NoError(t, err)
	h := transport.Handshake{Kind: transport.KindWebSocket, RemoteAddr: "192.0.2.1:5", URL: u, Header: http.Header{"Authorization": {"Bearer hush"}}}
	slog.New(slog.NewTextHandler(&b, nil)).Info("x", "handshake", h)
	require.Contains(t, b.String(), "path=/ws")
	require.NotContains(t, b.String(), "hush")
}
