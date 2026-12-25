package natsbus

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
)

// syncInterval is how often the embedded server syncs stream files to disk. The
// server's own default is two minutes.
const syncInterval = 10 * time.Second

const startTimeout = 30 * time.Second

func openEmbedded(ctx context.Context, cfg config.Bus, env bus.Env) (bus.Bus, error) {
	dir := cfg.Embedded.StoreDir
	if dir == "" {
		if env.DataDir == "" {
			return nil, errors.New("natsbus: neither bus.embedded.store_dir nor data_dir is set")
		}
		dir = filepath.Join(env.DataDir, "nats")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ns, err := startServer(dir, env.Logger)
	if err != nil {
		return nil, fmt.Errorf("natsbus: embedded server in %s: %w", dir, err)
	}
	b, err := connect(ctx, "", env, nats.InProcessServer(ns))
	if err != nil {
		stopServer(ns)
		return nil, fmt.Errorf("natsbus: connect to embedded server: %w", err)
	}
	b.server = ns
	return b, nil
}

func startServer(dir string, log *slog.Logger) (*server.Server, error) {
	ns, err := server.NewServer(&server.Options{
		ServerName:             "aiiot-embedded",
		DontListen:             true, // in-process connections only
		JetStream:              true,
		StoreDir:               dir,
		SyncInterval:           syncInterval,
		NoSigs:                 true,
		DisableJetStreamBanner: true,
	})
	if err != nil {
		return nil, err
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	sl := &serverLog{log: log}
	ns.SetLoggerV2(sl, false, false, false)
	ns.Start() // recovers the streams before it returns
	// A server that reported a fatal error never becomes ready: do not wait.
	if sl.fatal() != "" || !ns.ReadyForConnections(startTimeout) || !ns.JetStreamEnabled() {
		stopServer(ns)
		if msg := sl.fatal(); msg != "" {
			return nil, errors.New(msg)
		}
		return nil, errors.New("did not start")
	}
	return ns, nil
}

func stopServer(ns *server.Server) {
	ns.Shutdown()
	ns.WaitForShutdown()
}

// serverLog forwards the server's log. It keeps the last fatal message, which
// is how the server reports why it could not start.
type serverLog struct {
	log  *slog.Logger
	mu   sync.Mutex
	last string
}

func (l *serverLog) fatal() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.last
}

func (l *serverLog) Noticef(format string, v ...any) { l.log.Debug(fmt.Sprintf(format, v...)) }
func (l *serverLog) Debugf(format string, v ...any)  { l.log.Debug(fmt.Sprintf(format, v...)) }
func (l *serverLog) Tracef(string, ...any)           {}
func (l *serverLog) Warnf(format string, v ...any)   { l.log.Warn(fmt.Sprintf(format, v...)) }
func (l *serverLog) Errorf(format string, v ...any)  { l.log.Error(fmt.Sprintf(format, v...)) }
func (l *serverLog) Fatalf(format string, v ...any) {
	msg := fmt.Sprintf(format, v...)
	l.mu.Lock()
	l.last = msg
	l.mu.Unlock()
	l.log.Error(msg)
}
