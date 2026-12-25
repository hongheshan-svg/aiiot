package dtu

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
)

// kindTCP is the transport of this adapter.
const kindTCP transport.Kind = "tcp"

// Start implements protocol.Runner: it opens the listener, unless the
// configuration has none.
func (a *adapter) Start(ctx context.Context) error {
	if a.cfg.Listen == "" {
		return nil
	}
	if len(a.masterKey) == 0 {
		return errors.New("dtu: security.master_key is required")
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", a.cfg.Listen)
	if err != nil {
		return fmt.Errorf("dtu: listen: %w", err)
	}
	a.mu.Lock()
	a.listener = l
	a.mu.Unlock()
	a.accept.Go(func() { a.serve(l) })
	a.log.Info("listening for DTUs", "address", l.Addr().String())
	return nil
}

// Stop implements protocol.Runner: no more connections. Those being served are
// ended by the session runtime.
func (a *adapter) Stop(context.Context) error {
	a.mu.Lock()
	a.stopped = true
	l := a.listener
	for c := range a.opening {
		_ = c.Close()
	}
	a.mu.Unlock()
	if l != nil {
		_ = l.Close()
	}
	a.accept.Wait()
	return nil
}

// address is where the adapter listens, for tests.
func (a *adapter) address() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.listener.Addr().String()
}

func (a *adapter) serve(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			a.log.Warn("could not accept a connection", "error", err)
			time.Sleep(100 * time.Millisecond) // such as too many open files
			continue
		}
		source := c.RemoteAddr().String()
		if host, _, err := net.SplitHostPort(source); err == nil {
			source = host
		}
		if why := a.take(c, source); why != "" {
			a.metrics.refused.WithLabelValues(why).Inc()
			_ = c.Close()
			continue
		}
		go a.handle(c, source)
	}
}

// take counts a new connection against the limits, and says which is reached.
func (a *adapter) take(c net.Conn, source string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case a.stopped:
		return "stopped"
	case len(a.opening) >= a.cfg.MaxOpening:
		return "opening_limit"
	case a.sources[source] >= a.cfg.ConnectionsPerSource:
		return "source_limit"
	}
	a.opening[c] = struct{}{}
	a.sources[source]++
	return ""
}

func (a *adapter) opened(c net.Conn) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.opening, c)
}

func (a *adapter) handle(c net.Conn, source string) {
	defer func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.opening, c)
		if a.sources[source]--; a.sources[source] <= 0 {
			delete(a.sources, source)
		}
	}()
	served := false
	defer func() {
		if v := recover(); v != nil {
			a.log.Error("panic while opening a connection", "panic", v)
		}
		if !served {
			_ = c.Close()
		}
	}()
	refuse := func(why string) {
		a.metrics.refused.WithLabelValues(why).Inc()
		_, _ = c.Write(answer{Version: wireVersion, Error: why, Time: a.now().Unix()}.line())
		// Take in what the other side still sends, so that closing does not
		// reset the connection before the refusal is read.
		if tcp, ok := c.(*net.TCPConn); ok {
			_ = tcp.CloseWrite()
			_ = tcp.SetReadDeadline(time.Now().Add(time.Second))
			_, _ = io.CopyN(io.Discard, tcp, 4*maxLine)
		}
	}
	// One deadline for the whole opening, however slowly the bytes come.
	if err := c.SetDeadline(time.Now().Add(a.cfg.HelloTimeout)); err != nil {
		return
	}
	r := bufio.NewReaderSize(c, maxLine)
	line, err := r.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		refuse(refusedBadRequest)
		return
	}
	if err != nil {
		a.metrics.refused.WithLabelValues("no_opening").Inc()
		return
	}
	h, err := parseHello(line)
	if err != nil {
		a.log.Info("connection refused", "remote", source, "error", err)
		refuse(refusedBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), a.cfg.HelloTimeout)
	defer cancel()
	ticket, err := a.acceptor.Admit(ctx, transport.Handshake{
		Kind: kindTCP, RemoteAddr: c.RemoteAddr().String(), Header: h.header(),
	})
	if err != nil { // the runtime has logged it
		refuse(refusal(err))
		return
	}
	defer ticket.Cancel()
	if err := c.SetDeadline(time.Time{}); err != nil {
		return
	}
	a.opened(c)
	served = true
	ticket.Serve(&link{conn: c, r: r, dead: 3 * a.cfg.Heartbeat})
}

func refusal(err error) string {
	switch {
	case errors.Is(err, errClock):
		return refusedClock
	case errors.Is(err, errReplay):
		return refusedReplay
	case errors.Is(err, transport.ErrUnauthenticated):
		return refusedUnauthorized
	case errors.Is(err, transport.ErrForbidden):
		return refusedForbidden
	case errors.Is(err, transport.ErrUnavailable):
		return refusedUnavailable
	}
	return refusedError
}

// link is the byte stream of one DTU as a transport.
type link struct {
	conn net.Conn
	r    *bufio.Reader // holds what followed the opening line
	// dead is how long a DTU may send nothing. Its keep-alive comes three times
	// in that time, and what the platform writes does not count.
	dead  time.Duration
	chunk [maxChunk]byte
	once  sync.Once
}

func (l *link) Kind() transport.Kind            { return kindTCP }
func (l *link) Media() (core.MediaParams, bool) { return core.MediaParams{}, false }

func (l *link) Read() (transport.Frame, error) {
	for {
		if err := l.conn.SetReadDeadline(time.Now().Add(l.dead)); err != nil {
			return transport.Frame{}, err
		}
		n, err := l.r.Read(l.chunk[:])
		if n > 0 {
			return transport.Frame{Lane: transport.Control, Data: append([]byte(nil), l.chunk[:n]...)}, nil
		}
		if errors.Is(err, io.EOF) {
			return transport.Frame{}, transport.ErrClosed
		}
		if err != nil {
			return transport.Frame{}, err
		}
	}
}

func (l *link) Write(ctx context.Context, f transport.Frame) error {
	stop := context.AfterFunc(ctx, func() { _ = l.conn.SetWriteDeadline(time.Unix(1, 0)) })
	defer stop()
	_, err := l.conn.Write(f.Data)
	return err
}

func (l *link) Close(core.CloseReason) { l.once.Do(func() { _ = l.conn.Close() }) }
