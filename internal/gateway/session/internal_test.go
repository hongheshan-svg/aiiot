package session

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/device/devicetest"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/memory"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// Whatever a gateway sends, the list of its devices is read once in a while.
func TestRosterIsReadRarely(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		ctx := storetest.Tenant(t, s)
		p := s.Client(ctx).Product.Create().SetKey("p-" + uuid.NewString()).SetName("P").SetCategory("generic").
			SetProtocol("x").SetProvisioning(category.ProvisioningPreregistered).SaveX(ctx)
		reg := device.New(s, nil, devicetest.Options())
		add := func(key string, parent *uuid.UUID, address string) uuid.UUID {
			d, err := reg.Register(ctx, device.Registration{ProductID: p.ID, Key: key, ParentID: parent, Address: address})
			require.NoError(t, err)
			return d.ID
		}
		gw := add("gw", nil, "")
		first := add("m1", &gw, "1")
		clock := time.Now()
		c := newChildren(s, reg, gw, "conn", false)
		c.now = func() time.Time { return clock }
		find := func(address string) string {
			_, why, err := c.find(ctx, address, true)
			require.NoError(t, err)
			return why
		}
		require.Empty(t, find("1"))
		read := c.tried
		second := add("m2", &gw, "2")
		clock = clock.Add(rosterRetry - time.Second)
		for i := range 1000 {
			require.Equal(t, dropUnknown, find(fmt.Sprint("junk-", i)))
		}
		require.Equal(t, dropUnknown, find("2"))
		require.Equal(t, read, c.tried, "no other read")
		require.Len(t, c.list, 1, "junk takes no memory")
		clock = clock.Add(time.Second)
		require.Empty(t, find("2"))
		require.EqualValues(t, "active", s.Client(ctx).Device.GetX(ctx, second).Status)

		// A change is noticed when the list has aged.
		s.Client(ctx).Device.UpdateOneID(first).SetStatus("disabled").ExecX(ctx)
		require.Empty(t, find("1"))
		clock = clock.Add(rosterTTL)
		require.Equal(t, dropDisabled, find("1"))
	})
}

// Two sessions that both take themselves for the current one, which only a race
// can bring about: the row decides.
func TestOneClaimPerCommand(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		ctx := storetest.Tenant(t, s)
		c := s.Client(ctx)
		p := c.Product.Create().SetKey("p-" + uuid.NewString()).SetName("P").SetCategory("generic").SetProtocol("x").SaveX(ctx)
		d := c.Device.Create().SetProductID(p.ID).SetDeviceKey("k").SetConnectionID("conn").SaveX(ctx)
		var sessions []*session
		for range 2 {
			link, _ := memory.New(nil)
			conn := transport.NewConn("conn", link, transport.Handshake{}, transport.Options{
				MaxFrameBytes: 1, ControlQueue: 1, MediaQueue: 1, WriteTimeout: time.Second})
			t.Cleanup(func() { conn.Close(core.ReasonFinished); <-conn.Done() })
			sessions = append(sessions, &session{r: &Runtime{store: s}, ctx: ctx, conn: conn,
				peer: protocol.Peer{Device: core.DeviceRef{TenantID: d.TenantID, DeviceID: d.ID}}})
		}
		for range 20 {
			row := c.PendingCommand.Create().SetDeviceID(d.ID).SetService("s").SetExpiresAt(time.Now().Add(time.Hour)).SaveX(ctx)
			cmd, err := sessions[0].waitingCommand(row.ID)
			require.NoError(t, err)
			var claims atomic.Int32
			var wg sync.WaitGroup
			for i := range 8 {
				wg.Go(func() {
					ok, err := sessions[i%2].claimCommand(cmd)
					if err != nil {
						t.Error(err)
					}
					if ok {
						claims.Add(1)
					}
				})
			}
			wg.Wait()
			require.EqualValues(t, 1, claims.Load())
		}
	})
}

// A command without a reply is recorded with a code that says whether the
// device may have carried it out.
func TestCommandFailureCodes(t *testing.T) {
	for in, want := range map[downlink.Code]struct {
		code      string
		uncertain bool
	}{
		downlink.CodeUnsupported: {core.CodeUnsupported, false},
		downlink.CodeLost:        {core.CodeConnectionLost, true},
		downlink.CodeTimeout:     {core.CodeNoReply, true},
		downlink.CodeFailed:      {core.CodePlatformError, true},
	} {
		code, _ := commandFailure(in)
		require.Equal(t, want.code, code, in)
		require.Equal(t, want.uncertain, core.Uncertain(code), in)
	}
}
