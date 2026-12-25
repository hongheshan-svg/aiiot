package natsbus_test

import (
	"context"
	"crypto/rand"
	"net"
	"os"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/bus/natsbus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
)

const externalEnv = "AIIOT_TEST_NATS_URL"

func testContext(t testing.TB) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func openBus(t testing.TB, cfg config.Bus) bus.Bus {
	t.Helper()
	b, err := bus.Open(testContext(t), cfg, bus.Env{NodeID: "test-" + rand.Text()[:8], DataDir: t.TempDir()})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	return b
}

func embeddedConfig(dir string) config.Bus {
	return config.Bus{Driver: config.BusEmbedded, Embedded: config.BusEmbedCfg{StoreDir: dir}}
}

func natsConfig(url string) config.Bus {
	return config.Bus{Driver: config.BusNATS, URLs: []config.DSN{config.DSN(url)}}
}

func externalURL(t testing.TB) string {
	url := os.Getenv(externalEnv)
	if url == "" {
		t.Skip(externalEnv + " is not set")
	}
	return url
}

// testServer is a listening NATS server owned by a test, which can restart it.
type testServer struct {
	t    testing.TB
	opts server.Options
	ns   *server.Server
}

func startTestServer(t testing.TB, configure ...func(*server.Options)) *testServer {
	s := &testServer{t: t, opts: server.Options{
		Host: "127.0.0.1", Port: server.RANDOM_PORT, JetStream: true, StoreDir: t.TempDir(),
		NoLog: true, NoSigs: true,
	}}
	for _, f := range configure {
		f(&s.opts)
	}
	s.start()
	t.Cleanup(s.stop)
	return s
}

func (s *testServer) start() {
	s.t.Helper()
	opts := s.opts
	ns, err := server.NewServer(&opts)
	require.NoError(s.t, err)
	ns.Start()
	require.True(s.t, ns.ReadyForConnections(10*time.Second))
	s.ns = ns
	s.opts.Port = ns.Addr().(*net.TCPAddr).Port // keep it across restarts
}

func (s *testServer) stop() {
	s.ns.Shutdown()
	s.ns.WaitForShutdown()
}

func (s *testServer) url() string { return s.ns.ClientURL() }

func receive[T any](t testing.TB, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting")
		panic("unreachable")
	}
}

// newStream creates a stream capturing name.> and returns its name.
func newStream(t testing.TB, b bus.Bus) string {
	t.Helper()
	name := "t_" + rand.Text()
	require.NoError(t, b.EnsureStream(testContext(t), bus.StreamConfig{Name: name, Subjects: []string{name + ".>"}, MaxAge: time.Hour}))
	return name
}
