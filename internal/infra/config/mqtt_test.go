package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMQTTListeners(t *testing.T) {
	c, err := load(t, "")
	require.NoError(t, err)
	require.False(t, c.MQTT.Enabled())
	c, err = load(t, "", "AIIOT_MQTT__TLS__LISTEN=:8883", "AIIOT_MQTT__TLS__CERT_FILE=c.pem", "AIIOT_MQTT__TLS__KEY_FILE=k.pem")
	require.NoError(t, err)
	require.True(t, c.MQTT.Enabled())
	require.Equal(t, ":8884", c.MQTT.UDP.Listen)
	for yaml, field := range map[string]string{
		"tls: { listen: ':8883' }":                    "mqtt.tls",
		"listen: nope":                                "mqtt.listen",
		"listen: ':8080'":                             "mqtt.listen",
		"listen: ':1883', credential_ttl: 60":         "mqtt.credential_ttl",
		"listen: ':1883', max_opening: 0":             "mqtt.max_opening",
		"listen: ':1883', trusted_proxies: [x]":       "mqtt.trusted_proxies",
		"listen: ':1883', udp: { public_address: x }": "mqtt.udp.public_address",
	} {
		_, err := load(t, "mqtt: { "+yaml+" }")
		require.ErrorContains(t, err, field, yaml)
	}
}
