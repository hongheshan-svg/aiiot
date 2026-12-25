package dtu_test

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol/dtu"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

// Over TLS a gateway is written to without its product opting in; over the plain
// listener beside it, it is not.
func TestWritesOverTLS(t *testing.T) {
	certFile, keyFile, err := gatewaytest.Certificate(t.TempDir())
	require.NoError(t, err)
	o := defaults()
	o.dtu.TLS = config.DTUTLS{Listen: "127.0.0.1:0", CertFile: certFile, KeyFile: keyFile}
	w := newWorld(t, storetest.New(t), o)
	w.gateway = w.gateway.Update().SetAllowPlaintextControl(false).SaveX(w.ctx)
	gw := w.register(w.gateway, "SN-1", nil, "")
	meter := w.register(w.meters, "M1", gw, "1")
	m := sim.DefaultMeter(1, 1)
	m.SetHolding(10, 500)
	set := core.PropertySet{Values: map[string]json.RawMessage{"setpoint": []byte("23.5")}}

	plain := w.dtu("SN-1", m)
	w.eventually("polled", func() bool { _, _, ok := w.report(0, "1", "setpoint"); return ok })
	require.False(t, w.get(gw.ID).LinkEncrypted)
	reply, err := w.client.SetProperties(w.ctx, meter.ID, set)
	require.NoError(t, err)
	require.NotNil(t, reply.Error)
	require.Equal(t, core.CodeLinkNotEncrypted, reply.Error.Code)
	require.Equal(t, uint16(500), m.Holding(10))
	plain.Drop()
	w.eventually("offline", func() bool { return !w.get(gw.ID).Online })

	trust, err := sim.TLSConfig(certFile)
	require.NoError(t, err)
	secure := w.run(sim.DTUConfig{Address: w.secure, Product: w.gateway.Key, Serial: "SN-1",
		Key: w.key(w.gateway, "SN-1"), Meters: []*sim.Meter{m}, TLS: trust, Retry: 100 * time.Millisecond})
	w.eventually("online", func() bool { d := w.get(gw.ID); return d.Online && d.LinkEncrypted })
	w.eventually("the meter too", func() bool { d := w.get(meter.ID); return d.Online && d.LinkEncrypted })
	reply, err = w.client.SetProperties(w.ctx, meter.ID, set)
	require.NoError(t, err)
	require.Nil(t, reply.Error)
	require.JSONEq(t, `{"values":{"setpoint":23.5}}`, string(reply.Result))
	require.Equal(t, uint16(235), m.Holding(10))
	require.Equal(t, 1, secure.Sessions())

	// The TLS listener takes nothing else.
	before := w.counter("aiiot_dtu_connections_refused_total")
	w.run(sim.DTUConfig{Address: w.secure, Product: w.gateway.Key, Serial: "SN-1", Key: w.key(w.gateway, "SN-1"),
		Retry: time.Hour})
	w.eventually("refused", func() bool { return w.counter("aiiot_dtu_connections_refused_total") > before })
	require.True(t, w.get(gw.ID).LinkEncrypted)
}

func TestTLSCertificateIsReadAtStart(t *testing.T) {
	cfg := &config.Config{DTU: defaults().dtu}
	cfg.DTU.TLS = config.DTUTLS{Listen: "127.0.0.1:0", CertFile: filepath.Join(t.TempDir(), "none"), KeyFile: "none"}
	cfg.Security.MasterKey = config.Secret("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	a, err := dtu.New(protocol.Env{Infra: &infra.Infra{Config: cfg}})
	require.NoError(t, err)
	require.ErrorContains(t, a.(protocol.Runner).Start(t.Context()), "dtu.tls.cert_file")
}
