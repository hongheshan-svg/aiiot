package telemetry_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability"
	"github.com/hongheshan-svg/aiiot/internal/capability/telemetry"
	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/device/devicetest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/session"
	"github.com/hongheshan-svg/aiiot/internal/gateway/token"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/websocket"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb/storetsdb"
	domain "github.com/hongheshan-svg/aiiot/internal/telemetry"
)

// A gateway whose session has not yet learnt that a device has left it reports
// for it in vain: no latest value, no alarm, no sample.
func TestMovedChildIsNotRecordedForItsOldGateway(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		ctx := storetest.Tenant(t, s)
		c := s.Client(ctx)
		p := c.Product.Create().SetKey(uuid.NewString()).SetName("P").SetCategory("generic").SetProtocol(gatewaytest.Protocol).
			SetProvisioning(category.ProvisioningPreregistered).SetCapabilities([]string{"seen", telemetry.Name}).
			SetThingModel(json.RawMessage(`{"properties":[{"id":"v","type":"float","access":"r"}]}`)).SaveX(ctx)
		add := func(key string) *ent.Device {
			return c.Device.Create().SetProductID(p.ID).SetDeviceKey(key).SetStatus("active").SaveX(ctx)
		}
		box, other := add("box"), add("other")
		meter := c.Device.Create().SetProductID(p.ID).SetDeviceKey("meter").SetStatus("active").
			SetParentID(box.ID).SetAddress("1").SaveX(ctx)
		c.AlarmRule.Create().SetProductID(p.ID).SetProperty("v").SetComparison("gt").SetThreshold(500).
			SetClearThreshold(500).SetSeverity("critical").SaveX(ctx)

		b, err := bus.Open(t.Context(), config.Bus{Driver: config.BusEmbedded}, bus.Env{NodeID: "test", DataDir: t.TempDir()})
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, b.Close()) })
		signer, err := token.NewSigner(bytes.Repeat([]byte{7}, 32))
		require.NoError(t, err)
		record, err := telemetry.New(telemetry.Deps{Store: s, TSDB: storetsdb.New(s), Metrics: prometheus.NewRegistry(),
			Options: telemetry.Options{FlushInterval: time.Millisecond}})
		require.NoError(t, err)
		log := slog.New(slog.DiscardHandler)
		seen := make(chan struct{}, 2)
		watcher := &gatewaytest.Capability{Called: "seen", SubDevices: true,
			OnHandle: func(context.Context, capability.Session, core.Message) { seen <- struct{}{} }}
		runtime, err := session.New(session.Deps{Store: s, Bus: b, Metrics: prometheus.NewRegistry(), Log: log,
			Capabilities: []capability.Capability{record, watcher},
			Limits: session.Limits{MaxConnections: 10, HandshakeTimeout: 10 * time.Second, IdleTimeout: time.Minute,
				PresenceInterval: time.Minute, MaxFrameBytes: 64 << 10, ControlQueue: 16, MediaQueue: 16, WriteTimeout: 10 * time.Second}})
		require.NoError(t, err)
		adapter := &gatewaytest.Adapter{Store: s, Tokens: signer}
		router := chi.NewRouter()
		acceptor := runtime.Acceptor(adapter)
		adapter.Mount(router, protocol.Endpoints{Acceptor: acceptor,
			WebSocket: websocket.Handler(acceptor, websocket.Options{MaxFrameBytes: 64 << 10, PingInterval: time.Minute, Log: log})})
		srv := httptest.NewServer(router)
		defer srv.Close()

		tok, err := signer.Issue(gatewaytest.Protocol, core.DeviceRef{TenantID: box.TenantID, ProductID: p.ID, DeviceID: box.ID,
			Epoch: core.Epoch(box.CredentialEpoch)}, time.Minute)
		require.NoError(t, err)
		wait, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		client, _, err := gatewaytest.Dial(wait, srv.URL, tok)
		require.NoError(t, err)
		send := func(sub, v string) {
			require.NoError(t, client.Send(wait, core.PropertyReport{Sub: sub, Values: map[string]json.RawMessage{"v": json.RawMessage(v)}}))
			select {
			case <-seen:
			case <-wait.Done():
				t.Fatal("the report did not arrive")
			}
		}
		send("1", "2")
		require.Eventually(t, func() bool {
			latest, err := domain.Latest(ctx, s, meter.ID)
			return err == nil && len(latest) == 1 && c.TelemetrySample.Query().CountX(ctx) == 1
		}, 10*time.Second, 10*time.Millisecond)

		_, err = device.New(s, nil, devicetest.Options()).Move(ctx, meter.ID, &other.ID, "1", true)
		require.NoError(t, err)
		send("1", "999")
		require.NoError(t, client.WS.CloseNow())
		require.NoError(t, runtime.Drain(wait)) // writes what waits

		latest, err := domain.Latest(ctx, s, meter.ID)
		require.NoError(t, err)
		for _, v := range latest {
			require.NotEqual(t, "999", string(v.Value))
		}
		require.Zero(t, c.Alarm.Query().CountX(ctx), "an alarm")
		require.Equal(t, 1, c.TelemetrySample.Query().CountX(ctx), "a sample")
	})
}
