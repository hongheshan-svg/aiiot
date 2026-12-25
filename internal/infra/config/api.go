package config

import "net/netip"

// API configures the REST API of the api role.
type API struct {
	// TrustedProxies are the addresses, or CIDR ranges, of reverse proxies
	// whose X-Forwarded-For header is believed. Limits per client address count
	// the proxy itself until it is listed.
	TrustedProxies []string `yaml:"trusted_proxies"`
}

// TrustedPrefixes parses TrustedProxies, skipping what Validate rejects.
func (a API) TrustedPrefixes() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range a.TrustedProxies {
		if p, ok := parsePrefix(s); ok {
			out = append(out, p)
		}
	}
	return out
}

func (a API) validate(fail func(format string, a ...any)) {
	for _, s := range a.TrustedProxies {
		if _, ok := parsePrefix(s); !ok {
			fail("api.trusted_proxies: %q is not an address or CIDR range", s)
		}
	}
}

// Sender selects the driver that delivers text messages or mail. Empty means
// none, and what needs it is unavailable.
type Sender struct {
	Driver string `yaml:"driver"`
}
