package gateway

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/app"
	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/core/plugin"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/token"
	"github.com/hongheshan-svg/aiiot/internal/httpserver"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// The role as aiiotd runs it: behind the real HTTP server and its middleware.
func TestRole(t *testing.T) {
	cfg, err := config.Load("", config.WithEnviron([]string{
		"AIIOT_DATA_DIR=" + t.TempDir(), "AIIOT_HTTP__LISTEN=127.0.0.1:0",
	}))
	require.NoError(t, err)
	require.NoError(t, cfg.Prepare())
	inf := &infra.Infra{
		Config: cfg, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Store: storetest.New(t), Bus: infratest.NewBus(), KV: infratest.NewKV(), Blob: infratest.NewBlob(""),
	}
	srv, err := httpserver.New(inf)
	require.NoError(t, err)
	host := app.Host{Infra: inf, Router: srv.Router(), API: srv.API(), Metrics: httpserver.NewMetrics()}

	adapters := plugin.NewRegistry[protocol.Env, protocol.Adapter]("protocol")
	adapters.Register(gatewaytest.Protocol, gatewaytest.New)
	capabilities := plugin.NewRegistry[capability.Env, capability.Capability]("capability")
	capabilities.Register("echo", func(capability.Env) (capability.Capability, error) {
		return &gatewaytest.Capability{Called: "echo", OnHandle: func(_ context.Context, s capability.Session, m core.Message) {
			_ = s.Send(m)
		}}, nil
	})
	r, err := build(host, adapters, capabilities)
	require.NoError(t, err)
	require.NoError(t, r.Start(t.Context()))
	require.NoError(t, srv.Start(t.Context()))

	ctx := storetest.Tenant(t, inf.Store)
	p := inf.Store.Client(ctx).Product.Create().SetKey("toy").SetName("Toy").SetCategory("generic").
		SetProtocol(gatewaytest.Protocol).SetCapabilities([]string{"echo"}).SaveX(ctx)
	d := inf.Store.Client(ctx).Device.Create().SetProductID(p.ID).SetDeviceKey("k").SetStatus("active").SaveX(ctx)
	secret, err := cfg.Security.JWTSecretBytes()
	require.NoError(t, err)
	tok := issue(t, secret, core.DeviceRef{TenantID: d.TenantID, ProductID: p.ID, DeviceID: d.ID, Epoch: core.Epoch(d.CredentialEpoch)})

	c, _, err := gatewaytest.Dial(ctx, "http://"+srv.Addr().String(), tok)
	require.NoError(t, err)
	require.NoError(t, c.Send(ctx, core.WakeWord{Text: "hi"}))
	m, err := c.Recv(ctx)
	require.NoError(t, err)
	require.Equal(t, core.WakeWord{Text: "hi"}, m)

	// The order of a shutdown: first the listener, then the role.
	stop, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	require.NoError(t, srv.Stop(stop))
	go func() { // the device answers the close
		for err == nil {
			_, err = c.Recv(ctx)
		}
	}()
	require.NoError(t, r.Stop(stop))
	require.False(t, inf.Store.Client(ctx).Device.GetX(ctx, d.ID).Online)
}

func issue(t *testing.T, secret []byte, d core.DeviceRef) string {
	t.Helper()
	s, err := token.NewSigner(secret)
	require.NoError(t, err)
	tok, err := s.Issue(gatewaytest.Protocol, d, time.Minute)
	require.NoError(t, err)
	return tok
}

func TestRoleWithoutAdapters(t *testing.T) {
	inf := &infra.Infra{Log: slog.New(slog.DiscardHandler)}
	r, err := New(app.Host{Infra: inf})
	require.NoError(t, err)
	require.NoError(t, r.Start(t.Context()))
	require.NoError(t, r.Stop(t.Context()))
}

func TestRoleNeedsSecret(t *testing.T) {
	adapters := plugin.NewRegistry[protocol.Env, protocol.Adapter]("protocol")
	adapters.Register(gatewaytest.Protocol, gatewaytest.New)
	inf := &infra.Infra{Log: slog.New(slog.DiscardHandler), Config: &config.Config{}}
	_, err := build(app.Host{Infra: inf}, adapters, nil)
	require.True(t, err != nil && strings.Contains(err.Error(), "jwt_secret"), "%v", err)
}
