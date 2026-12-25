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
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/session"
	"github.com/hongheshan-svg/aiiot/internal/gateway/token"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/websocket"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/bus/natsbus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/tsdb/storetsdb"
	domain "github.com/hongheshan-svg/aiiot/internal/telemetry"
)

// The capability in the session runtime, with a device behind the connected one:
// each device's own product decides whether what it reports is recorded.
func TestWithSessionRuntime(t *testing.T) {
	for name, c := range map[string]struct{ box, meter bool }{
		"both": {true, true}, "only the meter": {false, true}, "only the gateway": {true, false},
	} {
		t.Run(name, func(t *testing.T) { inRuntime(t, c.box, c.meter) })
	}
}

func inRuntime(t *testing.T, boxRecords, meterRecords bool) {
	s := storetest.New(t)
	ctx := storetest.Tenant(t, s)
	c := s.Client(ctx)
	model := json.RawMessage(`{"properties":[{"id":"v","type":"float","access":"r"}]}`)
	product := func(records bool) *ent.Product {
		capabilities := []string{"seen"}
		if records {
			capabilities = append(capabilities, telemetry.Name)
		}
		return c.Product.Create().SetKey(uuid.NewString()).SetName("P").SetCategory("generic").SetProtocol(gatewaytest.Protocol).
			SetCapabilities(capabilities).SetThingModel(model).SaveX(ctx)
	}
	p := product(boxRecords)
	box := c.Device.Create().SetProductID(p.ID).SetDeviceKey("box").SetStatus("active").SaveX(ctx)
	meter := c.Device.Create().SetProductID(product(meterRecords).ID).SetDeviceKey("meter").SetStatus("active").
		SetParentID(box.ID).SetAddress("1").SaveX(ctx)

	b, err := bus.Open(t.Context(), config.Bus{Driver: config.BusEmbedded}, bus.Env{NodeID: "test", DataDir: t.TempDir()})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	signer, err := token.NewSigner(bytes.Repeat([]byte{7}, 32))
	require.NoError(t, err)
	record, err := telemetry.New(telemetry.Deps{Store: s, TSDB: storetsdb.New(s), Metrics: prometheus.NewRegistry(),
		Options: telemetry.Options{FlushInterval: time.Hour}})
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
	wait, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	client, _, err := gatewaytest.Dial(wait, srv.URL, tok)
	require.NoError(t, err)
	send := func(sub, v string) {
		require.NoError(t, client.Send(wait, core.PropertyReport{Sub: sub, Values: map[string]json.RawMessage{"v": json.RawMessage(v)}}))
	}
	send("", "1")
	send("1", "2")
	for range 2 {
		select {
		case <-seen:
		case <-wait.Done():
			t.Fatal("the reports did not arrive")
		}
	}
	require.NoError(t, client.WS.CloseNow())
	require.NoError(t, runtime.Drain(wait))

	// The end of the session has written what was waiting.
	for device, want := range map[uuid.UUID]struct {
		records bool
		value   string
	}{box.ID: {boxRecords, "1"}, meter.ID: {meterRecords, "2"}} {
		got, err := domain.Latest(ctx, s, device)
		require.NoError(t, err)
		if !want.records {
			require.Empty(t, got)
			continue
		}
		require.Len(t, got, 1)
		require.Equal(t, want.value, string(got[0].Value))
	}
}
