package dtu

import (
	"bufio"
	"context"
	"crypto/tls"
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

// Start implements protocol.Runner: it opens the listeners that the
// configuration has.
func (a *adapter) Start(ctx context.Context) error {
	if !a.cfg.Enabled() {
		return nil
	}
	if len(a.masterKey) == 0 {
		return errors.New("dtu: security.master_key is required")
	}
	// Both are opened before either serves, so that a failure leaves nothing.
	var plain, secure net.Listener
	listen := func(key, address string) (net.Listener, error) {
		l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
		if err != nil {
			return nil, fmt.Errorf("dtu: %s: %w", key, err)
		}
		return l, nil
	}
	var certificate tls.Certificate
	var err error
	if a.cfg.TLS.Listen != "" {
		if certificate, err = tls.LoadX509KeyPair(a.cfg.TLS.CertFile, a.cfg.TLS.KeyFile); err != nil {
			return fmt.Errorf("dtu: dtu.tls.cert_file, dtu.tls.key_file: %w", err)
		}
	}
	if a.cfg.Listen != "" {
		if plain, err = listen("dtu.listen", a.cfg.Listen); err != nil {
			return err
		}
	}
	if a.cfg.TLS.Listen != "" {
		l, err := listen("dtu.tls.listen", a.cfg.TLS.Listen)
		if err != nil {
			if plain != nil {
				_ = plain.Close()
			}
			return err
		}
		secure = tls.NewListener(l, &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12})
	}
	a.mu.Lock()
	a.listener, a.secure = plain, secure
	a.mu.Unlock()
	if plain != nil {
		a.accept.Go(func() { a.serve(plain) })
		a.log.Info("listening for DTUs without TLS; their devices can be controlled only where the product allows it",
			"address", plain.Addr().String())
	}
	if secure != nil {
		a.accept.Go(func() { a.serve(secure) })
		a.log.Info("listening for DTUs with TLS", "address", secure.Addr().String())
	}
	return nil
}

// Stop implements protocol.Runner: no more connections. Those being served are
// ended by the session runtime.
func (a *adapter) Stop(context.Context) error {
	a.mu.Lock()
	a.stopped = true
	listeners := []net.Listener{a.listener, a.secure}
	for c := range a.opening {
		_ = c.Close()
	}
	a.mu.Unlock()
	for _, l := range listeners {
		if l != nil {
			_ = l.Close()
		}
	}
	a.accept.Wait()
	return nil
}

// address is where the adapter listens without TLS, for tests.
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
		if half, ok := c.(interface{ CloseWrite() error }); ok {
			_ = half.CloseWrite()
			_ = c.SetReadDeadline(time.Now().Add(time.Second))
			_, _ = io.CopyN(io.Discard, c, 4*maxLine)
		}
	}
	// One deadline for the whole opening, however slowly the bytes come.
	if err := c.SetDeadline(time.Now().Add(a.cfg.HelloTimeout)); err != nil {
		return
	}
	if secure, ok := c.(*tls.Conn); ok {
		if err := secure.Handshake(); err != nil {
			a.metrics.refused.WithLabelValues("tls_handshake").Inc()
			a.log.Debug("TLS handshake failed", "remote", source, "error", err)
			return
		}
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

func (l *link) Kind() transport.Kind { return kindTCP }

// Encrypted implements transport.Link: whether the connection came in on the
// TLS listener.
func (l *link) Encrypted() bool {
	_, ok := l.conn.(*tls.Conn)
	return ok
}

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
