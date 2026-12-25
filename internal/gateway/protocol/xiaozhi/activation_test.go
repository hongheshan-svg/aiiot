package xiaozhi_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/activationcode"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

func (s *server) serialKey(serial string) []byte {
	s.t.Helper()
	key, err := device.SerialKey(s.master, s.product.Key, serial)
	require.NoError(s.t, err)
	return key
}

// refused checks that the device gets no token, no code and cannot connect.
func refused(t *testing.T, d *simulator) *sim.OTAResponse {
	t.Helper()
	r, err := d.CheckIn(ctxFor(t))
	require.NoError(t, err)
	require.Empty(t, r.WebSocket.String("token"))
	require.NotEmpty(t, r.WebSocket.String("url"))
	require.False(t, r.ActivationPending())
	_, err = d.Connect(ctxFor(t))
	require.ErrorContains(t, err, "status 401")
	return r
}

// With a serial number and key the device proves who it is, which also lets it
// back in after its storage was erased.
func TestActivationWithProof(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		srv := newServer(t, s, options{env: impatient})
		id := identity(t, 1)
		id.SerialNumber, id.HMACKey = "SN-0001", srv.serialKey("SN-0001")

		// Confirmed after the device has answered the challenge, as a person is
		// always later than the firmware's first poll.
		var code string
		d := srv.simulator(simOptions{identity: id, on: func(e sim.Event) {
			if c, ok := shownCode(e); ok {
				code = c
			}
			if e.Type == "activation" && e.Dir == sim.DirRecv && e.Detail["status"] == http.StatusAccepted && code != "" {
				_, err := srv.devices.Confirm(srv.ctx, code, nil)
				require.NoError(t, err)
				code = ""
			}
		}})
		old := d.boot(ctxFor(t))
		require.NotEmpty(t, old.WebSocket.String("token"))
		row := srv.device(id.MAC)
		require.Equal(t, "SN-0001", row.SerialNumber)

		// Erased: a new client id. Without the key there is no way back.
		erased := id
		erased.ClientID = uuid.NewString()
		for _, key := range [][]byte{nil, srv.serialKey("SN-0002")} {
			erased.HMACKey = key
			thief := srv.simulator(simOptions{identity: erased})
			_, err := thief.Boot(ctxFor(t))
			require.ErrorIs(t, err, sim.ErrActivationTimeout)
			require.Equal(t, id.ClientID, srv.device(id.MAC).ClientID)
		}
		// Nor with another serial number and its own, valid key.
		erased.SerialNumber, erased.HMACKey = "SN-0002", srv.serialKey("SN-0002")
		refused(t, srv.simulator(simOptions{identity: erased}))
		// Nor without a serial number at all.
		erased.SerialNumber, erased.HMACKey = "", nil
		refused(t, srv.simulator(simOptions{identity: erased}))

		erased.SerialNumber, erased.HMACKey = id.SerialNumber, id.HMACKey
		back := srv.simulator(simOptions{identity: erased, on: func(e sim.Event) {
			_, shown := shownCode(e)
			require.False(t, shown, "a bound device gets no new code")
		}})
		r := back.boot(ctxFor(t))
		require.NotEmpty(t, r.WebSocket.String("token"))
		now := srv.device(id.MAC)
		require.Equal(t, erased.ClientID, now.ClientID)
		require.Equal(t, row.CredentialEpoch+1, now.CredentialEpoch)
		conn, err := back.Connect(ctxFor(t))
		require.NoError(t, err)
		require.NoError(t, conn.Close())

		// The token of the erased installation is revoked.
		_, err = d.Connect(ctxFor(t))
		require.ErrorContains(t, err, "status 401")
	})
}

func TestWrongProofWithdrawsTheCode(t *testing.T) {
	srv := newServer(t, storetest.New(t), options{env: impatient})
	id := identity(t, 1)
	id.SerialNumber, id.HMACKey = "SN-0001", srv.serialKey("SN-9999")
	var codes []string
	var refusals int
	d := srv.simulator(simOptions{identity: id, on: func(e sim.Event) {
		if c, ok := shownCode(e); ok {
			codes = append(codes, c)
		}
		if e.Type == "activation" && e.Dir == sim.DirRecv && e.Detail["status"] == http.StatusForbidden {
			refusals++
			_, err := srv.devices.Confirm(srv.ctx, codes[len(codes)-1], nil)
			require.ErrorIs(t, err, device.ErrCodeNotFound)
		}
	}})
	_, err := d.Boot(ctxFor(t))
	require.ErrorIs(t, err, sim.ErrActivationTimeout)
	require.Positive(t, refusals)
	row := srv.device(id.MAC)
	require.EqualValues(t, "inactive", row.Status)
	require.Empty(t, row.SerialNumber)
}

func proofBody(key []byte, serial, challenge string) string {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(challenge))
	b, _ := json.Marshal(map[string]string{"algorithm": "hmac-sha256", "serial_number": serial,
		"challenge": challenge, "hmac": hex.EncodeToString(h.Sum(nil))})
	return string(b)
}

func TestActivateEndpoint(t *testing.T) {
	srv := newServer(t, storetest.New(t), options{env: []string{"AIIOT_XIAOZHI__ACTIVATION_FAILURES_PER_10M=100"}})
	path := "/d/" + srv.product.Key + "/xiaozhi/ota/activate"
	activate := func(body string, headers map[string]string) int {
		status, _ := srv.post(request{path: path, body: body, headers: headers})
		return status
	}
	require.Equal(t, http.StatusNotFound, activate("{}", nil), "never checked in")

	status, res := srv.post(request{})
	require.Equal(t, http.StatusOK, status)
	a := section(res, "activation")
	code, challenge := a["code"].(string), a["challenge"].(string)
	srv.secret(code)
	srv.secret(challenge)
	require.Equal(t, "Enter this code in the app to add your device\n"+code, a["message"])

	require.Equal(t, http.StatusAccepted, activate("{}", nil))
	require.Equal(t, http.StatusAccepted, activate("", nil))
	other := map[string]string{"Client-Id": uuid.NewString()}
	require.Equal(t, http.StatusNotFound, activate("{}", other))

	key := srv.serialKey("SN-1")
	v2 := map[string]string{"Activation-Version": "2", "Serial-Number": "SN-1"}
	require.Equal(t, http.StatusConflict, activate(proofBody(key, "SN-1", uuid.NewString()), v2), "a stale challenge")
	require.Equal(t, http.StatusBadRequest, activate(proofBody(key, "SN-2", challenge), v2), "serial differs from the header")
	require.Equal(t, http.StatusBadRequest, activate(`{"algorithm":"md5","serial_number":"SN-1","challenge":"x","hmac":"00"}`, v2))
	require.Equal(t, http.StatusBadRequest, activate(`{`, v2))
	require.Equal(t, http.StatusBadRequest, activate(`{"hmac":7}`, v2))
	require.Equal(t, http.StatusRequestEntityTooLarge, activate(`{"hmac":"`+string(make([]byte, 5000))+`"}`, v2))
	require.Equal(t, http.StatusAccepted, activate(proofBody(key, "SN-1", challenge), v2))
	require.Equal(t, "SN-1", srv.device("02:00:00:00:00:01").SerialNumber)

	_, err := srv.devices.Confirm(srv.ctx, code, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, activate("{}", nil))
	require.Equal(t, http.StatusOK, activate(proofBody(key, "SN-1", challenge), v2))
	require.Equal(t, http.StatusForbidden, activate(proofBody(srv.serialKey("SN-2"), "SN-1", challenge), v2))
	require.Equal(t, http.StatusNotFound, activate("{}", other))
	require.Equal(t, http.StatusForbidden, activate(proofBody(key, "SN-1", challenge), map[string]string{
		"Activation-Version": "2", "Serial-Number": "SN-1", "Client-Id": uuid.NewString()}),
		"the challenge of the first activation does not let another client in")
	require.Equal(t, 1, srv.store.Client(srv.ctx).ActivationCode.Query().Where(activationcode.UsedAtNotNil()).CountX(srv.ctx))

	srv.store.Client(srv.ctx).Device.UpdateOneID(srv.device("02:00:00:00:00:01").ID).SetStatus("disabled").ExecX(srv.ctx)
	require.Equal(t, http.StatusForbidden, activate("{}", nil))
	status, res = srv.post(request{})
	require.Equal(t, http.StatusOK, status)
	require.Empty(t, section(res, "websocket")["token"])
	require.NotContains(t, res, "activation")
}
