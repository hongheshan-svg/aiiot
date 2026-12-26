package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/go-viper/mapstructure/v2"
	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/v2"
)

const envPrefix = "AIIOT_"

// defaults lists every configuration key; it doubles as the set of keys that
// environment variables may name. Drivers are empty here because their default
// depends on the mode (see normalize).
func defaults() map[string]any {
	return map[string]any{
		"mode":                                 ModeStandalone,
		"roles":                                []string{RoleAll},
		"node.id":                              "",
		"node.advertise_host":                  "",
		"node.region":                          "",
		"data_dir":                             "./data",
		"http.listen":                          ":8080",
		"http.public_url":                      "http://127.0.0.1:8080",
		"console.enabled":                      true,
		"console.path":                         DefaultConsolePath,
		"ops.listen":                           "127.0.0.1:9090",
		"ops.pprof":                            false,
		"shutdown.announce":                    "0s",
		"shutdown.idle_spread":                 "0s",
		"shutdown.conversation_limit":          "0s",
		"store.driver":                         "",
		"store.dsn":                            "",
		"bus.driver":                           "",
		"bus.urls":                             []string{},
		"bus.nats.credentials_file":            "",
		"bus.nats.tls.ca_file":                 "",
		"bus.nats.tls.cert_file":               "",
		"bus.nats.tls.key_file":                "",
		"bus.nats.stream_replicas":             1,
		"bus.embedded.store_dir":               "",
		"kv.driver":                            "",
		"kv.redis.addrs":                       []string{},
		"kv.redis.master_name":                 "",
		"kv.redis.username":                    "",
		"kv.redis.password":                    "",
		"kv.redis.sentinel_username":           "",
		"kv.redis.sentinel_password":           "",
		"kv.redis.db":                          0,
		"kv.redis.tls":                         false,
		"blob.driver":                          "",
		"blob.local.dir":                       "",
		"blob.s3.endpoint":                     "",
		"blob.s3.public_endpoint":              "",
		"blob.s3.region":                       "",
		"blob.s3.bucket":                       "",
		"blob.s3.access_key":                   "",
		"blob.s3.secret_key":                   "",
		"blob.s3.use_ssl":                      true,
		"blob.s3.path_style":                   true,
		"tsdb.driver":                          "",
		"tsdb.retention":                       "0s",
		"gateway.max_connections":              20000,
		"gateway.handshake_timeout":            "10s",
		"gateway.idle_timeout":                 "2m",
		"gateway.ping_interval":                "30s",
		"gateway.write_timeout":                "10s",
		"gateway.max_message_bytes":            64 << 10,
		"gateway.control_queue":                64,
		"gateway.media_queue":                  64,
		"gateway.presence_interval":            "3m",
		"gateway.command_check_interval":       "15s",
		"voice.end_silence":                    "900ms",
		"voice.fallback_silence":               "2s",
		"voice.speculate_silence":              "180ms",
		"voice.confirm_silence":                "480ms",
		"voice.confirm_silence_complete":       "360ms",
		"voice.confirm_silence_unfinished":     "1200ms",
		"voice.max_utterance":                  "30s",
		"voice.recognition_timeout":            "3s",
		"voice.reply_timeout":                  "10s",
		"voice.thinking_timeout":               "20s",
		"voice.allow_private_vendor_addresses": false,
		"voice.blocked_vendor_networks":        []string{},
		"voice.extra_vendor_ports":             []string{}, // a list in the environment
		"voice.tool_timeout":                   "10s",
		"voice.speaker_timeout":                "1500ms",
		"voice.playout_lead":                   "240ms",
		"voice.greeting_delay":                 "2s",
		"voice.idle_hangup":                    "1m",
		"voice.settings_max_age":               "30s",
		"voice.memory_turns":                   20,
		"voice.words_dir":                      "",
		"voice.wake_follow_window":             "10s",
		"voice.wake_consent_version":           "",
		"voice.wake_check_consent_version":     "",
		"voice.wake_recording_retention":       "4320h",
		"voice.wake_recordings_per_device":     200,
		"voice.clone_recording_retention":      "168h",
		"xiaozhi.default_product":              "",
		"xiaozhi.token_ttl":                    "8760h",
		"xiaozhi.protocol_version":             1,
		"xiaozhi.sample_rate":                  24000,
		"xiaozhi.frame_duration":               "60ms",
		"xiaozhi.activation_code_ttl":          "10m",
		"xiaozhi.trusted_proxies":              []string{},
		"xiaozhi.requests_per_minute":          300,
		"xiaozhi.registrations_per_hour":       30,
		"xiaozhi.activation_failures_per_10m":  60,
		"push.interval":                        "5s",
		"push.merge_window":                    "10s",
		"push.repeat_after":                    "15m",
		"push.repeat_window":                   "30m",
		"push.hourly_cap":                      10,
		"push.max_phones":                      10,
		"push.max_attempts":                    6,
		"push.max_age":                         "24h",
		"push.retention":                       "720h",
		"firmware.max_size":                    32 << 20,
		"firmware.max_downloads":               32,
		"firmware.attempts":                    3,
		"firmware.attempt_timeout":             "1h",
		"firmware.pending_timeout":             "168h",
		"firmware.link_ttl":                    "1h",
		"firmware.download_timeout":            "30m",
		"dtu.listen":                           "",
		"dtu.public_address":                   "",
		"dtu.tls.listen":                       "",
		"dtu.tls.public_address":               "",
		"dtu.tls.cert_file":                    "",
		"dtu.tls.key_file":                     "",
		"dtu.hello_timeout":                    "10s",
		"dtu.clock_window":                     "5m",
		"dtu.heartbeat":                        "30s",
		"dtu.reload_interval":                  "15s",
		"dtu.connections_per_source":           256,
		"dtu.max_opening":                      1024,
		"dtu.trusted_proxies":                  []string{},
		"security.master_key":                  "",
		"security.jwt_secret":                  "",
		"log.level":                            "info",
		"log.format":                           "text",
		"api.trusted_proxies":                  []string{},
		"mqtt.listen":                          "",
		"mqtt.public_address":                  "",
		"mqtt.tls.listen":                      "",
		"mqtt.tls.public_address":              "",
		"mqtt.tls.cert_file":                   "",
		"mqtt.tls.key_file":                    "",
		"mqtt.udp.listen":                      ":8884",
		"mqtt.udp.public_address":              "",
		"mqtt.credential_ttl":                  "720h",
		"mqtt.connections_per_source":          256,
		"mqtt.max_opening":                     1024,
		"mqtt.trusted_proxies":                 []string{},
		"sms.driver":                           "",
		"email.driver":                         "",
	}
}

type loadOptions struct {
	environ func() []string
	roles   []string
}

// Option customizes Load.
type Option func(*loadOptions)

// WithEnviron replaces os.Environ as the source of environment variables.
func WithEnviron(environ []string) Option {
	return func(o *loadOptions) { o.environ = func() []string { return environ } }
}

// WithRoles overrides the configured roles, for the --roles flag.
func WithRoles(roles []string) Option {
	return func(o *loadOptions) { o.roles = roles }
}

// Load reads the YAML file at path (empty means no file), applies environment
// and option overrides, fills defaults and validates the result. It does not
// write anything; call Prepare before starting a node.
func Load(path string, opts ...Option) (*Config, error) {
	o := loadOptions{environ: os.Environ}
	for _, opt := range opts {
		opt(&o)
	}

	def := defaults()
	k := koanf.New(".")
	if err := k.Load(confmap.Provider(def, "."), nil); err != nil {
		return nil, fmt.Errorf("config: defaults: %w", err)
	}

	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("config: %w", err)
		}
		m, err := yaml.Parser().Unmarshal(raw)
		if err != nil {
			return nil, fmt.Errorf("config: parse %s: %w", path, err)
		}
		dropNulls(m)
		if err := k.Load(confmap.Provider(m, ""), nil); err != nil {
			return nil, fmt.Errorf("config: load %s: %w", path, err)
		}
	}

	var unknown []string
	err := k.Load(env.Provider(".", env.Opt{
		Prefix:      envPrefix,
		EnvironFunc: o.environ,
		TransformFunc: func(name, v string) (string, any) {
			key := strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(name, envPrefix), "__", "."))
			d, ok := def[key]
			if !ok {
				// A nested name can only be meant for us, so it is a typo. Flat
				// ones such as AIIOT_TEST_REDIS_ADDR belong to other tools.
				if strings.Contains(key, ".") {
					unknown = append(unknown, name)
				}
				return "", nil
			}
			if v == "" { // compose files pass undefined variables as empty
				return "", nil
			}
			if _, isList := d.([]string); isList {
				return key, splitList(v)
			}
			return key, v
		},
	}), nil)
	if err != nil {
		return nil, fmt.Errorf("config: environment: %w", err)
	}
	if len(unknown) > 0 {
		return nil, fmt.Errorf("config: environment variables name no known setting: %s", strings.Join(unknown, ", "))
	}

	var c Config
	err = k.UnmarshalWithConf("", &c, koanf.UnmarshalConf{DecoderConfig: &mapstructure.DecoderConfig{
		TagName:          "yaml",
		WeaklyTypedInput: true,
		DecodeHook:       mapstructure.StringToTimeDurationHookFunc(),
		ErrorUnused:      true, // a misspelled key must not be ignored silently
	}})
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	if o.roles != nil {
		c.Roles = o.roles
	}
	c.normalize()
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("config: invalid:\n%w", err)
	}
	return &c, nil
}

// dropNulls removes keys without a value ("store:"), so they keep defaults.
func dropNulls(m map[string]any) {
	for k, v := range m {
		switch v := v.(type) {
		case nil:
			delete(m, k)
		case map[string]any:
			dropNulls(v)
		}
	}
}

func splitList(s string) []string {
	var out []string
	for p := range strings.SplitSeq(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
