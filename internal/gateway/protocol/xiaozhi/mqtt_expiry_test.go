package xiaozhi_test

// A toy fetches its credential only when it boots and may stay on for months,
// so the period of a credential slides with the device being seen.

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol/xiaozhi"
	"github.com/hongheshan-svg/aiiot/internal/gateway/session"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/sim"
	"github.com/hongheshan-svg/aiiot/internal/sim/mqttclient"
)

const day = 24 * time.Hour

type credentialed struct {
	s        *server
	settings sim.Settings
	row      *ent.Device
}

// expiredToy is an activated toy whose credential ran out an hour ago.
func expiredToy(t *testing.T, s *server) credentialed {
	t.Helper()
	_, settings := s.toy(simOptions{})
	password, err := xiaozhi.Reissue(s.jwt, settings.String("password"), time.Now().Add(-time.Hour))
	require.NoError(t, err)
	s.secret(password)
	settings["password"] = password
	return credentialed{s: s, settings: settings, row: s.device(identity(t, 1).MAC)}
}

// connect connects to the broker of node, and disconnects again.
func (c credentialed) connect(t *testing.T, node *server, settings sim.Settings) error {
	t.Helper()
	address := node.brokerAddress(t)
	client, err := mqttclient.Dial(ctxFor(t), address, mqttclient.Options{ClientID: settings.String("client_id"),
		Username: settings.String("username"), Password: settings.String("password")})
	if err != nil {
		return err
	}
	require.Eventually(t, func() bool { return c.read().Online }, wait, 5*time.Millisecond)
	require.NoError(t, client.Close())
	require.Eventually(t, func() bool { return !c.read().Online }, wait, 5*time.Millisecond)
	return nil
}

func (c credentialed) read() *ent.Device {
	return c.s.store.Client(c.s.ctx).Device.GetX(c.s.ctx, c.row.ID)
}

func (c credentialed) lastSeen(ago time.Duration) {
	c.s.store.Client(c.s.ctx).Device.UpdateOneID(c.row.ID).SetLastSeenAt(time.Now().Add(-ago).UTC()).ExecX(c.s.ctx)
}

// refused connects and expects to be turned away, which must leave no trace
// that would let the credential keep itself alive.
func (c credentialed) refused(t *testing.T, node *server) {
	t.Helper()
	before := c.read().LastSeenAt
	for range 2 {
		require.ErrorIs(t, c.connect(t, node, c.settings), mqttclient.ErrRefused)
	}
	require.Equal(t, before, c.read().LastSeenAt)
}

func TestMQTTExpiredCredentialOfADeviceStillSeen(t *testing.T) {
	s := newMQTTServer(t, options{})
	c := expiredToy(t, s)

	c.lastSeen(29 * day)
	require.NoError(t, c.connect(t, s, c.settings))
	require.WithinDuration(t, time.Now(), *c.read().LastSeenAt, time.Minute)

	// A clock that was ahead has left a time of the future.
	c.lastSeen(-365 * day)
	require.NoError(t, c.connect(t, s, c.settings))

	c.lastSeen(31 * day)
	c.refused(t, s)

	s.store.Client(s.ctx).Device.UpdateOneID(c.row.ID).ClearLastSeenAt().ExecX(s.ctx)
	c.refused(t, s)

	// Having been seen does not undo a revocation.
	c.lastSeen(time.Hour)
	s.store.Client(s.ctx).Device.UpdateOneID(c.row.ID).SetStatus(entdevice.StatusDisabled).ExecX(s.ctx)
	c.refused(t, s)
	s.store.Client(s.ctx).Device.UpdateOneID(c.row.ID).SetStatus(entdevice.StatusActive).AddCredentialEpoch(1).ExecX(s.ctx)
	c.refused(t, s)
}

func TestMQTTIdleToyStaysSeen(t *testing.T) {
	s := newMQTTServer(t, options{limits: func(l *session.Limits) { l.PresenceInterval = 100 * time.Millisecond }})
	d, _ := s.toy(simOptions{})
	row := s.device(identity(t, 1).MAC)
	c := credentialed{s: s, row: row}
	done := idling(t, d)
	require.Eventually(t, func() bool { return c.read().Online }, wait, 5*time.Millisecond)
	c.lastSeen(40 * day)
	require.Eventually(t, func() bool { return time.Since(*c.read().LastSeenAt) < time.Minute }, wait, 10*time.Millisecond)
	d.Disconnect()
	receive(t, done)
}

// A node that starts and finds that no device at all was seen for longer than
// the period cannot tell a long outage, or a clock of its own that is far ahead,
// from toys that are gone: it lets them back for a day.
func TestMQTTNodeAfterALongSilence(t *testing.T) {
	s := newMQTTServer(t, options{})
	c := expiredToy(t, s)
	c.lastSeen(400 * day)
	c.refused(t, s)

	node := newMQTTServer(t, options{peer: s})
	require.NoError(t, c.connect(t, node, c.settings))
	// Which the toy's own return must not end for the next one.
	c.lastSeen(400 * day)
	require.NoError(t, c.connect(t, node, c.settings))

	s.store.Client(s.ctx).Device.UpdateOneID(c.row.ID).AddCredentialEpoch(1).ExecX(s.ctx)
	c.refused(t, node)
}

// A product set to MQTT on a platform that does not serve it: the toys get the
// WebSocket, never nothing to connect with.
func TestMQTTProductWithoutAListenerFallsBack(t *testing.T) {
	s := newServer(t, storetest.New(t), options{})
	s.store.Client(s.ctx).Product.UpdateOne(s.product).
		SetProtocolConfig(json.RawMessage(`{"transport":"mqtt"}`)).ExecX(s.ctx)
	d := s.simulator(simOptions{identity: identity(t, 1), scenario: sim.Scenario{Turns: 1}})
	r, err := d.Boot(ctxFor(t))
	require.NoError(t, err)
	require.Empty(t, r.MQTT)
	require.NotNil(t, r.WebSocket)
	require.NotEmpty(t, r.WebSocket.String("token"))
	s.secret(r.WebSocket.String("token"))
	require.NoError(t, d.Run(ctxFor(t)).Err)
}

func (s *server) brokerAddress(t *testing.T) string {
	t.Helper()
	return xiaozhi.BrokerAddress(s.adapter)
}
