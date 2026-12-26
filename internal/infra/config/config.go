// Package config loads, validates and redacts the aiiotd configuration.
//
// Sources, later ones win: built-in defaults, the YAML file, environment
// variables, command-line overrides. An environment variable is named
// AIIOT_ plus the key path in upper case with "__" between levels, for example
// AIIOT_STORE__DSN for store.dsn.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	yamlv3 "go.yaml.in/yaml/v3"
)

// Deployment modes.
const (
	ModeStandalone = "standalone"
	ModeCluster    = "cluster"
)

// Roles a process can take. RoleAll stands for every other role.
const (
	RoleAll     = "all"
	RoleGateway = "gateway"
	RoleAPI     = "api"
	RoleWorker  = "worker"
)

// Driver names.
const (
	StoreSQLite   = "sqlite"
	StorePostgres = "postgres"
	BusEmbedded   = "embedded"
	BusNATS       = "nats"
	KVMemory      = "memory"
	KVRedis       = "redis"
	BlobLocal     = "local"
	BlobS3        = "s3"
	TSDBStore     = "store"
)

// Config is the effective configuration of one aiiotd process. Credentials are
// held in Secret and DSN fields, so printing or logging a Config, or any part
// of it, is safe.
type Config struct {
	Mode     string   `yaml:"mode"`
	Roles    []string `yaml:"roles"`
	Node     Node     `yaml:"node"`
	DataDir  string   `yaml:"data_dir"`
	HTTP     HTTP     `yaml:"http"`
	Ops      Ops      `yaml:"ops"`
	Console  Console  `yaml:"console"`
	Store    Store    `yaml:"store"`
	Bus      Bus      `yaml:"bus"`
	KV       KV       `yaml:"kv"`
	Blob     Blob     `yaml:"blob"`
	TSDB     TSDB     `yaml:"tsdb"`
	Gateway  Gateway  `yaml:"gateway"`
	Shutdown Shutdown `yaml:"shutdown"`
	Voice    Voice    `yaml:"voice"`
	Security Security `yaml:"security"`
	Xiaozhi  Xiaozhi  `yaml:"xiaozhi"`
	DTU      DTU      `yaml:"dtu"`
	MQTT     MQTT     `yaml:"mqtt"`
	Firmware Firmware `yaml:"firmware"`
	Push     Push     `yaml:"push"`
	Log      Log      `yaml:"log"`
	API      API      `yaml:"api"`
	SMS      Sender   `yaml:"sms"`
	Email    Sender   `yaml:"email"`
}

// Node identifies this process.
type Node struct {
	// ID is unique per process and safe to use as a NATS subject token.
	ID string `yaml:"id"`
	// AdvertiseHost is the host devices use to reach this node directly.
	AdvertiseHost string `yaml:"advertise_host"`
	// Region labels the deployment this node belongs to, such as "cn" or "eu".
	// Regions are separate deployments: the label is only shown, never used for
	// routing.
	Region string `yaml:"region"`
}

// HTTP configures the listener.
type HTTP struct {
	Listen string `yaml:"listen"`
	// PublicURL is the base of every URL handed to devices and apps.
	PublicURL string `yaml:"public_url"`
}

// Console configures the web console that the api role serves.
type Console struct {
	Enabled bool `yaml:"enabled"`
	// Path is where on the public listener, ending with "/".
	Path string `yaml:"path"`
}

// DefaultConsolePath is where the console is served if nothing is said.
const DefaultConsolePath = "/admin/"

// consolePath is one or more plain segments.
var consolePath = regexp.MustCompile(`^(/[A-Za-z0-9_~-][A-Za-z0-9._~-]*)+/$`)

// takenPaths begin what the server serves itself: the APIs, the health checks,
// devices and stored files.
var takenPaths = []string{"api", "healthz", "readyz", "d", "xiaozhi", "blobs", "files", "firmware"}

// Shutdown is how a node leaves: all zero, it goes at once, which suits a
// single node.
type Shutdown struct {
	// Announce is how long the node goes on as before after /readyz has begun
	// to fail, for balancers to notice.
	Announce time.Duration `yaml:"announce"`
	// IdleSpread is the time over which the connections of devices without a
	// conversation are then closed.
	IdleSpread time.Duration `yaml:"idle_spread"`
	// ConversationLimit is how long after that a conversation may still run.
	ConversationLimit time.Duration `yaml:"conversation_limit"`
}

// maxShutdownStep bounds each part of a shutdown.
const maxShutdownStep = 10 * time.Minute

// Total is the time the three parts may take.
func (s Shutdown) Total() time.Duration { return s.Announce + s.IdleSpread + s.ConversationLimit }

func (s Shutdown) validate(fail func(format string, a ...any)) {
	for _, v := range []struct {
		name string
		d    time.Duration
	}{{"announce", s.Announce}, {"idle_spread", s.IdleSpread}, {"conversation_limit", s.ConversationLimit}} {
		if v.d < 0 || v.d > maxShutdownStep {
			fail("shutdown.%s: %s is not between 0 and %s", v.name, v.d, maxShutdownStep)
		}
	}
}

// Ops configures the listener for metrics, health and node details. It has no
// authentication and must not be reachable from outside.
type Ops struct {
	// Listen is host:port; empty disables the listener.
	Listen string `yaml:"listen"`
	// Pprof serves the Go profiler under /debug/pprof/ on this listener. A heap
	// or goroutine dump can show secrets: turn it on only while looking into
	// something, where the port is reachable by operators alone.
	Pprof bool `yaml:"pprof"`
}

// Store selects the relational database.
type Store struct {
	Driver string `yaml:"driver"`
	DSN    DSN    `yaml:"dsn"`
}

// Bus selects the message bus.
type Bus struct {
	Driver string `yaml:"driver"`
	// URLs are the NATS servers, for the nats driver. Credentials go either in
	// the user info part or in NATS.CredentialsFile.
	URLs     []DSN       `yaml:"urls"`
	NATS     BusNATSCfg  `yaml:"nats"`
	Embedded BusEmbedCfg `yaml:"embedded"`
}

// BusNATSCfg configures how the nats driver connects.
type BusNATSCfg struct {
	// CredentialsFile is a NATS .creds file (user JWT and NKey seed).
	CredentialsFile string  `yaml:"credentials_file"`
	TLS             NATSTLS `yaml:"tls"`
	// StreamReplicas is how many servers of an external cluster keep a copy of
	// each stream: 1, 3 or 5.
	StreamReplicas int `yaml:"stream_replicas"`
}

// NATSTLS names PEM files. Setting any of them requires TLS.
type NATSTLS struct {
	// CAFile verifies the server instead of the system roots.
	CAFile string `yaml:"ca_file"`
	// CertFile and KeyFile are the client certificate; set both or neither.
	CertFile string `yaml:"cert_file"`
	KeyFile  string `yaml:"key_file"`
}

// BusEmbedCfg configures the in-process NATS server.
type BusEmbedCfg struct {
	StoreDir string `yaml:"store_dir"`
}

// KV selects the key-value store.
type KV struct {
	Driver string `yaml:"driver"`
	Redis  Redis  `yaml:"redis"`
}

// Redis configures the redis kv driver. Addrs and MasterName pick the topology:
// with MasterName, Addrs are the Sentinels; without it, one address is a single
// node and several are the seeds of a Redis Cluster.
type Redis struct {
	Addrs      []string `yaml:"addrs"`
	MasterName string   `yaml:"master_name"`
	Username   string   `yaml:"username"`
	Password   Secret   `yaml:"password"`
	// SentinelUsername and SentinelPassword authenticate to the Sentinels,
	// which have credentials of their own. Only with MasterName.
	SentinelUsername string `yaml:"sentinel_username"`
	SentinelPassword Secret `yaml:"sentinel_password"`
	DB               int    `yaml:"db"`
	TLS              bool   `yaml:"tls"`
}

// Blob selects the object store.
type Blob struct {
	Driver string       `yaml:"driver"`
	Local  BlobLocalCfg `yaml:"local"`
	S3     S3           `yaml:"s3"`
}

// TSDB selects the time series database.
type TSDB struct {
	// Driver "store" keeps the samples in the relational database.
	Driver string `yaml:"driver"`
	// Retention is how long samples are kept; the worker role removes older
	// ones. 0 keeps them for ever.
	Retention time.Duration `yaml:"retention"`
}

// BlobLocalCfg configures the local directory blob driver.
type BlobLocalCfg struct {
	Dir string `yaml:"dir"`
}

// S3 configures the S3-compatible blob driver.
type S3 struct {
	// Endpoint is host[:port] without a scheme; UseSSL picks http or https.
	Endpoint string `yaml:"endpoint"`
	// PublicEndpoint is http(s)://host[:port], the address under which devices
	// reach the same storage. Signed URLs use it instead of Endpoint when set.
	PublicEndpoint string `yaml:"public_endpoint"`
	Region         string `yaml:"region"`
	Bucket         string `yaml:"bucket"`
	AccessKey      Secret `yaml:"access_key"`
	SecretKey      Secret `yaml:"secret_key"`
	UseSSL         bool   `yaml:"use_ssl"`
	PathStyle      bool   `yaml:"path_style"`
}

// Gateway sets the limits of device connections, per node. Durations are
// written like "30s".
type Gateway struct {
	// MaxConnections is how many devices may be connected at once.
	MaxConnections int `yaml:"max_connections"`
	// HandshakeTimeout bounds authentication, and then the opening exchange.
	HandshakeTimeout time.Duration `yaml:"handshake_timeout"`
	// IdleTimeout closes a connection without messages in either direction.
	// Keep-alive pings do not count.
	IdleTimeout time.Duration `yaml:"idle_timeout"`
	// PingInterval is how often a WebSocket is probed, and how long the answer
	// may take.
	PingInterval time.Duration `yaml:"ping_interval"`
	// WriteTimeout closes a connection that does not take a message in time.
	WriteTimeout time.Duration `yaml:"write_timeout"`
	// MaxMessageBytes limits one message in either direction.
	MaxMessageBytes int `yaml:"max_message_bytes"`
	// ControlQueue is how many control messages may wait for a slow device
	// before it is disconnected.
	ControlQueue int `yaml:"control_queue"`
	// MediaQueue is how many audio frames may wait before the oldest is dropped.
	MediaQueue int `yaml:"media_queue"`
	// PresenceInterval is how often last_seen_at of a connected device is
	// written.
	PresenceInterval time.Duration `yaml:"presence_interval"`
	// CommandCheckInterval is how often a node looks for stored commands of its
	// connected devices that nothing has announced.
	CommandCheckInterval time.Duration `yaml:"command_check_interval"`
}

func (g Gateway) validate(fail func(format string, a ...any)) {
	for _, d := range []struct {
		key string
		v   time.Duration
	}{
		{"handshake_timeout", g.HandshakeTimeout}, {"idle_timeout", g.IdleTimeout},
		{"ping_interval", g.PingInterval}, {"write_timeout", g.WriteTimeout},
		{"presence_interval", g.PresenceInterval}, {"command_check_interval", g.CommandCheckInterval},
	} {
		if d.v < time.Second { // a bare number would be nanoseconds
			fail("gateway.%s: %s is too short; use at least 1s, with a unit", d.key, d.v)
		}
	}
	for _, n := range []struct {
		key    string
		v, min int
	}{
		{"max_connections", g.MaxConnections, 1}, {"max_message_bytes", g.MaxMessageBytes, 1024},
		{"control_queue", g.ControlQueue, 1}, {"media_queue", g.MediaQueue, 1},
	} {
		if n.v < n.min {
			fail("gateway.%s: %d is less than %d", n.key, n.v, n.min)
		}
	}
}

// DTU configures the protocol adapter for transparent DTUs, which has TCP
// listeners of its own: a plain one and one with TLS, each optional.
type DTU struct {
	// Listen is the address the DTUs connect to without TLS; empty turns the
	// listener off.
	Listen string `yaml:"listen"`
	// PublicAddress is the host:port to set in the DTUs; empty derives it from
	// http.public_url and the port of Listen.
	PublicAddress string `yaml:"public_address"`
	// HelloTimeout is the time allowed for the whole opening.
	HelloTimeout time.Duration `yaml:"hello_timeout"`
	// ClockWindow is how far the clock of a DTU may be off.
	ClockWindow time.Duration `yaml:"clock_window"`
	// Heartbeat is how often a DTU sends its keep-alive. One that sends nothing
	// for three times as long is disconnected.
	Heartbeat time.Duration `yaml:"heartbeat"`
	// ReloadInterval is how soon a change to the meters behind a connected
	// gateway is picked up.
	ReloadInterval time.Duration `yaml:"reload_interval"`
	// ConnectionsPerSource limits the connections from one address. Many DTUs
	// can share one behind the address translation of a mobile network.
	ConnectionsPerSource int `yaml:"connections_per_source"`
	// MaxOpening limits the connections that have not yet proven who they are.
	MaxOpening int `yaml:"max_opening"`
	// TrustedProxies are the addresses, or CIDR ranges, of balancers that send
	// the PROXY protocol header, on either listener. A connection from one must
	// have it.
	TrustedProxies []string `yaml:"trusted_proxies"`
	// TLS is the listener for DTUs that use TLS. Only over it, or where the
	// product allows otherwise, can their devices be controlled.
	TLS DTUTLS `yaml:"tls"`
}

// DTUTLS configures the TLS listener of the DTU adapter. It authenticates the
// server only: the DTU proves itself with its opening line.
type DTUTLS struct {
	// Listen is the address; empty turns the listener off.
	Listen string `yaml:"listen"`
	// PublicAddress is the host:port to set in the DTUs, whose host the
	// certificate must name; empty derives it from http.public_url and the port
	// of Listen.
	PublicAddress string `yaml:"public_address"`
	// CertFile and KeyFile are the certificate chain and the private key, in
	// PEM. They are read when the node starts.
	CertFile string `yaml:"cert_file"`
	KeyFile  string `yaml:"key_file"`
}

// Enabled reports whether any listener is on.
func (d DTU) Enabled() bool { return d.Listen != "" || d.TLS.Listen != "" }

// TrustedPrefixes parses TrustedProxies, skipping what Validate rejects.
func (d DTU) TrustedPrefixes() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range d.TrustedProxies {
		if p, ok := parsePrefix(s); ok {
			out = append(out, p)
		}
	}
	return out
}

func (d DTU) validate(g Gateway, fail func(format string, a ...any)) {
	for _, s := range d.TrustedProxies {
		if _, ok := parsePrefix(s); !ok {
			fail("dtu.trusted_proxies: %q is not an address or CIDR range", s)
		}
	}
	if d.Listen != "" {
		if _, _, err := net.SplitHostPort(d.Listen); err != nil {
			fail("dtu.listen: %q is not host:port (empty turns the listener off)", d.Listen)
		}
	}
	if d.PublicAddress != "" {
		if host, port, err := net.SplitHostPort(d.PublicAddress); err != nil || host == "" || port == "" {
			fail("dtu.public_address: %q is not host:port", d.PublicAddress)
		}
	}
	if d.TLS.Listen != "" {
		if _, _, err := net.SplitHostPort(d.TLS.Listen); err != nil {
			fail("dtu.tls.listen: %q is not host:port (empty turns the listener off)", d.TLS.Listen)
		}
		if d.TLS.CertFile == "" || d.TLS.KeyFile == "" {
			fail("dtu.tls.cert_file, dtu.tls.key_file: both are required with dtu.tls.listen")
		}
		if sameListener(d.Listen, d.TLS.Listen) {
			fail("dtu.tls.listen: %q collides with dtu.listen; use another port", d.TLS.Listen)
		}
	} else if d.TLS.CertFile != "" || d.TLS.KeyFile != "" {
		fail("dtu.tls.listen: required with dtu.tls.cert_file and dtu.tls.key_file")
	}
	if d.TLS.PublicAddress != "" {
		if host, port, err := net.SplitHostPort(d.TLS.PublicAddress); err != nil || host == "" || port == "" {
			fail("dtu.tls.public_address: %q is not host:port", d.TLS.PublicAddress)
		}
	}
	for _, v := range []struct {
		key    string
		v, min time.Duration
	}{
		{"hello_timeout", d.HelloTimeout, time.Second}, {"clock_window", d.ClockWindow, 10 * time.Second},
		{"heartbeat", d.Heartbeat, time.Second}, {"reload_interval", d.ReloadInterval, time.Second},
	} {
		if v.v < v.min { // a bare number would be nanoseconds
			fail("dtu.%s: %s is too short; use at least %s, with a unit", v.key, v.v, v.min)
		}
	}
	if d.Enabled() && d.Heartbeat > g.IdleTimeout/2 {
		fail("dtu.heartbeat: %s must be at most half of gateway.idle_timeout %s", d.Heartbeat, g.IdleTimeout)
	}
	if d.Heartbeat%time.Second != 0 {
		fail("dtu.heartbeat: %s is not a whole number of seconds", d.Heartbeat)
	}
	if d.ConnectionsPerSource < 1 {
		fail("dtu.connections_per_source: %d is less than 1", d.ConnectionsPerSource)
	}
	if d.MaxOpening < 1 {
		fail("dtu.max_opening: %d is less than 1", d.MaxOpening)
	}
}

// Voice tunes conversations. Vendors, voices and personas are not here: they
// belong to the tenants, in the database.
type Voice struct {
	// EndSilence ends an utterance when the vendor recognises only whole
	// utterances and so cannot tell where one ends.
	EndSilence time.Duration `yaml:"end_silence"`
	// FallbackSilence ends one when a vendor that normally does so has not.
	FallbackSilence time.Duration `yaml:"fallback_silence"`
	// SpeculateSilence is the pause after which the answer is started with the
	// text so far, without anything of it reaching the device until the end is
	// confirmed; 0 disables it.
	SpeculateSilence time.Duration `yaml:"speculate_silence"`
	// ConfirmSilence ends an utterance of a vendor that sends text as it goes;
	// Complete applies when the text is clearly a whole sentence, Unfinished
	// when it sounds as if more will come. 0 leaves the end to the vendor and
	// to fallback_silence.
	ConfirmSilence           time.Duration `yaml:"confirm_silence"`
	ConfirmSilenceComplete   time.Duration `yaml:"confirm_silence_complete"`
	ConfirmSilenceUnfinished time.Duration `yaml:"confirm_silence_unfinished"`
	// MaxUtterance ends one in any case.
	MaxUtterance time.Duration `yaml:"max_utterance"`
	// RecognitionTimeout is the wait for the text after the end of speech.
	RecognitionTimeout time.Duration `yaml:"recognition_timeout"`
	// ReplyTimeout is the longest silence of the model or the synthesiser
	// before the toy apologises.
	ReplyTimeout time.Duration `yaml:"reply_timeout"`
	// ThinkingTimeout is how long a model that shows it is reasoning may keep
	// the child waiting for its next words. It never shortens ReplyTimeout.
	ThinkingTimeout time.Duration `yaml:"thinking_timeout"`
	// AllowPrivateVendorAddresses lets the vendor clients connect to addresses
	// that are not publicly routable, such as a model server in the same
	// network, and through the proxy of the environment. Any tenant that can
	// set a vendor address then can make the server call hosts of its network.
	AllowPrivateVendorAddresses bool `yaml:"allow_private_vendor_addresses"`
	// BlockedVendorNetworks are addresses or CIDR ranges that the vendor
	// clients do not connect to, besides those that are not public and those of
	// this host: a public range used inside, the public address of a NAT, a
	// NAT64 prefix of your own.
	BlockedVendorNetworks []string `yaml:"blocked_vendor_networks"`
	// ExtraVendorPorts are ports the vendor clients may use besides 443.
	ExtraVendorPorts []int `yaml:"extra_vendor_ports"`
	// ToolTimeout bounds one tool call.
	ToolTimeout time.Duration `yaml:"tool_timeout"`
	// SpeakerTimeout is how long a reply that depends on who is speaking waits
	// to find out.
	SpeakerTimeout time.Duration `yaml:"speaker_timeout"`
	// PlayoutLead is how much audio is sent ahead of its time. It hides network
	// jitter, and is what a device may still play after an interruption.
	PlayoutLead time.Duration `yaml:"playout_lead"`
	// GreetingDelay is how long a new connection must be quiet before the agent
	// says its greeting.
	GreetingDelay time.Duration `yaml:"greeting_delay"`
	// IdleHangup ends the connection of a device that keeps listening while
	// nobody talks, because recognition is billed by time; 0 disables it.
	IdleHangup time.Duration `yaml:"idle_hangup"`
	// SettingsMaxAge is how old the settings of a running conversation may get
	// before they are read again.
	SettingsMaxAge time.Duration `yaml:"settings_max_age"`
	// MemoryTurns is how many turns the model sees word for word. Older ones
	// are summarised.
	MemoryTurns int `yaml:"memory_turns"`
	// WordsDir holds lists of blocked words, added to the built-in ones.
	WordsDir string `yaml:"words_dir"`
	// WakeFollowWindow is how long after a wake word was answered somebody may
	// start to speak before the statistics count the wake-up as followed by
	// nothing.
	WakeFollowWindow time.Duration `yaml:"wake_follow_window"`
	// WakeConsentVersion names the text with which an owner agrees that the
	// wake words of a device are recorded for training. Empty: the server
	// offers no consent and records nothing.
	WakeConsentVersion string `yaml:"wake_consent_version"`
	// WakeCheckConsentVersion names the text with which an owner agrees that
	// the audio of a wake word goes to a speech provider for the second check.
	// While it is empty none does.
	WakeCheckConsentVersion string `yaml:"wake_check_consent_version"`
	// WakeRecordingRetention is how long such a recording is kept, and
	// WakeRecordingsPerDevice how many of one device.
	WakeRecordingRetention  time.Duration `yaml:"wake_recording_retention"`
	WakeRecordingsPerDevice int           `yaml:"wake_recordings_per_device"`
	// CloneRecordingRetention is how long the recording a voice is made of is
	// kept at most; it is deleted as soon as the voice is ready or has failed.
	CloneRecordingRetention time.Duration `yaml:"clone_recording_retention"`
}

func (v Voice) validate(fail func(format string, a ...any)) {
	for _, d := range []struct {
		key    string
		v, min time.Duration
	}{
		{"end_silence", v.EndSilence, 200 * time.Millisecond},
		{"fallback_silence", v.FallbackSilence, v.EndSilence},
		{"max_utterance", v.MaxUtterance, 5 * time.Second},
		{"recognition_timeout", v.RecognitionTimeout, 500 * time.Millisecond},
		{"reply_timeout", v.ReplyTimeout, time.Second},
		{"thinking_timeout", v.ThinkingTimeout, time.Second},
		{"tool_timeout", v.ToolTimeout, time.Second},
		{"speaker_timeout", v.SpeakerTimeout, 100 * time.Millisecond},
		{"playout_lead", v.PlayoutLead, 20 * time.Millisecond},
		{"greeting_delay", v.GreetingDelay, 500 * time.Millisecond},
		{"settings_max_age", v.SettingsMaxAge, time.Second},
		{"wake_follow_window", v.WakeFollowWindow, time.Second},
		{"wake_recording_retention", v.WakeRecordingRetention, time.Hour},
		{"clone_recording_retention", v.CloneRecordingRetention, time.Hour},
	} {
		if d.v < d.min { // a bare number would be nanoseconds
			fail("voice.%s: %s is too short; use at least %s, with a unit", d.key, d.v, d.min)
		}
	}
	if v.SpeculateSilence != 0 && v.SpeculateSilence < 100*time.Millisecond {
		fail("voice.speculate_silence: %s is too short; use at least 100ms, or 0 to disable it", v.SpeculateSilence)
	}
	if c := v.ConfirmSilence; c != 0 {
		if c < 200*time.Millisecond {
			fail("voice.confirm_silence: %s is too short; use at least 200ms, or 0 to disable it", c)
		}
		if v.ConfirmSilenceComplete < 200*time.Millisecond || v.ConfirmSilenceComplete > c {
			fail("voice.confirm_silence_complete: use 200ms to confirm_silence")
		}
		if v.ConfirmSilenceUnfinished < c || v.ConfirmSilenceUnfinished > v.FallbackSilence {
			fail("voice.confirm_silence_unfinished: use confirm_silence to fallback_silence")
		}
	}
	if _, err := v.BlockedVendorPrefixes(); err != nil {
		fail("voice.blocked_vendor_networks: %v", err)
	}
	for _, p := range v.ExtraVendorPorts {
		if p < 1 || p > 65535 {
			fail("voice.extra_vendor_ports: %d is not a port", p)
		}
	}
	if v.PlayoutLead > 2*time.Second {
		fail("voice.playout_lead: %s is more than devices buffer; use at most 2s", v.PlayoutLead)
	}
	if v.IdleHangup != 0 && v.IdleHangup < 10*time.Second {
		fail("voice.idle_hangup: %s is too short; use at least 10s, or 0 to disable it", v.IdleHangup)
	}
	if v.WakeRecordingsPerDevice < 1 {
		fail("voice.wake_recordings_per_device: %d is less than 1", v.WakeRecordingsPerDevice)
	}
	if len(v.WakeCheckConsentVersion) > 64 {
		fail("voice.wake_check_consent_version: use at most 64 bytes")
	}
	if len(v.WakeConsentVersion) > 64 {
		fail("voice.wake_consent_version: use at most 64 bytes")
	}
	if v.MemoryTurns < 2 {
		fail("voice.memory_turns: %d is less than 2", v.MemoryTurns)
	}
}

// BlockedVendorPrefixes parses BlockedVendorNetworks. An address stands for
// itself alone.
func (v Voice) BlockedVendorPrefixes() ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, s := range v.BlockedVendorNetworks {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			a, aerr := netip.ParseAddr(s)
			if aerr != nil || a.Zone() != "" {
				return nil, fmt.Errorf("%q is not an address or a CIDR range", s)
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		// An IPv4-mapped range is meant as the IPv4 one, which is what is matched.
		if a := p.Addr(); a.Is4In6() && p.Bits() >= 96 {
			p = netip.PrefixFrom(a.Unmap(), p.Bits()-96)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// Security holds the root secrets.
type Security struct {
	MasterKey Secret `yaml:"master_key"`
	JWTSecret Secret `yaml:"jwt_secret"`
}

// MasterKeyBytes decodes master_key, which must be 32 bytes.
func (s Security) MasterKeyBytes() ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(s.MasterKey.Reveal())
	if err != nil || len(b) != 32 { // do not wrap err: keep key material out of messages
		return nil, errors.New("security.master_key must be the base64 encoding of exactly 32 bytes")
	}
	return b, nil
}

// JWTSecretBytes decodes jwt_secret, which must be at least 32 bytes.
func (s Security) JWTSecretBytes() ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(s.JWTSecret.Reveal())
	if err != nil || len(b) < 32 {
		return nil, errors.New("security.jwt_secret must be the base64 encoding of at least 32 bytes")
	}
	return b, nil
}

// Log configures logging.
type Log struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"`
}

// SlogLevel parses Level.
func (l Log) SlogLevel() (slog.Level, error) {
	var lv slog.Level
	if err := lv.UnmarshalText([]byte(l.Level)); err != nil {
		return 0, fmt.Errorf("log.level: %q is not one of debug, info, warn, error", l.Level)
	}
	return lv, nil
}

// RedactedYAML renders the configuration with credentials removed.
func (c *Config) RedactedYAML() ([]byte, error) { return yamlv3.Marshal(c) }

// LogValue implements slog.LogValuer with a redacted, config-shaped value.
func (c *Config) LogValue() slog.Value {
	b, err := c.RedactedYAML()
	if err != nil {
		return slog.StringValue("config: " + err.Error())
	}
	var m map[string]any
	if err := yamlv3.Unmarshal(b, &m); err != nil {
		return slog.StringValue("config: " + err.Error())
	}
	return slog.AnyValue(m)
}

// normalize cleans up lists and fills defaults that depend on other values.
func (c *Config) normalize() {
	c.Mode = strings.ToLower(strings.TrimSpace(c.Mode))
	roles := make([]string, 0, len(c.Roles))
	for _, r := range c.Roles {
		if r = strings.ToLower(strings.TrimSpace(r)); r != "" && !slices.Contains(roles, r) {
			roles = append(roles, r)
		}
	}
	if len(roles) == 0 {
		roles = []string{RoleAll}
	}
	c.Roles = roles

	def := func(p *string, v string) {
		if *p == "" {
			*p = v
		}
	}
	def(&c.Console.Path, DefaultConsolePath)
	if !strings.HasSuffix(c.Console.Path, "/") {
		c.Console.Path += "/"
	}
	def(&c.TSDB.Driver, TSDBStore)
	if c.Mode == ModeCluster {
		def(&c.Store.Driver, StorePostgres)
		def(&c.Bus.Driver, BusNATS)
		def(&c.KV.Driver, KVRedis)
		def(&c.Blob.Driver, BlobS3)
	} else {
		def(&c.Store.Driver, StoreSQLite)
		def(&c.Bus.Driver, BusEmbedded)
		def(&c.KV.Driver, KVMemory)
		def(&c.Blob.Driver, BlobLocal)
	}

	if c.DataDir == "" {
		return // reported by Validate
	}
	if c.Store.Driver == StoreSQLite && c.Store.DSN == "" {
		c.Store.DSN = DSN(filepath.Join(c.DataDir, "aiiot.db"))
	}
	if c.Bus.Driver == BusEmbedded {
		def(&c.Bus.Embedded.StoreDir, filepath.Join(c.DataDir, "nats"))
	}
	if c.Blob.Driver == BlobLocal {
		def(&c.Blob.Local.Dir, filepath.Join(c.DataDir, "blobs"))
	}
}

// Distributed reports whether this process shares its state with other
// processes: cluster mode, or any role list other than [all].
func (c *Config) Distributed() bool {
	return c.Mode == ModeCluster || !slices.Equal(c.Roles, []string{RoleAll})
}

// sameListener reports whether two host:port addresses cannot both be bound.
func sameListener(a, b string) bool {
	hostA, portA, errA := net.SplitHostPort(a)
	hostB, portB, errB := net.SplitHostPort(b)
	if errA != nil || errB != nil || portA != portB || portA == "0" {
		return false
	}
	wildcard := func(h string) bool { return h == "" || h == "0.0.0.0" || h == "::" }
	return hostA == hostB || wildcard(hostA) || wildcard(hostB)
}

var nodeIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Validate checks the configuration and reports every problem it finds, each
// one starting with the offending field.
func (c *Config) Validate() error {
	var errs []error
	fail := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	oneOf := func(field, v string, allowed ...string) {
		if !slices.Contains(allowed, v) {
			fail("%s: %q is not one of %s", field, v, strings.Join(allowed, ", "))
		}
	}

	oneOf("mode", c.Mode, ModeStandalone, ModeCluster)
	if len(c.Roles) == 0 {
		fail("roles: at least one role is required")
	}
	for _, r := range c.Roles {
		oneOf("roles", r, RoleAll, RoleGateway, RoleAPI, RoleWorker)
	}
	if len(c.Roles) > 1 && slices.Contains(c.Roles, RoleAll) {
		fail("roles: %q cannot be combined with other roles", RoleAll)
	}
	if c.Node.ID != "" && !nodeIDPattern.MatchString(c.Node.ID) {
		fail("node.id: %q must be 1-64 letters, digits, '-' or '_'", c.Node.ID)
	}
	if c.DataDir == "" {
		fail("data_dir: must not be empty")
	}
	if _, _, err := net.SplitHostPort(c.HTTP.Listen); err != nil {
		fail("http.listen: %q is not host:port", c.HTTP.Listen)
	}
	if c.Console.Enabled {
		first, _, _ := strings.Cut(strings.TrimPrefix(c.Console.Path, "/"), "/")
		if !consolePath.MatchString(c.Console.Path) || slices.Contains(takenPaths, first) {
			fail("console.path: %q must be a path such as /admin/ that the server does not serve otherwise", c.Console.Path)
		}
	}
	if c.Ops.Listen != "" {
		if _, _, err := net.SplitHostPort(c.Ops.Listen); err != nil {
			fail("ops.listen: %q is not host:port (empty disables the listener)", c.Ops.Listen)
		} else if sameListener(c.HTTP.Listen, c.Ops.Listen) {
			fail("ops.listen: %q collides with http.listen %q; use another port", c.Ops.Listen, c.HTTP.Listen)
		}
	}
	if u, err := url.Parse(c.HTTP.PublicURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") ||
		u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		fail("http.public_url: must be a plain http(s)://host[:port][/path] URL")
	}

	oneOf("store.driver", c.Store.Driver, StoreSQLite, StorePostgres)
	oneOf("bus.driver", c.Bus.Driver, BusEmbedded, BusNATS)
	oneOf("kv.driver", c.KV.Driver, KVMemory, KVRedis)
	oneOf("blob.driver", c.Blob.Driver, BlobLocal, BlobS3)
	oneOf("tsdb.driver", c.TSDB.Driver, TSDBStore)
	if r := c.TSDB.Retention; r != 0 && r < time.Hour { // a bare number would be nanoseconds
		fail("tsdb.retention: %s is too short; use at least 1h, with a unit, or 0 to keep samples for ever", r)
	}

	if c.Store.Driver == StorePostgres && c.Store.DSN == "" {
		fail("store.dsn: required by the postgres driver")
	}
	if c.Bus.Driver == BusNATS {
		if len(c.Bus.URLs) == 0 {
			fail("bus.urls: the nats driver needs at least one server URL")
		}
		for i, d := range c.Bus.URLs { // named by position: the value may hold credentials
			u, err := url.Parse(d.Reveal())
			if err != nil || u.Host == "" || !slices.Contains([]string{"nats", "tls", "ws", "wss"}, u.Scheme) {
				fail("bus.urls[%d]: must be a nats://, tls://, ws:// or wss:// URL with a host", i)
			} else if u.User != nil && c.Bus.NATS.CredentialsFile != "" {
				fail("bus.nats.credentials_file: cannot be combined with credentials in bus.urls[%d]", i)
			}
		}
		if t := c.Bus.NATS.TLS; (t.CertFile == "") != (t.KeyFile == "") {
			fail("bus.nats.tls: cert_file and key_file must be set together")
		}
		if n := c.Bus.NATS.StreamReplicas; n != 1 && n != 3 && n != 5 {
			fail("bus.nats.stream_replicas: %d is not one of 1, 3, 5", n)
		}
	}
	if c.KV.Driver == KVRedis {
		r := c.KV.Redis
		if len(r.Addrs) == 0 {
			fail("kv.redis.addrs: the redis driver needs at least one address")
		}
		for i, a := range r.Addrs {
			if host, port, err := net.SplitHostPort(a); err != nil || host == "" || port == "" {
				fail("kv.redis.addrs[%d]: must be host:port", i)
			}
		}
		if len(r.Addrs) > 1 && r.MasterName == "" && r.DB != 0 {
			fail("kv.redis.db: must be 0 with several addrs and no master_name, because Redis Cluster has only database 0")
		}
		if r.MasterName == "" && (r.SentinelUsername != "" || r.SentinelPassword != "") {
			fail("kv.redis.sentinel_username, kv.redis.sentinel_password: only used with kv.redis.master_name")
		}
		if r.SentinelUsername != "" && r.SentinelPassword == "" {
			fail("kv.redis.sentinel_password: required with kv.redis.sentinel_username")
		}
		if c.KV.Redis.DB < 0 {
			fail("kv.redis.db: must not be negative")
		}
	}
	if c.Blob.Driver == BlobS3 {
		if c.Blob.S3.Endpoint == "" || strings.Contains(c.Blob.S3.Endpoint, "/") {
			fail("blob.s3.endpoint: required by the s3 driver, as host[:port] without a scheme (see use_ssl)")
		}
		if c.Blob.S3.Bucket == "" {
			fail("blob.s3.bucket: required by the s3 driver")
		}
		if p := c.Blob.S3.PublicEndpoint; p != "" {
			// A path would not be covered by the signature the storage checks.
			u, err := url.Parse(p)
			if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.Scheme+"://"+u.Host != p {
				fail("blob.s3.public_endpoint: must be exactly http(s)://host[:port], without a path or trailing slash")
			}
		}
	}

	c.Gateway.validate(fail)
	c.Voice.validate(fail)
	c.Xiaozhi.validate(fail)
	c.DTU.validate(c.Gateway, fail)
	c.Shutdown.validate(fail)
	c.Push.validate(fail)
	for _, l := range []struct{ key, address string }{{"dtu.listen", c.DTU.Listen}, {"dtu.tls.listen", c.DTU.TLS.Listen}} {
		if l.address != "" && (sameListener(c.HTTP.Listen, l.address) ||
			(c.Ops.Listen != "" && sameListener(c.Ops.Listen, l.address))) {
			fail("%s: %q collides with http.listen or ops.listen; use another port", l.key, l.address)
		}
	}
	c.MQTT.validate(fail)
	for _, l := range []struct{ key, address string }{{"mqtt.listen", c.MQTT.Listen}, {"mqtt.tls.listen", c.MQTT.TLS.Listen}} {
		if l.address != "" && (sameListener(c.HTTP.Listen, l.address) || sameListener(c.DTU.Listen, l.address) ||
			sameListener(c.DTU.TLS.Listen, l.address) || (c.Ops.Listen != "" && sameListener(c.Ops.Listen, l.address))) {
			fail("%s: %q collides with another listener; use another port", l.key, l.address)
		}
	}
	c.API.validate(fail)
	c.Firmware.validate(fail)

	if c.Distributed() {
		where := "in cluster mode"
		if c.Mode != ModeCluster {
			where = fmt.Sprintf("with roles [%s]", strings.Join(c.Roles, ", "))
		}
		reject := func(field, got, local, use string) {
			if got == local {
				fail("%s: %q is not allowed %s: it keeps state inside one process, which other processes cannot see and which breaks a cluster; use %q",
					field, got, where, use)
			}
		}
		reject("store.driver", c.Store.Driver, StoreSQLite, StorePostgres)
		reject("bus.driver", c.Bus.Driver, BusEmbedded, BusNATS)
		reject("kv.driver", c.KV.Driver, KVMemory, KVRedis)
		reject("blob.driver", c.Blob.Driver, BlobLocal, BlobS3)
		if c.Security.MasterKey == "" {
			fail("security.master_key: required %s: every process must use the same key", where)
		}
		if c.Security.JWTSecret == "" {
			fail("security.jwt_secret: required %s: every process must use the same secret", where)
		}
	}
	if c.Security.MasterKey != "" {
		if _, err := c.Security.MasterKeyBytes(); err != nil {
			errs = append(errs, err)
		}
	}
	if c.Security.JWTSecret != "" {
		if _, err := c.Security.JWTSecretBytes(); err != nil {
			errs = append(errs, err)
		}
	}

	if _, err := c.Log.SlogLevel(); err != nil {
		errs = append(errs, err)
	}
	oneOf("log.format", c.Log.Format, "text", "json")
	return errors.Join(errs...)
}
