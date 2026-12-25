package xiaozhi_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

func (s *server) preregister(proof bool) {
	s.store.Client(s.ctx).Product.UpdateOneID(s.product.ID).SetProvisioning(category.ProvisioningPreregistered).
		SetRequireProof(proof).ExecX(s.ctx)
}

func (s *server) register(mac, serial string) {
	s.t.Helper()
	_, err := s.devices.Register(s.ctx, device.Registration{ProductID: s.product.ID, Key: mac, SerialNumber: serial})
	require.NoError(s.t, err)
}

func TestPreregisteredCheckIn(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		srv := newServer(t, s, options{env: impatient})
		srv.preregister(false)
		id := identity(t, 1)

		status, res := srv.post(request{headers: map[string]string{"Device-Id": id.MAC}})
		require.Equal(t, http.StatusForbidden, status)
		require.NotContains(t, res, "websocket")
		require.Zero(t, s.Client(srv.ctx).Device.Query().CountX(srv.ctx))

		srv.register(id.MAC, "")
		d := srv.simulator(simOptions{identity: id, on: func(e sim.Event) {
			_, shown := shownCode(e)
			require.False(t, shown, "no activation code")
		}})
		require.NotEmpty(t, d.boot(ctxFor(t)).WebSocket.String("token"), "at the first check-in")
		row := srv.device(id.MAC)
		require.EqualValues(t, "active", row.Status)
		require.NotNil(t, row.ActivatedAt)
		require.Equal(t, id.ClientID, row.ClientID)
		require.NotEmpty(t, row.FirmwareVersion, "the report is recorded")
		conn, err := d.Connect(ctxFor(t))
		require.NoError(t, err)
		require.NoError(t, conn.Close())

		// From then on it is a device like any other.
		status, res = srv.post(request{headers: map[string]string{"Device-Id": id.MAC, "Client-Id": uuid.NewString()}})
		require.Equal(t, http.StatusOK, status)
		require.Empty(t, section(res, "websocket")["token"])

		// One behind a gateway does not come by itself.
		child := identity(t, 2)
		_, err = srv.devices.Register(srv.ctx, device.Registration{ProductID: srv.product.ID, Key: child.MAC,
			ParentID: &row.ID, Address: "1"})
		require.NoError(t, err)
		status, _ = srv.post(request{headers: map[string]string{"Device-Id": child.MAC}})
		require.Equal(t, http.StatusForbidden, status)
		require.EqualValues(t, "inactive", srv.device(child.MAC).Status)
	})
}

func TestPreregisteredCheckInWithProof(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		srv := newServer(t, s, options{env: impatient})
		srv.preregister(true)
		id := identity(t, 1)
		srv.register(id.MAC, "SN-0001")

		// No serial number, no key, a wrong key, or the valid key of another
		// serial number than the operator has entered.
		refused(t, srv.simulator(simOptions{identity: id}))
		for _, c := range []struct {
			serial string
			key    []byte
		}{{"SN-0001", nil}, {"SN-0001", srv.serialKey("SN-9999")}} {
			thief := id
			thief.SerialNumber, thief.HMACKey = c.serial, c.key
			_, err := srv.simulator(simOptions{identity: thief}).Boot(ctxFor(t))
			require.ErrorIs(t, err, sim.ErrActivationTimeout)
			require.EqualValues(t, "inactive", srv.device(id.MAC).Status)
		}
		other := id
		other.SerialNumber, other.HMACKey = "SN-0002", srv.serialKey("SN-0002")
		refused(t, srv.simulator(simOptions{identity: other}))
		require.EqualValues(t, "inactive", srv.device(id.MAC).Status)

		genuine := id
		genuine.ClientID = uuid.NewString()
		genuine.SerialNumber, genuine.HMACKey = "SN-0001", srv.serialKey("SN-0001")
		d := srv.simulator(simOptions{identity: genuine, on: func(e sim.Event) {
			_, shown := shownCode(e)
			require.False(t, shown, "no activation code")
		}})
		require.NotEmpty(t, d.boot(ctxFor(t)).WebSocket.String("token"))
		row := srv.device(id.MAC)
		require.EqualValues(t, "active", row.Status)
		require.Equal(t, []string{genuine.ClientID, "SN-0001"}, []string{row.ClientID, row.SerialNumber})
		require.Zero(t, s.Client(srv.ctx).ActivationCode.Query().CountX(srv.ctx))
	})
}
