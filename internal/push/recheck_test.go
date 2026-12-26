package push

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	channel "github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/push/apns"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// A blip in loading the set-up (database, secret store) must not lose the alarm.
func TestAChannelThatCannotBeOpenedIsTriedAgain(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	real := w.svc.senders
	w.svc.senders = func(context.Context, string) (channel.Sender, error) { return nil, errors.New("db down") }
	a := w.raise(w.device, "a", alarm.SeverityCritical)
	require.Empty(t, w.soon())
	w.svc.senders = real
	require.NotEmpty(t, w.pass(time.Minute), "lost: %+v", w.counts(a))
}

type hook struct {
	channel.Sender
	before func()
}

func (h *hook) Send(ctx context.Context, m channel.Message) channel.Result {
	if f := h.before; f != nil {
		h.before = nil
		f()
	}
	return h.Sender.Send(ctx, m)
}

func twoDevices(w *world) {
	d := w.newDevice("Secret lab", nil)
	w.bind(w.owner, d, devicebinding.RoleOwner)
	w.raise(w.device, "a", alarm.SeverityCritical)
	w.raise(d, "a", alarm.SeverityCritical)
}

// The phone moves to another account while the first push is on its way.
func TestAPhoneTakenOverDuringARunGetsNoMore(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	twoDevices(w)
	h := &hook{Sender: w.out}
	w.svc.senders = func(context.Context, string) (channel.Sender, error) { return h, nil }
	h.before = func() { w.phone(w.other, "owner-token", "en") }
	got := w.soon()
	for _, m := range got {
		t.Log(m.token, m.Body)
	}
	require.Len(t, got, 1, "the second went to a phone that is now somebody else's")
}

// The same alarm would arrive twice at once: "alarm" and "still unacknowledged".
func TestTheRepeatTakesThePlaceOfAWaitingFirstPush(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	first := w.raise(w.device, "a", alarm.SeverityCritical)
	require.Len(t, w.soon(), 1)
	w.clear(first)
	w.now = w.now.Add(time.Minute)
	again := w.raise(w.device, "a", alarm.SeverityCritical)
	require.Empty(t, w.soon())
	var mine []string
	for range 60 {
		for _, m := range w.pass(time.Minute) {
			if m.token == "owner-token" && m.Data["alarm_id"] == again.ID.String() {
				mine = append(mine, m.Data["kind"])
				t.Log(w.now, m.Title, m.Body)
			}
		}
	}
	require.Len(t, mine, 1, "%v", mine)
}

// A wrong environment or bundle id in the console must not delete the phones.
func TestAMisconfiguredAPNsKeepsThePhones(t *testing.T) {
	for _, reason := range []string{"BadDeviceToken", "DeviceTokenNotForTopic"} {
		srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
			rw.WriteHeader(400)
			_, _ = rw.Write([]byte(`{"reason":"` + reason + `"}`))
		}))
		k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		der, _ := x509.MarshalPKCS8PrivateKey(k)
		s, err := apns.New(apns.Config{TeamID: "t", KeyID: "k", Topic: "wrong.bundle", Environment: "sandbox",
			Key: base64.StdEncoding.EncodeToString(der), BaseURL: srv.URL, Client: srv.Client()})
		require.NoError(t, err)
		w := newWorld(t, storetest.New(t))
		w.svc.senders = func(context.Context, string) (channel.Sender, error) { return s, nil }
		w.raise(w.device, "a", alarm.SeverityCritical)
		w.soon()
		require.Equal(t, 2, w.s.Client(w.ctx).PushPhone.Query().CountX(w.ctx), "%s deleted the phone", reason)
		srv.Close()
	}
}

// Unshared while the worker is on an earlier push of the same run.
func TestADeviceUnsharedDuringARunIsNotToldOf(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	d := w.newDevice("Secret lab", nil)
	w.bind(w.other, d, devicebinding.RoleOwner)
	w.raise(w.device, "a", alarm.SeverityWarning)
	w.svc.cfg.RepeatAfter = 0
	x := w.newDevice("Vault", nil)
	w.bind(w.owner, x, devicebinding.RoleOwner)
	w.raise(w.device, "b", alarm.SeverityCritical)
	w.raise(x, "a", alarm.SeverityWarning)
	h := &hook{Sender: w.out}
	w.svc.senders = func(context.Context, string) (channel.Sender, error) { return h, nil }
	h.before = func() {
		w.s.Client(w.ctx).DeviceBinding.Delete().Where(devicebinding.UserID(w.owner.ID), devicebinding.DeviceID(x.ID)).ExecX(w.ctx)
	}
	for _, m := range w.soon() {
		require.NotContains(t, m.Body, "Vault")
	}
}
