// Package rediskv implements the Redis kv driver for a single node, Sentinel
// and Redis Cluster.
//
// Commands honour the context deadline. A context that is canceled without a
// deadline does not interrupt a command in flight, which then ends by the
// socket timeout.
//
// Idempotent commands are retried after a network error. SetNX, Incr and
// CompareAndDelete are not, because repeating one whose reply was lost would
// give a wrong answer; when they fail with a network error, they may or may not
// have taken effect.
package rediskv

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/redis/go-redis/v9/maintnotifications"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
)

func init() {
	kv.Register(config.KVRedis, open)
}

const (
	dialTimeout = 3 * time.Second
	ioTimeout   = 3 * time.Second
)

// script keeps the source next to the hash, for servers that lack the script.
type script struct{ src, hash string }

func newScript(src string) script { return script{src, redis.NewScript(src).Hash()} }

// The scripts touch one key each, so they work on Redis Cluster.
var (
	// incrScript returns the new value as a string: a Lua number would lose
	// precision above 2^53.
	incrScript = newScript(`
local created = redis.call('exists', KEYS[1]) == 0
redis.call('incrby', KEYS[1], ARGV[1])
if created and ARGV[2] ~= '0' then redis.call('pexpire', KEYS[1], ARGV[2]) end
return redis.call('get', KEYS[1])`)
	persistScript = newScript(`
if redis.call('exists', KEYS[1]) == 0 then return 0 end
redis.call('persist', KEYS[1])
return 1`)
	compareAndDeleteScript = newScript(`
if redis.call('get', KEYS[1]) ~= ARGV[1] then return 0 end
return redis.call('del', KEYS[1])`)
	compareAndExpireScript = newScript(`
if redis.call('get', KEYS[1]) ~= ARGV[1] then return 0 end
return redis.call('pexpire', KEYS[1], ARGV[2])`)
)

type store struct {
	c       redis.UniversalClient
	cluster bool
	secrets []string

	close    sync.Once
	closeErr error
}

var _ kv.Store = (*store)(nil)

// options maps the configuration to the client options. The client picks the
// topology from them: Sentinel with a MasterName, otherwise Redis Cluster with
// several addresses and a single node with one.
func options(cfg config.Redis, env kv.Env) *redis.UniversalOptions {
	o := &redis.UniversalOptions{
		Addrs:      cfg.Addrs,
		MasterName: cfg.MasterName,
		ClientName: env.NodeID,
		Username:   cfg.Username,
		Password:   cfg.Password.Reveal(),
		DB:         cfg.DB,

		DialTimeout:           dialTimeout,
		ReadTimeout:           ioTimeout,
		WriteTimeout:          ioTimeout,
		ContextTimeoutEnabled: true,
		DialerRetries:         2,
		// Only managed Redis services send these; asking others just logs.
		MaintNotificationsConfig: &maintnotifications.Config{Mode: maintnotifications.ModeDisabled},
	}
	if cfg.MasterName != "" {
		o.SentinelUsername = cfg.SentinelUsername
		o.SentinelPassword = cfg.SentinelPassword.Reveal()
	}
	if !isCluster(cfg) {
		// A cluster client retries through its redirect budget instead.
		o.MaxRetries = 2
	}
	if cfg.TLS {
		// The server name is taken from each address that is dialed.
		o.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	return o
}

func isCluster(cfg config.Redis) bool { return cfg.MasterName == "" && len(cfg.Addrs) > 1 }

func open(ctx context.Context, cfg config.KV, env kv.Env) (kv.Store, error) {
	r := cfg.Redis
	if len(r.Addrs) == 0 {
		return nil, errors.New("rediskv: no address configured")
	}
	s := &store{cluster: isCluster(r)}
	for _, p := range []config.Secret{r.Password, r.SentinelPassword} {
		if p != "" {
			s.secrets = append(s.secrets, p.Reveal())
		}
	}
	if env.Logger != nil {
		// The client library has one logger per process.
		redis.SetLogger(clientLogger{env.Logger, s.secrets})
	}
	s.c = redis.NewUniversalClient(options(r, env))
	if err := s.Ping(ctx); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

// redact removes the passwords from text that came from a server or the client
// library; a server may quote the arguments of a command it rejects.
func redact(msg string, secrets []string) string {
	for _, s := range secrets {
		msg = strings.ReplaceAll(msg, s, "[REDACTED]")
	}
	return msg
}

type clientLogger struct {
	l       *slog.Logger
	secrets []string
}

// Printf implements the logging interface of go-redis.
func (c clientLogger) Printf(ctx context.Context, format string, v ...any) {
	c.l.WarnContext(ctx, redact(fmt.Sprintf(format, v...), c.secrets), "component", "go-redis")
}

type redactedError struct {
	msg string
	err error
}

func (e redactedError) Error() string { return e.msg }
func (e redactedError) Unwrap() error { return e.err }

// Is makes every failure of an operation one of an unavailable store: what the
// contract answers otherwise is returned as such and not wrapped.
func (e redactedError) Is(target error) bool { return target == kv.ErrUnavailable }

// wrap adds the operation to an error. Keys are left out: they can hold tokens.
func (s *store) wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	msg := "rediskv: " + op + ": " + err.Error()
	return redactedError{redact(msg, s.secrets), err}
}

// millis rounds a positive TTL up to whole milliseconds.
func millis(ttl time.Duration) int64 {
	ms := int64(ttl / time.Millisecond)
	if ttl%time.Millisecond > 0 {
		ms++
	}
	return ms
}

// onceCmd is a command the client must not send a second time. Redirects of a
// cluster, which mean the command did not run, are still followed.
type onceCmd struct{ *redis.Cmd }

// NoRetry implements redis.Cmder.
func (onceCmd) NoRetry() bool { return true }

// eval runs a script on one key, sending its text only when the server does
// not have it yet.
func (s *store) eval(ctx context.Context, once bool, sc script, key string, args ...any) *redis.Cmd {
	run := func(name, body string) *redis.Cmd {
		cmd := redis.NewCmd(ctx, append([]any{name, body, 1, key}, args...)...)
		cmd.SetFirstKeyPos(3) // routes the command on a cluster
		var c redis.Cmder = cmd
		if once {
			c = onceCmd{cmd}
		}
		_ = s.c.Process(ctx, c) // the error is also kept in cmd
		return cmd
	}
	cmd := run("evalsha", sc.hash)
	if redis.HasErrorPrefix(cmd.Err(), "NOSCRIPT") {
		return run("eval", sc.src)
	}
	return cmd
}

// Get implements kv.Store.
func (s *store) Get(ctx context.Context, key string) ([]byte, error) {
	val, err := s.c.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return nil, kv.ErrNotFound
	}
	if err != nil {
		return nil, s.wrap("get", err)
	}
	return []byte(val), nil
}

func setArgs(key string, val []byte, ttl time.Duration, extra ...any) []any {
	args := append([]any{"set", key, val}, extra...)
	if ttl > 0 {
		args = append(args, "px", millis(ttl))
	}
	return args
}

// Set implements kv.Store.
func (s *store) Set(ctx context.Context, key string, val []byte, ttl time.Duration) error {
	if ttl < 0 {
		return kv.ErrInvalidTTL
	}
	return s.wrap("set", s.c.Do(ctx, setArgs(key, val, ttl)...).Err())
}

// SetNX implements kv.Store.
func (s *store) SetNX(ctx context.Context, key string, val []byte, ttl time.Duration) (bool, error) {
	if ttl < 0 {
		return false, kv.ErrInvalidTTL
	}
	cmd := redis.NewCmd(ctx, setArgs(key, val, ttl, "nx")...)
	err := s.c.Process(ctx, onceCmd{cmd})
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, s.wrap("setnx", err)
	}
	return true, nil
}

// Delete implements kv.Store.
func (s *store) Delete(ctx context.Context, keys ...string) error {
	switch {
	case len(keys) == 0:
		return nil
	case !s.cluster || len(keys) == 1:
		return s.wrap("delete", s.c.Del(ctx, keys...).Err())
	}
	// The keys of a cluster live in different slots, which one DEL cannot span.
	// The pipeline sends one DEL per key, batched by node.
	_, err := s.c.Pipelined(ctx, func(p redis.Pipeliner) error {
		for _, key := range keys {
			p.Del(ctx, key)
		}
		return nil
	})
	return s.wrap("delete", err)
}

// Expire implements kv.Store.
func (s *store) Expire(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	var (
		ok  bool
		err error
	)
	switch {
	case ttl < 0:
		return false, kv.ErrInvalidTTL
	case ttl == 0:
		ok, err = s.eval(ctx, false, persistScript, key).Bool()
	default:
		ok, err = s.c.Do(ctx, "pexpire", key, millis(ttl)).Bool()
	}
	return ok, s.wrap("expire", err)
}

// Incr implements kv.Store.
func (s *store) Incr(ctx context.Context, key string, delta int64, ttl time.Duration) (int64, error) {
	if ttl < 0 {
		return 0, kv.ErrInvalidTTL
	}
	n, err := s.eval(ctx, true, incrScript, key, delta, millis(ttl)).Int64()
	if err != nil {
		var reply redis.Error
		if errors.As(err, &reply) && (strings.Contains(err.Error(), "not an integer") ||
			strings.Contains(err.Error(), "would overflow")) {
			return 0, kv.ErrNotInteger
		}
		return 0, s.wrap("incr", err)
	}
	return n, nil
}

// CompareAndDelete implements kv.Store.
func (s *store) CompareAndDelete(ctx context.Context, key string, expect []byte) (bool, error) {
	ok, err := s.eval(ctx, true, compareAndDeleteScript, key, expect).Bool()
	return ok, s.wrap("compare and delete", err)
}

// CompareAndExpire implements kv.Store.
func (s *store) CompareAndExpire(ctx context.Context, key string, expect []byte, ttl time.Duration) (bool, error) {
	if ttl <= 0 {
		return false, kv.ErrInvalidTTL
	}
	ok, err := s.eval(ctx, false, compareAndExpireScript, key, expect, millis(ttl)).Bool()
	return ok, s.wrap("compare and expire", err)
}

// Ping implements kv.Store. It is one round trip, to any node of a cluster: a
// lost shard does not make every aiiotd node unready at once.
func (s *store) Ping(ctx context.Context) error {
	return s.wrap("ping", s.c.Ping(ctx).Err())
}

// Close implements kv.Store.
func (s *store) Close() error {
	s.close.Do(func() { s.closeErr = s.wrap("close", s.c.Close()) })
	return s.closeErr
}
