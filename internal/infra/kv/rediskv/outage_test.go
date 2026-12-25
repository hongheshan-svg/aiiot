package rediskv

import (
	"context"
	"crypto/rand"
	"io"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
)

type proxyMode int

const (
	forward   proxyMode = iota
	down                // connections are closed
	blackhole           // requests are swallowed and nothing answers
	loseReply           // requests reach the server, replies are lost
)

// proxy sits between the driver and a real server to play network failures.
type proxy struct {
	mu    sync.Mutex
	mode  proxyMode
	conns map[net.Conn]bool
}

func (p *proxy) get() proxyMode {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.mode
}

// set switches the mode. Going down also closes the open connections.
func (p *proxy) set(m proxyMode) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mode = m
	if m == down {
		for c := range p.conns {
			_ = c.Close()
		}
		clear(p.conns)
	}
}

func (p *proxy) serve(client net.Conn, addr string) {
	if p.get() == down {
		return
	}
	server, err := net.Dial("tcp", addr)
	if err != nil {
		return
	}
	p.mu.Lock()
	p.conns[client], p.conns[server] = true, true
	p.mu.Unlock()
	var wg sync.WaitGroup
	pipe := func(dst, src net.Conn, drop func() bool, onDrop func()) {
		defer func() { _, _ = client.Close(), server.Close() }()
		buf := make([]byte, 4096)
		for {
			n, err := src.Read(buf)
			if n > 0 {
				if drop() {
					onDrop()
				} else if _, werr := dst.Write(buf[:n]); werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}
	wg.Go(func() { pipe(server, client, func() bool { return p.get() == blackhole }, func() {}) })
	wg.Go(func() {
		pipe(client, server, func() bool { return p.get() == loseReply }, func() { _ = client.Close() })
	})
	wg.Wait()
}

func startProxy(t *testing.T) (*proxy, *store) {
	cfg, ok := topologies()["single"]
	if !ok {
		t.Skipf("AIIOT_TEST_REDIS_ADDR is not set (%q)", os.Getenv("AIIOT_TEST_REDIS_ADDR"))
	}
	p := &proxy{conns: map[net.Conn]bool{}}
	target := cfg.Addrs[0]
	cfg.Addrs = []string{listen(t, func(c net.Conn) { p.serve(c, target) })}
	t.Cleanup(func() { p.set(down) })
	return p, openRedis(t, config.Redis(cfg))
}

func TestOutageAndRecovery(t *testing.T) {
	p, s := startProxy(t)
	bg := context.Background()
	key := "test:" + rand.Text()
	require.NoError(t, s.Set(bg, key, []byte("v"), time.Minute))

	for _, mode := range []proxyMode{down, blackhole} {
		p.set(mode)
		// Enough rounds to trip the circuit breaker of the connection pool.
		var last error
		start := time.Now()
		rounds := 0
		for ; rounds < 20 || time.Since(start) < time.Second; rounds++ {
			ctx, cancel := context.WithTimeout(bg, 200*time.Millisecond)
			t0 := time.Now()
			if rounds%2 == 0 {
				_, last = s.Get(ctx, key)
			} else {
				last = s.Ping(ctx)
			}
			cancel()
			require.Error(t, last)
			require.Less(t, time.Since(t0), 700*time.Millisecond, "mode %d: %v", mode, last)
		}
		t.Logf("mode %d: %d calls in %v, last error: %v", mode, rounds, time.Since(start), last)

		p.set(forward)
		start = time.Now()
		require.Eventually(t, func() bool {
			ctx, cancel := context.WithTimeout(bg, time.Second)
			defer cancel()
			got, err := s.Get(ctx, key)
			return err == nil && string(got) == "v"
		}, 15*time.Second, 50*time.Millisecond)
		t.Logf("mode %d: recovered after %v", mode, time.Since(start))
	}
}

// A command that is not idempotent must reach the server at most once, even
// when its reply is lost.
func TestNoReplayOfNonIdempotentCommands(t *testing.T) {
	p, s := startProxy(t)
	ctx := context.Background()
	key := "test:" + rand.Text()
	// Load the script first, so the lost reply is that of the real command.
	n, err := s.Incr(ctx, key, 1, time.Minute)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)

	p.set(loseReply)
	_, err = s.Incr(ctx, key, 1, time.Minute)
	require.ErrorIs(t, err, io.EOF)
	p.set(forward)

	got, err := s.Get(ctx, key)
	require.NoError(t, err)
	require.Equal(t, "2", string(got))
}
