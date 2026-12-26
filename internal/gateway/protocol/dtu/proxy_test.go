package dtu_test

import (
	"bufio"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

// Behind a balancer that sends the PROXY protocol header, limits go by the
// address of the DTU, not the balancer's.
func TestBehindABalancer(t *testing.T) {
	o := defaults()
	o.dtu.ConnectionsPerSource = 1
	o.dtu.TrustedProxies = []string{"127.0.0.0/8"}
	cert, key, err := gatewaytest.Certificate(t.TempDir())
	require.NoError(t, err)
	o.dtu.TLS.Listen, o.dtu.TLS.CertFile, o.dtu.TLS.KeyFile = "127.0.0.1:0", cert, key
	w := newWorld(t, storetest.New(t), o)
	gw := w.register(w.gateway, "SN1", nil, "")

	dial := func(address, header string) net.Conn {
		c, err := net.Dial("tcp", address)
		require.NoError(t, err)
		t.Cleanup(func() { _ = c.Close() })
		require.NoError(t, c.SetDeadline(time.Now().Add(wait)))
		_, err = c.Write([]byte(header))
		require.NoError(t, err)
		return c
	}
	open := func(c net.Conn) sim.DTUAnswer {
		_, err := c.Write(sim.Opening(w.gateway.Key, "SN1", w.key(w.gateway, "SN1"), time.Now(), nonce()))
		require.NoError(t, err)
		line, err := bufio.NewReader(c).ReadBytes('\n')
		require.NoError(t, err)
		var a sim.DTUAnswer
		require.NoError(t, json.Unmarshal(line, &a))
		return a
	}
	closed := func(c net.Conn) {
		_, err := c.Read(make([]byte, 1))
		require.ErrorIs(t, err, io.EOF)
	}

	// Two addresses behind the one balancer each get their own allowance.
	dial(w.address, "PROXY TCP4 203.0.113.7 10.0.0.1 40000 9500\r\n")
	second := dial(w.address, "PROXY TCP4 203.0.113.8 10.0.0.1 40000 9500\r\n")
	require.Empty(t, open(second).Error)
	w.eventually("the DTU is online", func() bool { return w.get(gw.ID).Online })
	closed(dial(w.address, "PROXY TCP4 203.0.113.7 10.0.0.1 40001 9500\r\n"))

	// From a trusted address the header is owed.
	silent := dial(w.address, "{\"not\":\"a header\"}\n")
	_, err = silent.Read(make([]byte, 1))
	require.Error(t, err)

	// With TLS the header comes before the handshake.
	raw := dial(w.secure, "PROXY TCP4 203.0.113.9 10.0.0.1 40000 9501\r\n")
	config, err := sim.TLSConfig(cert)
	require.NoError(t, err)
	config.ServerName = "127.0.0.1"
	require.Empty(t, open(tls.Client(raw, config)).Error)
}
