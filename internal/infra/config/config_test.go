package config

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// testKey builds a valid 32-byte key at run time; it protects nothing.
func testKey(fill byte) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{fill}, 32))
}

func writeConfig(t *testing.T, yaml string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "aiiot.yaml")
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o600))
	return path
}

func load(t *testing.T, yaml string, environ ...string) (*Config, error) {
	t.Helper()
	return Load(writeConfig(t, yaml), WithEnviron(environ))
}

// clusterEnv is a complete, valid cluster configuration.
func clusterEnv(extra ...string) []string {
	return append([]string{
		"AIIOT_MODE=cluster",
		"AIIOT_STORE__DSN=postgres://u@db/aiiot",
		"AIIOT_BUS__URLS=nats://a:4222, nats://b:4222",
		"AIIOT_KV__REDIS__ADDRS=redis:6379",
		"AIIOT_BLOB__S3__ENDPOINT=minio:9000",
		"AIIOT_BLOB__S3__BUCKET=aiiot",
		"AIIOT_SECURITY__MASTER_KEY=" + testKey(1),
		"AIIOT_SECURITY__JWT_SECRET=" + testKey(2),
	}, extra...)
}

func TestDefaultsStandalone(t *testing.T) {
	c, err := Load("", WithEnviron(nil))
	require.NoError(t, err)
	require.Equal(t, ModeStandalone, c.Mode)
	require.Equal(t, []string{RoleAll}, c.Roles)
	require.Equal(t, ":8080", c.HTTP.Listen)
	require.Equal(t, "127.0.0.1:9090", c.Ops.Listen)
	require.Equal(t, StoreSQLite, c.Store.Driver)
	require.Equal(t, BusEmbedded, c.Bus.Driver)
	require.Equal(t, KVMemory, c.KV.Driver)
	require.Equal(t, BlobLocal, c.Blob.Driver)
	require.Equal(t, filepath.Join("data", "aiiot.db"), c.Store.DSN.Reveal())
	require.Equal(t, filepath.Join("data", "nats"), c.Bus.Embedded.StoreDir)
	require.Equal(t, filepath.Join("data", "blobs"), c.Blob.Local.Dir)
	require.True(t, c.Blob.S3.UseSSL)
	require.True(t, c.Blob.S3.PathStyle)
}

func TestDefaultsCluster(t *testing.T) {
	c, err := Load("", WithEnviron(clusterEnv()))
	require.NoError(t, err)
	require.Equal(t, StorePostgres, c.Store.Driver)
	require.Equal(t, BusNATS, c.Bus.Driver)
	require.Equal(t, KVRedis, c.KV.Driver)
	require.Equal(t, BlobS3, c.Blob.Driver)
	require.Equal(t, []DSN{"nats://a:4222", "nats://b:4222"}, c.Bus.URLs)
}

func TestFileAndEnvPrecedence(t *testing.T) {
	const file = `
http: { listen: ":1" }
log: { level: warn }
roles:
blob:
  s3:
kv: { redis: { db: 2 } }
`
	c, err := load(t, file,
		"AIIOT_HTTP__LISTEN=:2",
		"AIIOT_KV__REDIS__DB=3",
		"AIIOT_KV__REDIS__TLS=true",
		"AIIOT_DATA_DIR=/tmp/x",
		"AIIOT_LOG__LEVEL=",             // empty counts as unset
		"AIIOT_TEST_POSTGRES_DSN=other", // not a setting, ignored
	)
	require.NoError(t, err)
	require.Equal(t, ":2", c.HTTP.Listen)
	require.Equal(t, 3, c.KV.Redis.DB)
	require.True(t, c.KV.Redis.TLS)
	require.Equal(t, "/tmp/x", c.DataDir)
	require.Equal(t, "warn", c.Log.Level)
	require.Equal(t, []string{RoleAll}, c.Roles)
	require.True(t, c.Blob.S3.UseSSL, "a key without value keeps its defaults")
}

func TestLoadRejects(t *testing.T) {
	for name, tc := range map[string]struct {
		yaml, env, want string
	}{
		"unknown key":      {yaml: "store: { dns: x }", want: "dns"},
		"unknown env":      {env: "AIIOT_STORE__DNS=x", want: "AIIOT_STORE__DNS"},
		"bad mode":         {yaml: "mode: swarm", want: "mode:"},
		"bad role":         {yaml: "roles: [chef]", want: "roles:"},
		"all plus another": {yaml: "roles: [all, api]", want: "roles:"},
		"bad driver":       {yaml: "kv: { driver: etcd }", want: "kv.driver:"},
		"bad listen":       {yaml: "http: { listen: nope }", want: "http.listen:"},
		"bad public url":   {yaml: "http: { public_url: 'ftp://x' }", want: "http.public_url:"},
		"bad node id":      {yaml: "node: { id: a.b }", want: "node.id:"},
		"bad log level":    {yaml: "log: { level: loud }", want: "log.level:"},
		"bad log format":   {yaml: "log: { format: xml }", want: "log.format:"},
		"postgres dsn":     {yaml: "store: { driver: postgres }", want: "store.dsn:"},
		"nats urls":        {yaml: "bus: { driver: nats }", want: "bus.urls:"},
		"nats url scheme":  {yaml: "bus: { driver: nats, urls: ['nats://a:1', 'b:4222'] }", want: "bus.urls[1]:"},
		"nats two creds":   {yaml: "bus: { driver: nats, urls: ['nats://c2hvcnQ=@a:1'], nats: { credentials_file: x } }", want: "bus.nats.credentials_file:"},
		"nats half cert":   {yaml: "bus: { driver: nats, urls: ['tls://a:1'], nats: { tls: { cert_file: x } } }", want: "bus.nats.tls:"},
		"redis addrs":      {yaml: "kv: { driver: redis }", want: "kv.redis.addrs:"},
		"old redis addr":   {yaml: "kv: { redis: { addr: 'a:1' } }", want: "invalid keys: addr"},
		"redis bad addr":   {yaml: "kv: { driver: redis, redis: { addrs: ['a:1', b] } }", want: "kv.redis.addrs[1]:"},
		"redis cluster db": {yaml: "kv: { driver: redis, redis: { addrs: ['a:1', 'b:1'], db: 1 } }", want: "kv.redis.db:"},
		"ops listen":       {yaml: "ops: { listen: nope }", want: "ops.listen:"},
		"ops collision":    {yaml: "ops: { listen: '127.0.0.1:8080' }", want: "ops.listen:"},
		"s3 public scheme": {yaml: "blob: { driver: s3, s3: { public_endpoint: 'cdn:9000' } }", want: "blob.s3.public_endpoint:"},
		"s3 public path":   {yaml: "blob: { driver: s3, s3: { public_endpoint: 'https://cdn/x' } }", want: "blob.s3.public_endpoint:"},
		"s3 bucket":        {yaml: "blob: { driver: s3 }", want: "blob.s3.bucket:"},
		"s3 endpoint":      {yaml: "blob: { driver: s3, s3: { endpoint: 'http://x' } }", want: "blob.s3.endpoint:"},
		"short master key": {yaml: "security: { master_key: c2hvcnQ= }", want: "security.master_key"},
		"short jwt secret": {yaml: "security: { jwt_secret: c2hvcnQ= }", want: "security.jwt_secret"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := load(t, tc.yaml, tc.env)
			require.ErrorContains(t, err, tc.want)
			require.NotContains(t, err.Error(), "c2hvcnQ=")
		})
	}
	_, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestConnectionSettings(t *testing.T) {
	c, err := load(t, "ops: { listen: '' }", clusterEnv(
		"AIIOT_BUS__NATS__CREDENTIALS_FILE=/run/nats.creds",
		"AIIOT_BUS__NATS__TLS__CA_FILE=/run/ca.pem",
		"AIIOT_BUS__NATS__TLS__CERT_FILE=/run/cert.pem",
		"AIIOT_BUS__NATS__TLS__KEY_FILE=/run/key.pem",
		"AIIOT_KV__REDIS__ADDRS=s1:26379,s2:26379",
		"AIIOT_KV__REDIS__MASTER_NAME=main",
		"AIIOT_KV__REDIS__DB=1", // allowed with Sentinel
		"AIIOT_BLOB__S3__PUBLIC_ENDPOINT=https://files.example.com",
	)...)
	require.NoError(t, err)
	require.Empty(t, c.Ops.Listen, "an empty value in the file disables the listener")
	require.Equal(t, "/run/nats.creds", c.Bus.NATS.CredentialsFile)
	require.Equal(t, NATSTLS{CAFile: "/run/ca.pem", CertFile: "/run/cert.pem", KeyFile: "/run/key.pem"}, c.Bus.NATS.TLS)
	require.Equal(t, []string{"s1:26379", "s2:26379"}, c.KV.Redis.Addrs)
	require.Equal(t, "main", c.KV.Redis.MasterName)
	require.Equal(t, "https://files.example.com", c.Blob.S3.PublicEndpoint)
}

func TestInProcessDriversRejectedWhenDistributed(t *testing.T) {
	drivers := map[string]string{
		"store.driver": StoreSQLite,
		"bus.driver":   BusEmbedded,
		"kv.driver":    KVMemory,
		"blob.driver":  BlobLocal,
	}
	for field, value := range drivers {
		envName := "AIIOT_" + strings.ToUpper(strings.ReplaceAll(field, ".", "__"))
		t.Run("cluster "+field, func(t *testing.T) {
			_, err := Load("", WithEnviron(clusterEnv(envName+"="+value)))
			require.ErrorContains(t, err, fmt.Sprintf("%s: %q is not allowed in cluster mode", field, value))
			require.ErrorContains(t, err, "inside one process")
		})
	}
	t.Run("split roles in standalone", func(t *testing.T) {
		_, err := Load("", WithEnviron(nil), WithRoles([]string{"gateway"}))
		for field := range drivers {
			require.ErrorContains(t, err, field+":")
		}
		require.ErrorContains(t, err, "with roles [gateway]")
		require.ErrorContains(t, err, "security.master_key: required")
	})
	t.Run("split roles in cluster", func(t *testing.T) {
		c, err := Load("", WithEnviron(clusterEnv()), WithRoles([]string{"API", "worker", "api"}))
		require.NoError(t, err)
		require.Equal(t, []string{"api", "worker"}, c.Roles)
	})
	t.Run("cluster secrets", func(t *testing.T) {
		_, err := Load("", WithEnviron([]string{"AIIOT_MODE=cluster"}))
		require.ErrorContains(t, err, "security.master_key: required in cluster mode")
		require.ErrorContains(t, err, "security.jwt_secret: required in cluster mode")
	})
}

func TestPrepareGeneratesPersistsAndReuses(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	start := func(extra ...string) *Config {
		c, err := Load("", WithEnviron(append([]string{"AIIOT_DATA_DIR=" + dir}, extra...)))
		require.NoError(t, err)
		require.NoError(t, c.Prepare())
		return c
	}

	_, err := Load("", WithEnviron([]string{"AIIOT_DATA_DIR=" + dir}))
	require.NoError(t, err)
	require.NoDirExists(t, dir, "Load must not write")

	first := start()
	require.NotEmpty(t, first.Node.ID)
	master, err := first.Security.MasterKeyBytes()
	require.NoError(t, err)
	require.Len(t, master, 32)
	_, err = first.Security.JWTSecretBytes()
	require.NoError(t, err)
	require.NotEqual(t, first.Security.MasterKey, first.Security.JWTSecret)

	path := filepath.Join(dir, "secrets.json")
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	require.Equal(t, first, start())

	configured := start("AIIOT_SECURITY__MASTER_KEY=" + testKey(7))
	require.Equal(t, testKey(7), configured.Security.MasterKey.Reveal(), "configuration wins")
	require.Equal(t, first.Security.JWTSecret, configured.Security.JWTSecret)
	require.Equal(t, first, start(), "and does not alter the file")

	require.NoError(t, os.WriteFile(path, []byte("{broken"), 0o600))
	c, err := Load("", WithEnviron([]string{"AIIOT_DATA_DIR=" + dir}))
	require.NoError(t, err)
	require.ErrorContains(t, c.Prepare(), "secrets.json")
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "{broken", string(b), "a damaged file is never overwritten")
}

func TestPrepareClusterPersistsNothing(t *testing.T) {
	dir := t.TempDir()
	c, err := Load("", WithEnviron(clusterEnv("AIIOT_DATA_DIR="+dir)))
	require.NoError(t, err)
	require.NoError(t, c.Prepare())
	require.NotEmpty(t, c.Node.ID)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestRedaction(t *testing.T) {
	const marker = "hunter2"
	c, err := Load("", WithEnviron(clusterEnv(
		"AIIOT_STORE__DSN=postgres://admin:"+marker+"@db:5432/aiiot?password="+marker,
		"AIIOT_BUS__URLS=nats://"+marker+"@nats:4222",
		"AIIOT_KV__REDIS__PASSWORD="+marker,
		"AIIOT_BLOB__S3__ACCESS_KEY="+marker,
		"AIIOT_BLOB__S3__SECRET_KEY="+marker,
	)))
	require.NoError(t, err)

	var out bytes.Buffer
	for _, v := range []any{c, *c, c.Store, c.Bus, c.KV, c.Blob, c.Security} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
			fmt.Fprintf(&out, verb+"\n", v)
		}
		slog.New(slog.NewTextHandler(&out, nil)).Info("x", "cfg", v)
		slog.New(slog.NewJSONHandler(&out, nil)).Info("x", "cfg", v)
		require.NoError(t, json.NewEncoder(&out).Encode(v))
	}
	y, err := c.RedactedYAML()
	require.NoError(t, err)
	out.Write(y)

	require.NotContains(t, out.String(), marker)
	require.NotContains(t, out.String(), fmt.Sprintf("%x", marker))
	require.NotContains(t, out.String(), testKey(1))
	require.NotContains(t, out.String(), testKey(2))
	require.Contains(t, string(y), "dsn: postgres://REDACTED@db:5432/aiiot")
	require.Contains(t, string(y), "driver: postgres")
	require.Equal(t, marker, c.KV.Redis.Password.Reveal())
}

func TestDSNString(t *testing.T) {
	for in, want := range map[string]string{
		"":                               "",
		"data/aiiot.db":                  "data/aiiot.db",
		"file:a.db?_pragma=key(x)":       "file:a.db",
		"redis:6379":                     "redis:6379",
		"host=db password=x":             redacted,
		"u:p@host:1":                     redacted,
		"postgres://u:p%zz@h/db":         redacted,
		"nats://nats:4222":               "nats://nats:4222",
		"postgres://h/db?sslpassword=pw": "postgres://h/db",
	} {
		require.Equal(t, want, DSN(in).String(), in)
	}
}

func TestRegion(t *testing.T) {
	c, err := Load("", WithEnviron(nil))
	require.NoError(t, err)
	require.Empty(t, c.Node.Region)
	c, err = load(t, "node: { region: cn }", "AIIOT_NODE__REGION=eu")
	require.NoError(t, err)
	require.Equal(t, "eu", c.Node.Region)
}

func TestVoice(t *testing.T) {
	c, err := load(t, "voice: { idle_hangup: 0s, memory_turns: 5 }", "AIIOT_VOICE__PLAYOUT_LEAD=300ms")
	require.NoError(t, err)
	require.Zero(t, c.Voice.IdleHangup)
	require.Equal(t, 5, c.Voice.MemoryTurns)
	require.Equal(t, 300*time.Millisecond, c.Voice.PlayoutLead)
	require.Equal(t, 900*time.Millisecond, c.Voice.EndSilence)
	for yaml, want := range map[string]string{
		"end_silence: 900":        "voice.end_silence:", // nanoseconds
		"fallback_silence: 300ms": "voice.fallback_silence:",
		"playout_lead: 5s":        "voice.playout_lead:",
		"idle_hangup: 1s":         "voice.idle_hangup:",
		"memory_turns: 0":         "voice.memory_turns:",
	} {
		_, err := load(t, "voice: { "+yaml+" }")
		require.ErrorContains(t, err, want)
	}
}

func TestGateway(t *testing.T) {
	c, err := load(t, "gateway: { idle_timeout: 90s, media_queue: 5 }", "AIIOT_GATEWAY__PING_INTERVAL=1m30s")
	require.NoError(t, err)
	require.Equal(t, 90*time.Second, c.Gateway.IdleTimeout)
	require.Equal(t, 90*time.Second, c.Gateway.PingInterval)
	require.Equal(t, 10*time.Second, c.Gateway.HandshakeTimeout)
	require.Equal(t, 5, c.Gateway.MediaQueue)
	require.Equal(t, 65536, c.Gateway.MaxMessageBytes)
	out, err := c.RedactedYAML()
	require.NoError(t, err)
	require.Contains(t, string(out), "idle_timeout: 1m30s", "printed as it is written")

	for yaml, want := range map[string]string{
		"idle_timeout: 30":     "gateway.idle_timeout:", // nanoseconds
		"write_timeout: 0s":    "gateway.write_timeout:",
		"max_connections: 0":   "gateway.max_connections:",
		"max_message_bytes: 9": "gateway.max_message_bytes:",
		"ping_interval: soon":  "ping_interval",
	} {
		_, err := load(t, "gateway: { "+yaml+" }")
		require.ErrorContains(t, err, want, yaml)
	}
}

func TestExampleConfigs(t *testing.T) {
	deploy := filepath.Join("..", "..", "..", "deploy")
	_, err := Load(filepath.Join(deploy, "standalone", "aiiot.yaml"), WithEnviron(nil))
	require.NoError(t, err)
	_, err = Load(filepath.Join(deploy, "cluster", "aiiot.yaml"), WithEnviron([]string{
		"AIIOT_STORE__DSN=postgres://u@db/aiiot",
		"AIIOT_SECURITY__MASTER_KEY=" + testKey(1),
		"AIIOT_SECURITY__JWT_SECRET=" + testKey(2),
	}))
	require.NoError(t, err)
}

func TestRedisSentinelCredentials(t *testing.T) {
	c, err := Load("", WithEnviron([]string{
		"AIIOT_KV__DRIVER=redis",
		"AIIOT_KV__REDIS__ADDRS=s1:26379",
		"AIIOT_KV__REDIS__MASTER_NAME=main",
		"AIIOT_KV__REDIS__SENTINEL_USERNAME=watcher",
		"AIIOT_KV__REDIS__SENTINEL_PASSWORD=sentinel-marker",
	}))
	require.NoError(t, err)
	require.Equal(t, "watcher", c.KV.Redis.SentinelUsername)
	require.Equal(t, "sentinel-marker", c.KV.Redis.SentinelPassword.Reveal())
	out, err := c.RedactedYAML()
	require.NoError(t, err)
	require.NotContains(t, string(out), "sentinel-marker")

	for env, want := range map[string]string{
		"AIIOT_KV__REDIS__SENTINEL_PASSWORD=x": "only used with kv.redis.master_name",
		"AIIOT_KV__REDIS__SENTINEL_USERNAME=x": "only used with kv.redis.master_name",
	} {
		_, err := Load("", WithEnviron([]string{"AIIOT_KV__DRIVER=redis", "AIIOT_KV__REDIS__ADDRS=r:6379", env}))
		require.ErrorContains(t, err, want)
	}
	_, err = Load("", WithEnviron([]string{"AIIOT_KV__DRIVER=redis", "AIIOT_KV__REDIS__ADDRS=s:26379",
		"AIIOT_KV__REDIS__MASTER_NAME=main", "AIIOT_KV__REDIS__SENTINEL_USERNAME=x"}))
	require.ErrorContains(t, err, "kv.redis.sentinel_password: required")
}

func TestStreamReplicas(t *testing.T) {
	load := func(env ...string) (*Config, error) {
		return Load("", WithEnviron(append([]string{"AIIOT_BUS__DRIVER=nats", "AIIOT_BUS__URLS=nats://a:4222"}, env...)))
	}
	c, err := load()
	require.NoError(t, err)
	require.Equal(t, 1, c.Bus.NATS.StreamReplicas)
	for _, n := range []int{1, 3, 5} {
		c, err = load(fmt.Sprintf("AIIOT_BUS__NATS__STREAM_REPLICAS=%d", n))
		require.NoError(t, err)
		require.Equal(t, n, c.Bus.NATS.StreamReplicas)
	}
	for _, n := range []string{"0", "2", "7", "-1"} {
		_, err = load("AIIOT_BUS__NATS__STREAM_REPLICAS=" + n)
		require.ErrorContains(t, err, "bus.nats.stream_replicas:", n)
	}
}

func TestDTUListeners(t *testing.T) {
	const tls = "tls: { listen: ':9443', cert_file: c.pem, key_file: k.pem }"
	for _, yaml := range []string{"listen: ':9000'", tls, "listen: ':9000', " + tls} {
		c, err := load(t, "dtu: { "+yaml+" }")
		require.NoError(t, err, yaml)
		require.True(t, c.DTU.Enabled(), yaml)
	}
	c, err := load(t, "", "AIIOT_DTU__TLS__LISTEN=:9443", "AIIOT_DTU__TLS__CERT_FILE=c.pem", "AIIOT_DTU__TLS__KEY_FILE=k.pem")
	require.NoError(t, err)
	require.Equal(t, DTUTLS{Listen: ":9443", CertFile: "c.pem", KeyFile: "k.pem"}, c.DTU.TLS)
	for yaml, want := range map[string]string{
		"tls: { listen: ':9443' }":                                    "dtu.tls",
		"tls: { listen: ':9443', cert_file: c.pem }":                  "dtu.tls",
		"tls: { cert_file: c.pem, key_file: k.pem }":                  "dtu.tls",
		"tls: { listen: nope, cert_file: c.pem, key_file: k.pem }":    "dtu.tls.listen",
		"listen: ':9443', " + tls:                                     "dtu.tls.listen",
		"tls: { listen: ':8080', cert_file: c.pem, key_file: k.pem }": "dtu.tls.listen",
	} {
		_, err := load(t, "dtu: { "+yaml+" }")
		require.ErrorContains(t, err, want, yaml)
	}
}
