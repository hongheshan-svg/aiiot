package xiaozhi_test

// A connection outlives the check that let it in only while the device, its
// product and its tenant are still what that check asked for.

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/gateway/session"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// switches are what takes a connected device's access away.
var switches = map[string]func(t *testing.T, s *server){
	"device disabled": func(_ *testing.T, s *server) {
		row := s.device(identityMAC)
		s.store.Client(s.ctx).Device.UpdateOneID(row.ID).SetStatus(entdevice.StatusDisabled).ExecX(s.ctx)
	},
	"device reset": func(t *testing.T, s *server) {
		_, err := s.devices.Reset(s.ctx, s.device(identityMAC).ID, iam.System, true)
		require.NoError(t, err)
	},
	"product disabled": func(_ *testing.T, s *server) {
		s.store.Client(s.ctx).Product.UpdateOne(s.product).SetStatus("disabled").ExecX(s.ctx)
	},
	"tenant suspended": func(_ *testing.T, s *server) {
		all := tenancy.Bypass(s.ctx, tenancy.PlatformAdmin)
		s.store.Client(all).Tenant.UpdateOneID(s.product.TenantID).SetStatus("suspended").ExecX(all)
	},
}

var identityMAC string

// connected is an activated toy, idle on MQTT.
func connected(t *testing.T, s *server) (*simulator, <-chan error) {
	t.Helper()
	d, _ := s.toy(simOptions{})
	identityMAC = identity(t, 1).MAC
	done := idling(t, d)
	require.Eventually(t, func() bool { return s.device(identityMAC).Online }, wait, 5*time.Millisecond)
	return d, done
}

func gone(t *testing.T, s *server, done <-chan error) {
	t.Helper()
	receive(t, done)
	require.Eventually(t, func() bool { return !s.device(identityMAC).Online }, wait, 5*time.Millisecond)
}

// The renewal is the safety net, for whoever does not say.
func TestRenewalEndsWhatIsRevoked(t *testing.T) {
	for name, revoke := range switches {
		t.Run(name, func(t *testing.T) {
			s := newMQTTServer(t, options{limits: func(l *session.Limits) { l.PresenceInterval = 100 * time.Millisecond }})
			_, done := connected(t, s)
			revoke(t, s)
			gone(t, s, done)
		})
	}
}

// No conversation starts on a connection that is revoked but not yet renewed.
func TestNoConversationAfterRevocation(t *testing.T) {
	for name, revoke := range switches {
		t.Run(name, func(t *testing.T) {
			s := newMQTTServer(t, options{limits: func(l *session.Limits) { l.PresenceInterval = time.Hour }})
			d, _ := s.toy(simOptions{})
			identityMAC = identity(t, 1).MAC
			require.NoError(t, d.ConnectBroker(ctxFor(t)))
			require.Eventually(t, func() bool { return s.device(identityMAC).Online }, wait, 5*time.Millisecond)
			revoke(t, s)
			c, err := d.Connect(ctxFor(t))
			if err == nil {
				res, err := c.Turn(ctxFor(t), make([]int16, 4800))
				require.Error(t, err, "%+v", res)
			}
			require.Eventually(t, func() bool { return !s.device(identityMAC).Online }, wait, 5*time.Millisecond)
		})
	}
}

// A node that hears of it checks its connections at once.
func TestRecheckEndsWhatIsRevoked(t *testing.T) {
	for _, name := range []string{"product disabled", "tenant suspended"} {
		t.Run(name, func(t *testing.T) {
			s := newMQTTServer(t, options{limits: func(l *session.Limits) { l.PresenceInterval = time.Hour }})
			_, done := connected(t, s)
			switches[name](t, s)
			what := downlink.Recheck{Tenant: s.product.TenantID}
			if strings.HasPrefix(name, "product") {
				what.Product = s.product.ID
			}
			require.NoError(t, downlink.NewClient(s.bus).Recheck(t.Context(), what))
			gone(t, s, done)
		})
	}
}

// hookBus runs a function once, when a session subscribes to its requests,
// which is after its credential was checked and before it claims the device.
type hookBus struct {
	bus.Bus
	before *atomic.Pointer[func()]
}

func (h hookBus) Subscribe(subject string, f bus.Handler, o ...bus.SubOption) (bus.Subscription, error) {
	if strings.HasPrefix(subject, "dev.") {
		if fn := h.before.Swap(nil); fn != nil {
			(*fn)()
		}
	}
	return h.Bus.Subscribe(subject, f, o...)
}

func TestRevokedWhileConnecting(t *testing.T) {
	for name, revoke := range switches {
		t.Run(name, func(t *testing.T) {
			var before atomic.Pointer[func()]
			s := newMQTTServer(t, options{
				limits: func(l *session.Limits) { l.PresenceInterval = time.Hour },
				wrap:   func(b bus.Bus) bus.Bus { return hookBus{b, &before} },
			})
			d, _ := s.toy(simOptions{})
			identityMAC = identity(t, 1).MAC
			fn := func() { revoke(t, s) }
			before.Store(&fn)
			done := idling(t, d)
			gone(t, s, done)
		})
	}
}

// A device that keeps trying fills no log.
func TestRefusedLoginsAreLoggedOnce(t *testing.T) {
	s := newMQTTServer(t, options{})
	d, _ := s.toy(simOptions{})
	identityMAC = identity(t, 1).MAC
	switches["device disabled"](t, s)
	for range 5 {
		require.Error(t, d.ConnectBroker(ctxFor(t)))
	}
	require.Equal(t, 1, strings.Count(s.logs.String(), `level=INFO msg="connection refused"`))
}
