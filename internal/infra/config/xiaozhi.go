package config

import (
	"net/netip"
	"slices"
	"time"
)

// Xiaozhi configures the protocol adapter of xiaozhi devices.
type Xiaozhi struct {
	// DefaultProduct is the key of the product that receives check-ins on the
	// address without a product key, unless the host names a tenant; empty
	// refuses them.
	DefaultProduct string `yaml:"default_product"`
	// TokenTTL is how long a device token is valid. The firmware fetches one
	// only when it boots.
	TokenTTL time.Duration `yaml:"token_ttl"`
	// ProtocolVersion is the binary framing devices are told to use: 1, 2 or 3.
	ProtocolVersion int `yaml:"protocol_version"`
	// SampleRate and FrameDuration describe the audio sent to devices.
	SampleRate    int           `yaml:"sample_rate"`
	FrameDuration time.Duration `yaml:"frame_duration"`
	// ActivationCodeTTL is how long an activation code can be confirmed.
	ActivationCodeTTL time.Duration `yaml:"activation_code_ttl"`
	// TrustedProxies are the addresses, or CIDR ranges, of reverse proxies
	// whose forwarding headers are believed.
	TrustedProxies []string `yaml:"trusted_proxies"`
	// Limits for one source address on the unauthenticated endpoints.
	RequestsPerMinute        int `yaml:"requests_per_minute"`
	RegistrationsPerHour     int `yaml:"registrations_per_hour"`
	ActivationFailuresPer10m int `yaml:"activation_failures_per_10m"`
}

// TrustedPrefixes parses TrustedProxies, skipping what Validate rejects.
func (x Xiaozhi) TrustedPrefixes() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range x.TrustedProxies {
		if p, ok := parsePrefix(s); ok {
			out = append(out, p)
		}
	}
	return out
}

func parsePrefix(s string) (netip.Prefix, bool) {
	if p, err := netip.ParsePrefix(s); err == nil {
		return p.Masked(), true
	}
	a, err := netip.ParseAddr(s)
	if err != nil || a.Zone() != "" {
		return netip.Prefix{}, false
	}
	a = a.Unmap()
	return netip.PrefixFrom(a, a.BitLen()), true
}

func (x Xiaozhi) validate(fail func(format string, a ...any)) {
	if x.TokenTTL < time.Hour {
		fail("xiaozhi.token_ttl: %s is less than 1h", x.TokenTTL)
	}
	if x.ProtocolVersion < 1 || x.ProtocolVersion > 3 {
		fail("xiaozhi.protocol_version: %d is not one of 1, 2, 3", x.ProtocolVersion)
	}
	if !slices.Contains([]int{8000, 12000, 16000, 24000, 48000}, x.SampleRate) {
		fail("xiaozhi.sample_rate: %d is not an Opus sample rate (8000, 12000, 16000, 24000, 48000)", x.SampleRate)
	}
	if !slices.Contains([]time.Duration{20 * time.Millisecond, 40 * time.Millisecond, 60 * time.Millisecond}, x.FrameDuration) {
		fail("xiaozhi.frame_duration: %s is not one of 20ms, 40ms, 60ms", x.FrameDuration)
	}
	if x.ActivationCodeTTL < time.Minute {
		fail("xiaozhi.activation_code_ttl: %s is less than 1m", x.ActivationCodeTTL)
	}
	for _, s := range x.TrustedProxies {
		if _, ok := parsePrefix(s); !ok {
			fail("xiaozhi.trusted_proxies: %q is not an address or CIDR range", s)
		}
	}
	for _, n := range []struct {
		key string
		v   int
	}{
		{"requests_per_minute", x.RequestsPerMinute}, {"registrations_per_hour", x.RegistrationsPerHour},
		{"activation_failures_per_10m", x.ActivationFailuresPer10m},
	} {
		if n.v < 1 {
			fail("xiaozhi.%s: %d is less than 1", n.key, n.v)
		}
	}
}
