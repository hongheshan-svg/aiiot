package rediskv

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"log/slog"
	"math/big"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
)

func TestOptions(t *testing.T) {
	env := kv.Env{NodeID: "node-1"}
	base := config.Redis{
		Addrs: []string{"a:1"}, Username: "u", Password: "p", DB: 3,
		SentinelUsername: "su", SentinelPassword: "sp",
	}

	o := options(base, env)
	require.Equal(t, []string{"a:1"}, o.Addrs)
	require.Equal(t, "node-1", o.ClientName)
	require.Equal(t, "u", o.Username)
	require.Equal(t, "p", o.Password)
	require.Equal(t, 3, o.DB)
	require.Equal(t, 2, o.MaxRetries)
	require.True(t, o.ContextTimeoutEnabled)
	require.Nil(t, o.TLSConfig)
	require.Empty(t, o.SentinelUsername, "Sentinel credentials need a master name")
	require.Empty(t, o.SentinelPassword)
	c := redis.NewUniversalClient(o)
	require.IsType(t, &redis.Client{}, c)
	require.NoError(t, c.Close())

	cluster := base
	cluster.Addrs, cluster.DB, cluster.TLS = []string{"a:1", "b:1"}, 0, true
	o = options(cluster, env)
	require.Zero(t, o.MaxRetries)
	require.EqualValues(t, tls.VersionTLS12, o.TLSConfig.MinVersion)
	require.False(t, o.TLSConfig.InsecureSkipVerify)
	require.Empty(t, o.TLSConfig.ServerName)
	c = redis.NewUniversalClient(o)
	require.IsType(t, &redis.ClusterClient{}, c)
	require.NoError(t, c.Close())

	sentinel := cluster
	sentinel.MasterName, sentinel.DB = "main", 2
	o = options(sentinel, env)
	require.Equal(t, "main", o.MasterName)
	require.Equal(t, "su", o.SentinelUsername)
	require.Equal(t, "sp", o.SentinelPassword)
	require.Equal(t, 2, o.DB)
	require.Equal(t, 2, o.MaxRetries)
	require.NotNil(t, o.TLSConfig)
	f := o.Failover()
	require.Equal(t, sentinel.Addrs, f.SentinelAddrs)
	require.Equal(t, "su", f.SentinelUsername)
	require.Equal(t, "sp", f.SentinelPassword)
	require.NotNil(t, f.TLSConfig)
	c = redis.NewUniversalClient(o)
	require.IsType(t, &redis.Client{}, c)
	require.NoError(t, c.Close())
}

func TestMillis(t *testing.T) {
	for ttl, want := range map[time.Duration]int64{
		0: 0, 1: 1, time.Millisecond: 1, time.Millisecond + 1: 2, time.Second: 1000, 1<<63 - 1: 9223372036855,
	} {
		require.Equal(t, want, millis(ttl), ttl)
	}
}

// Arguments are checked before anything is sent.
func TestInvalidTTLNeedsNoServer(t *testing.T) {
	s := &store{}
	ctx := context.Background()
	require.ErrorIs(t, s.Set(ctx, "k", nil, -1), kv.ErrInvalidTTL)
	_, err := s.SetNX(ctx, "k", nil, -1)
	require.ErrorIs(t, err, kv.ErrInvalidTTL)
	_, err = s.Expire(ctx, "k", -1)
	require.ErrorIs(t, err, kv.ErrInvalidTTL)
	_, err = s.Incr(ctx, "k", 1, -1)
	require.ErrorIs(t, err, kv.ErrInvalidTTL)
	_, err = s.CompareAndExpire(ctx, "k", nil, 0)
	require.ErrorIs(t, err, kv.ErrInvalidTTL)
}

// listen serves every connection to a local port with handle.
func listen(t *testing.T, handle func(net.Conn)) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	var mu sync.Mutex
	var conns []net.Conn
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
			wg.Go(func() {
				defer func() { _ = c.Close() }()
				handle(c)
			})
		}
	})
	t.Cleanup(func() {
		_ = l.Close()
		mu.Lock()
		for _, c := range conns {
			_ = c.Close()
		}
		mu.Unlock()
		wg.Wait()
	})
	return l.Addr().String()
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func tryOpen(t *testing.T, cfg config.Redis, logs io.Writer, timeout time.Duration) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	s, err := kv.Open(ctx, config.KV{Driver: config.KVRedis, Redis: cfg},
		kv.Env{Logger: slog.New(slog.NewTextHandler(logs, nil))})
	if err == nil {
		require.NoError(t, s.Close())
	}
	return err
}

// echoingServer rejects every command and quotes its arguments, as some servers
// do for commands they do not know.
func echoingServer(t *testing.T) string {
	return listen(t, func(c net.Conn) {
		r := bufio.NewReader(c)
		length := func() int {
			line, err := r.ReadString('\n')
			if err != nil || len(line) < 3 {
				return -1
			}
			n, _ := strconv.Atoi(strings.TrimSpace(line[1:]))
			return n
		}
		for {
			n := length()
			if n < 0 {
				return
			}
			var args []string
			for range n {
				size := length()
				if size < 0 {
					return
				}
				b := make([]byte, size+2)
				if _, err := io.ReadFull(r, b); err != nil {
					return
				}
				args = append(args, string(b[:size]))
			}
			if _, err := io.WriteString(c, "-ERR rejected: "+strings.Join(args, " ")+"\r\n"); err != nil {
				return
			}
		}
	})
}

func TestSecretsStayOutOfErrorsAndLogs(t *testing.T) {
	const password, sentinelPassword = "marker-password-7f3a", "marker-sentinel-91cd"
	addr := echoingServer(t)
	for name, cfg := range map[string]config.Redis{
		"single":   {Addrs: []string{addr}, Password: password},
		"cluster":  {Addrs: []string{addr, addr}, Password: password},
		"sentinel": {Addrs: []string{addr}, MasterName: "main", Password: password, SentinelPassword: sentinelPassword},
	} {
		t.Run(name, func(t *testing.T) {
			var logs syncBuffer
			err := tryOpen(t, cfg, &logs, 2*time.Second)
			require.Error(t, err)
			for _, secret := range []string{password, sentinelPassword} {
				require.NotContains(t, err.Error(), secret)
				require.NotContains(t, logs.String(), secret)
			}
		})
	}

	var logs syncBuffer
	clientLogger{slog.New(slog.NewTextHandler(&logs, nil)), []string{password}}.
		Printf(context.Background(), "failed: %s", "auth "+password)
	require.Contains(t, logs.String(), "[REDACTED]")
	require.NotContains(t, logs.String(), password)
}

func TestOpenUnreachableFailsFast(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	refused := l.Addr().String()
	require.NoError(t, l.Close())
	silent := listen(t, func(c net.Conn) { _, _ = io.Copy(io.Discard, c) })

	for name, cfg := range map[string]config.Redis{
		"refused":          {Addrs: []string{refused}},
		"silent":           {Addrs: []string{silent}},
		"refused cluster":  {Addrs: []string{refused, refused}},
		"refused sentinel": {Addrs: []string{refused}, MasterName: "main"},
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			require.Error(t, tryOpen(t, cfg, io.Discard, 500*time.Millisecond))
			require.Less(t, time.Since(start), 2*time.Second)
		})
	}
}

// With tls set, the server certificate has to be trusted.
func TestTLSVerifiesTheServer(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "self-signed"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	conf := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	handshakes := make(chan error, 100)
	addr := listen(t, func(c net.Conn) {
		select {
		case handshakes <- tls.Server(c, conf).Handshake():
		default:
		}
	})

	err = tryOpen(t, config.Redis{Addrs: []string{addr}, TLS: true}, io.Discard, 2*time.Second)
	require.ErrorContains(t, err, "certificate")
	require.ErrorContains(t, <-handshakes, "bad certificate") // the client did speak TLS
}
