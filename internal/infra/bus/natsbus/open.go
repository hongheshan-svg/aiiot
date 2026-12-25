package natsbus

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/nats-io/nkeys"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
)

const (
	connectTimeout = 5 * time.Second
	reconnectWait  = 500 * time.Millisecond
	// pingInterval bounds how long a silent partition goes unnoticed: about
	// (maxPingsOut+1) intervals.
	pingInterval = 10 * time.Second
	maxPingsOut  = 2
)

func init() {
	bus.Register(config.BusEmbedded, openEmbedded)
	bus.Register(config.BusNATS, openExternal)
}

func openExternal(ctx context.Context, cfg config.Bus, env bus.Env) (bus.Bus, error) {
	if len(cfg.URLs) == 0 {
		return nil, errors.New("natsbus: no server URLs")
	}
	urls := make([]string, len(cfg.URLs))
	for i, u := range cfg.URLs {
		urls[i] = u.Reveal()
	}
	opts, err := securityOptions(cfg.NATS)
	if err != nil {
		return nil, err
	}
	b, err := connect(ctx, strings.Join(urls, ","), env, opts...)
	if err != nil {
		// Client errors may quote a URL, and with it a password or token.
		return nil, fmt.Errorf("natsbus: connect: %w", redact(err, urls))
	}
	b.replicas = max(cfg.NATS.StreamReplicas, 1)
	if err := b.checkJetStream(ctx); err != nil {
		_ = b.Close()
		return nil, err
	}
	return b, nil
}

// securityOptions turns the configured files into client options. It reads them
// first, so that a bad one is reported by name instead of as a failed connect.
func securityOptions(cfg config.BusNATSCfg) ([]nats.Option, error) {
	var opts []nats.Option
	read := func(key, file string) ([]byte, error) {
		data, err := os.ReadFile(file) // the error names the file
		if err != nil {
			return nil, fmt.Errorf("natsbus: bus.nats.%s: %w", key, err)
		}
		return data, nil
	}
	if file := cfg.CredentialsFile; file != "" {
		data, err := read("credentials_file", file)
		if err != nil {
			return nil, err
		}
		_, jwtErr := nkeys.ParseDecoratedJWT(data)
		kp, keyErr := nkeys.ParseDecoratedNKey(data)
		if kp != nil {
			kp.Wipe()
		}
		clear(data)
		if jwtErr != nil || keyErr != nil { // the causes may quote key material
			return nil, fmt.Errorf("natsbus: bus.nats.credentials_file: %s is not a NATS credentials file", file)
		}
		opts = append(opts, nats.UserCredentials(file))
	}
	t := cfg.TLS
	if t.CAFile == "" && t.CertFile == "" && t.KeyFile == "" {
		return opts, nil
	}
	opts = append(opts, nats.Secure(&tls.Config{MinVersion: tls.VersionTLS12}))
	if t.CAFile != "" {
		data, err := read("tls.ca_file", t.CAFile)
		if err != nil {
			return nil, err
		}
		if !x509.NewCertPool().AppendCertsFromPEM(data) {
			return nil, fmt.Errorf("natsbus: bus.nats.tls.ca_file: %s holds no PEM certificate", t.CAFile)
		}
		opts = append(opts, nats.RootCAs(t.CAFile))
	}
	if t.CertFile != "" || t.KeyFile != "" {
		cert, err := read("tls.cert_file", t.CertFile)
		if err != nil {
			return nil, err
		}
		key, err := read("tls.key_file", t.KeyFile)
		if err != nil {
			return nil, err
		}
		if _, err := tls.X509KeyPair(cert, key); err != nil {
			return nil, fmt.Errorf("natsbus: bus.nats.tls: cert_file %s with key_file %s: %w", t.CertFile, t.KeyFile, err)
		}
		opts = append(opts, nats.ClientCert(t.CertFile, t.KeyFile))
	}
	return opts, nil
}

// redact removes credentials of the URLs from the message of err.
func redact(err error, urls []string) error {
	msg := err.Error()
	for _, raw := range urls {
		secrets := []string{raw}
		if u, perr := url.Parse(raw); perr == nil && u.User != nil {
			secrets = append(secrets, u.User.String())
			if p, ok := u.User.Password(); ok {
				secrets = append(secrets, p)
			} else {
				secrets = append(secrets, u.User.Username()) // a token
			}
		}
		for _, s := range secrets {
			if s != "" {
				msg = strings.ReplaceAll(msg, s, "[redacted]")
			}
		}
	}
	if msg == err.Error() {
		return err
	}
	return errors.New(msg)
}

// connect dials and wraps the connection in a Bus.
func connect(ctx context.Context, servers string, env bus.Env, extra ...nats.Option) (*Bus, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	log := env.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	timeout := connectTimeout
	if d, ok := ctx.Deadline(); ok {
		timeout = min(timeout, time.Until(d))
	}
	b := &Bus{log: log, replicas: 1, subs: map[*plainSub]struct{}{}}
	b.ctx, b.cancel = context.WithCancel(context.Background())
	opts := append([]nats.Option{
		nats.Name(env.NodeID),
		nats.Timeout(timeout),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(reconnectWait),
		nats.IgnoreAuthErrorAbort(), // keep trying while credentials are rotated
		// Fail publishes during an outage instead of holding them in memory,
		// where they would be lost silently if the process stopped.
		nats.ReconnectBufSize(-1),
		nats.PingInterval(pingInterval),
		nats.MaxPingsOutstanding(maxPingsOut),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			if !b.isClosing() {
				log.Warn("bus disconnected", "error", err)
			}
		}),
		// ConnectedAddr is host:port only; URLs may hold credentials.
		nats.ReconnectHandler(func(c *nats.Conn) { log.Info("bus reconnected", "server", c.ConnectedAddr()) }),
		nats.ClosedHandler(func(c *nats.Conn) {
			if !b.isClosing() {
				log.Error("bus connection closed for good", "error", c.LastError())
			}
		}),
		nats.ErrorHandler(func(_ *nats.Conn, s *nats.Subscription, err error) {
			subject := ""
			if s != nil {
				subject = s.Subject
			}
			log.Error("bus error", "subject", subject, "error", err) // includes dropped messages of slow consumers
		}),
	}, extra...)

	nc, err := nats.Connect(servers, opts...)
	if err != nil {
		b.cancel()
		return nil, err
	}
	js, err := jetstream.New(nc)
	if err != nil {
		nc.Close()
		b.cancel()
		return nil, err
	}
	b.nc, b.js = nc, js
	return b, nil
}

// checkJetStream fails when the server has no JetStream for this account. Other
// errors, such as a cluster that is electing a leader, only get a warning.
func (b *Bus) checkJetStream(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	_, err := b.js.AccountInfo(ctx)
	if errors.Is(err, jetstream.ErrJetStreamNotEnabled) || errors.Is(err, jetstream.ErrJetStreamNotEnabledForAccount) {
		return fmt.Errorf("natsbus: %w", err)
	}
	if err != nil {
		b.log.Warn("bus: JetStream is not answering yet", "error", err)
	}
	return nil
}
