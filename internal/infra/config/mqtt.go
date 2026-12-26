package config

import (
	"net"
	"net/netip"
	"time"
)

// MQTT configures the embedded broker and the UDP socket for devices that use
// MQTT with UDP, see docs/protocol-xiaozhi-mqtt.md. It is off unless one of
// the listeners is set.
type MQTT struct {
	// Listen is the address of MQTT without TLS; empty turns it off. Control of
	// devices connected there is refused unless their product allows it.
	Listen string `yaml:"listen"`
	// PublicAddress is the host:port devices are told; empty derives it from
	// the check-in and the port of Listen.
	PublicAddress string `yaml:"public_address"`
	// TLS is the listener for MQTT over TLS.
	TLS MQTTTLS `yaml:"tls"`
	// UDP carries the audio.
	UDP MQTTUDP `yaml:"udp"`
	// CredentialTTL is how long the credential of a check-in is accepted when
	// the device connects, and longer as long as the device was seen within it:
	// the firmware fetches one only when it boots and reconnects with it.
	CredentialTTL time.Duration `yaml:"credential_ttl"`
	// ConnectionsPerSource limits the connections from one address, MaxOpening
	// those that have not yet proven who they are.
	ConnectionsPerSource int `yaml:"connections_per_source"`
	MaxOpening           int `yaml:"max_opening"`
	// TrustedProxies are the addresses, or CIDR ranges, of balancers that send
	// the PROXY protocol header. A connection from one must have it.
	TrustedProxies []string `yaml:"trusted_proxies"`
}

// MQTTTLS configures the TLS listener, which authenticates the server only.
type MQTTTLS struct {
	Listen        string `yaml:"listen"`
	PublicAddress string `yaml:"public_address"`
	CertFile      string `yaml:"cert_file"`
	KeyFile       string `yaml:"key_file"`
}

// MQTTUDP configures the UDP socket of this node.
type MQTTUDP struct {
	Listen string `yaml:"listen"`
	// PublicAddress is the host:port at which devices reach this node, not a
	// balancer. Empty: node.advertise_host, or else the address the device's
	// MQTT connection reached, with the port of Listen.
	PublicAddress string `yaml:"public_address"`
}

// Enabled reports whether any listener is on.
func (m MQTT) Enabled() bool { return m.Listen != "" || m.TLS.Listen != "" }

// TrustedPrefixes parses TrustedProxies, skipping what Validate rejects.
func (m MQTT) TrustedPrefixes() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range m.TrustedProxies {
		if p, ok := parsePrefix(s); ok {
			out = append(out, p)
		}
	}
	return out
}

func (m MQTT) validate(fail func(format string, a ...any)) {
	for _, l := range []struct{ key, v string }{{"mqtt.listen", m.Listen}, {"mqtt.tls.listen", m.TLS.Listen}} {
		if _, _, err := net.SplitHostPort(l.v); l.v != "" && err != nil {
			fail("%s: %q is not host:port (empty turns the listener off)", l.key, l.v)
		}
	}
	for _, a := range []struct{ key, v string }{
		{"mqtt.public_address", m.PublicAddress}, {"mqtt.tls.public_address", m.TLS.PublicAddress},
		{"mqtt.udp.public_address", m.UDP.PublicAddress},
	} {
		if a.v == "" {
			continue
		}
		if host, port, err := net.SplitHostPort(a.v); err != nil || host == "" || port == "" {
			fail("%s: %q is not host:port", a.key, a.v)
		}
	}
	switch {
	case m.TLS.Listen != "" && (m.TLS.CertFile == "" || m.TLS.KeyFile == ""):
		fail("mqtt.tls.cert_file, mqtt.tls.key_file: both are required with mqtt.tls.listen")
	case m.TLS.Listen == "" && (m.TLS.CertFile != "" || m.TLS.KeyFile != ""):
		fail("mqtt.tls.listen: required with mqtt.tls.cert_file and mqtt.tls.key_file")
	case sameListener(m.Listen, m.TLS.Listen):
		fail("mqtt.tls.listen: %q collides with mqtt.listen; use another port", m.TLS.Listen)
	}
	if !m.Enabled() {
		return
	}
	if _, _, err := net.SplitHostPort(m.UDP.Listen); err != nil {
		fail("mqtt.udp.listen: %q is not host:port", m.UDP.Listen)
	}
	if m.CredentialTTL < time.Hour { // a bare number would be nanoseconds
		fail("mqtt.credential_ttl: %s is less than 1h", m.CredentialTTL)
	}
	if m.ConnectionsPerSource < 1 {
		fail("mqtt.connections_per_source: %d is less than 1", m.ConnectionsPerSource)
	}
	if m.MaxOpening < 1 {
		fail("mqtt.max_opening: %d is less than 1", m.MaxOpening)
	}
	for _, s := range m.TrustedProxies {
		if _, ok := parsePrefix(s); !ok {
			fail("mqtt.trusted_proxies: %q is not an address or CIDR range", s)
		}
	}
}
