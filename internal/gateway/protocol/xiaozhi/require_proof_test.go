package xiaozhi_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

func TestProductThatRequiresProof(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		srv := newServer(t, s, options{env: impatient})
		s.Client(srv.ctx).Product.UpdateOne(srv.product).SetRequireProof(true).ExecX(srv.ctx)
		id := identity(t, 1)

		// Without a serial number there is nothing to do: no code, no token.
		refused(t, srv.simulator(simOptions{identity: id}))

		// With a serial number but no key, or a wrong one: a challenge, never a code.
		for _, key := range [][]byte{nil, srv.serialKey("SN-9999")} {
			thief := id
			thief.SerialNumber, thief.HMACKey = "SN-0001", key
			d := srv.simulator(simOptions{identity: thief, on: func(e sim.Event) {
				_, shown := shownCode(e)
				require.False(t, shown)
			}})
			_, err := d.Boot(ctxFor(t))
			require.ErrorIs(t, err, sim.ErrActivationTimeout)
			require.EqualValues(t, "inactive", srv.device(id.MAC).Status)
			require.Empty(t, srv.device(id.MAC).SerialNumber)
		}

		genuine := id
		genuine.ClientID = uuid.NewString()
		genuine.SerialNumber, genuine.HMACKey = "SN-0001", srv.serialKey("SN-0001")
		var codes int
		d := srv.simulator(simOptions{identity: genuine, on: func(e sim.Event) {
			code, shown := shownCode(e)
			if !shown {
				return
			}
			codes++
			require.Equal(t, "SN-0001", srv.device(id.MAC).SerialNumber, "proven before the code")
			// Somebody else checking in does not withdraw it.
			_, res := srv.post(request{headers: map[string]string{"Device-Id": id.MAC, "Client-Id": uuid.NewString()}})
			require.NotContains(t, res, "activation")
			_, err := srv.devices.Confirm(srv.ctx, code, nil)
			require.NoError(t, err)
		}})
		r := d.boot(ctxFor(t))
		require.Equal(t, 1, codes)
		require.NotEmpty(t, r.WebSocket.String("token"))
		conn, err := d.Connect(ctxFor(t))
		require.NoError(t, err)
		require.NoError(t, conn.Close())
	})
}

// A check-in for an activated device with another client id learns nothing
// about the real one.
func TestForeignCheckInEchoesTheReportedVersion(t *testing.T) {
	srv := newServer(t, storetest.New(t), options{})
	srv.confirmed()
	recorded := srv.device("02:00:00:00:00:01").FirmwareVersion
	require.Equal(t, "2.6.1", recorded)
	for _, c := range []struct{ agent, want string }{{"test-board/0.0.1", "0.0.1"}, {"test-board", ""}} {
		status, res := srv.post(request{headers: map[string]string{"Client-Id": uuid.NewString(), "User-Agent": c.agent}})
		require.Equal(t, http.StatusOK, status)
		require.Equal(t, c.want, section(res, "firmware")["version"])
	}
	require.Equal(t, recorded, srv.device("02:00:00:00:00:01").FirmwareVersion)
}
