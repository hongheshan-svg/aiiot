package device_test

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/auditlog"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/blobdeletion"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// reset resets a device without confirmation and expects that to do.
func (w *world) reset(t *testing.T, id uuid.UUID) device.ResetResult {
	t.Helper()
	out, err := w.r.Reset(w.ctx, id, iam.System, false)
	require.NoError(t, err)
	return out
}

// talked gives a device a conversation with a recording and a waiting command.
func (w *world) talked(t *testing.T, deviceID, userID uuid.UUID) {
	t.Helper()
	c := w.s.Client(w.ctx)
	chat := c.ChatSession.Create().SetDeviceID(deviceID).SetUserID(userID).SaveX(w.ctx)
	c.ChatMessage.Create().SetSessionID(chat.ID).SetRole("user").SetText("hello").SetAudioKey("audio/" + uuid.NewString()).ExecX(w.ctx)
	c.ChatMessage.Create().SetSessionID(chat.ID).SetRole("assistant").SetText("hi").ExecX(w.ctx)
	c.PendingCommand.Create().SetDeviceID(deviceID).SetService("reboot").SetExpiresAt(time.Now().Add(time.Hour)).ExecX(w.ctx)
}

// forgotten checks that a device is as good as new, and that a new client gets
// a code for it.
func (w *world) forgotten(t *testing.T, before *ent.Device) {
	t.Helper()
	d := w.s.Client(w.ctx).Device.GetX(w.ctx, before.ID)
	require.EqualValues(t, "inactive", d.Status)
	require.Empty(t, d.ClientID)
	require.Nil(t, d.ActivatedAt)
	require.Greater(t, d.CredentialEpoch, before.CredentialEpoch, "tokens are revoked")
	require.Equal(t, before.Name, d.Name)
	require.Equal(t, before.SerialNumber, d.SerialNumber)
	require.Equal(t, before.ProductID, d.ProductID)
	require.False(t, w.s.Client(w.ctx).DeviceBinding.Query().Where(devicebinding.DeviceID(d.ID)).ExistX(w.ctx))
	next := report(d.DeviceKey)
	st := w.checkIn(t, next)
	require.Equal(t, device.StatePending, st.State)
	require.NotNil(t, st.Activation)
	require.Equal(t, before.SerialNumber, st.Device.SerialNumber, "a new client id does not take it away")
	_, err := w.r.Confirm(w.ctx, st.Activation.Code, nil)
	require.NoError(t, err)
}

func TestReset(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{RegistrationsPerHour: 100})
		c := s.Client(w.ctx)
		row := func(id uuid.UUID) *ent.Device { return c.Device.GetX(w.ctx, id) }

		t.Run("never activated", func(t *testing.T) {
			st := w.checkIn(t, report("02:00:00:00:03:01"))
			before := row(st.Device.ID)
			require.Equal(t, device.ResetResult{}, w.reset(t, before.ID))
			_, err := w.r.Confirm(w.ctx, st.Activation.Code, nil)
			require.ErrorIs(t, err, device.ErrCodeNotFound, "the code is void")
			w.forgotten(t, before)
		})

		t.Run("activated and unbound", func(t *testing.T) {
			st := w.checkIn(t, report("02:00:00:00:03:02"))
			_, err := w.r.Confirm(w.ctx, st.Activation.Code, nil)
			require.NoError(t, err)
			c.Device.UpdateOneID(st.Device.ID).SetSerialNumber("SN-2").SetName("Momo").ExecX(w.ctx)
			before := row(st.Device.ID)
			w.reset(t, before.ID)
			w.forgotten(t, before)
		})

		t.Run("bound", func(t *testing.T) {
			rep := report("02:00:00:00:03:03")
			st := w.checkIn(t, rep)
			user := w.user(t)
			_, err := w.r.Bind(w.ctx, st.Activation.Code, user, "Momo")
			require.NoError(t, err)
			w.talked(t, st.Device.ID, user)
			before := row(st.Device.ID)

			out, err := w.r.Reset(w.ctx, before.ID, iam.System, false)
			require.ErrorIs(t, err, device.ErrBound)
			require.Equal(t, device.ResetResult{Bindings: 1, Conversations: 1, Messages: 2, Recordings: 1, Commands: 1}, out)
			require.Equal(t, before.String(), row(before.ID).String(), "nothing changed")
			require.Equal(t, 1, c.ChatSession.Query().CountX(w.ctx))
			require.False(t, c.AuditLog.Query().Where(auditlog.TargetID(before.ID.String())).ExistX(w.ctx))

			admin := iam.Actor{ID: uuid.New(), IP: "192.0.2.7"}
			out, err = w.r.Reset(w.ctx, before.ID, admin, true)
			require.NoError(t, err)
			require.Len(t, out.Discarded, 1)
			require.Zero(t, c.ChatSession.Query().CountX(w.ctx))
			require.Zero(t, c.ChatMessage.Query().CountX(w.ctx))
			require.True(t, c.BlobDeletion.Query().Where(blobdeletion.BlobKey(out.Discarded[0])).ExistX(w.ctx))
			require.EqualValues(t, "cancelled", c.PendingCommand.Query().OnlyX(w.ctx).Status)
			entry := c.AuditLog.Query().Where(auditlog.TargetID(before.ID.String())).OnlyX(w.ctx)
			require.Equal(t, "device.reset", entry.Action)
			require.Equal(t, admin.ID.String(), entry.ActorID)
			require.EqualValues(t, "admin", entry.ActorType)
			require.NotNil(t, entry.TenantID)
			// The name was the holder's.
			before.Name = ""
			w.forgotten(t, before)
		})

		t.Run("disabled stays disabled", func(t *testing.T) {
			st := w.checkIn(t, report("02:00:00:00:03:04"))
			c.Device.UpdateOneID(st.Device.ID).SetStatus("disabled").ExecX(w.ctx)
			w.reset(t, st.Device.ID)
			require.EqualValues(t, "disabled", row(st.Device.ID).Status)
		})

		_, err := w.r.Reset(w.ctx, uuid.New(), iam.System, true)
		require.ErrorIs(t, err, device.ErrUnknownDevice)
		_, err = w.r.Reset(storetest.Tenant(t, s), w.checkIn(t, report("02:00:00:00:03:05")).Device.ID, iam.System, true)
		require.ErrorIs(t, err, device.ErrUnknownDevice, "another tenant's")
	})
}

// A binding that races with a reset either fails or is seen by it: a device
// that somebody is bound to is never reset without confirmation.
func TestResetRacesBind(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{RegistrationsPerHour: 100})
		c := s.Client(w.ctx)
		for i := range 20 {
			st := w.checkIn(t, report(uuid.NewString()))
			user := w.user(t)
			var bound, reset error
			var wg sync.WaitGroup
			wg.Go(func() { _, bound = w.r.Bind(w.ctx, st.Activation.Code, user, "") })
			wg.Go(func() { _, reset = w.r.Reset(w.ctx, st.Device.ID, iam.System, false) })
			wg.Wait()
			d := c.Device.GetX(w.ctx, st.Device.ID)
			bindings := c.DeviceBinding.Query().Where(devicebinding.DeviceID(d.ID)).CountX(w.ctx)
			if bound == nil {
				require.ErrorIs(t, reset, device.ErrBound, "round %d", i)
				require.Equal(t, 1, bindings)
				require.EqualValues(t, "active", d.Status)
			} else {
				require.ErrorIs(t, bound, device.ErrCodeNotFound, "round %d", i)
				require.NoError(t, reset)
				require.Zero(t, bindings)
				require.EqualValues(t, "inactive", d.Status)
			}
		}
	})
}

// Only a binding, or a proof of who the device is, keeps another client out.
func TestAnotherClientOfAnUnboundDevice(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{RegistrationsPerHour: 100})
		c := s.Client(w.ctx)
		activated := func(key string) (device.Report, *ent.Device) {
			rep := report(key)
			st := w.checkIn(t, rep)
			d, err := w.r.Confirm(w.ctx, st.Activation.Code, nil)
			require.NoError(t, err)
			return rep, d
		}

		_, d := activated("02:00:00:00:04:01")
		next := report(d.DeviceKey)
		st := w.checkIn(t, next)
		require.Equal(t, device.StateActive, st.State)
		require.Equal(t, next.ClientID, st.Device.ClientID)
		require.Greater(t, st.Device.CredentialEpoch, d.CredentialEpoch, "the old tokens are revoked")

		_, d = activated("02:00:00:00:04:02")
		c.Device.UpdateOneID(d.ID).SetSerialNumber("SN-4").ExecX(w.ctx)
		st = w.checkIn(t, report(d.DeviceKey))
		require.Equal(t, device.StateForeign, st.State, "it can reclaim itself by proof")
		require.False(t, st.Bound)

		rep := report("02:00:00:00:04:03")
		pending := w.checkIn(t, rep)
		_, err := w.r.Bind(w.ctx, pending.Activation.Code, w.user(t), "")
		require.NoError(t, err)
		st = w.checkIn(t, report(rep.Key))
		require.Equal(t, device.StateForeign, st.State)
		require.True(t, st.Bound)

		_, d = activated("02:00:00:00:04:04")
		c.Product.UpdateOneID(w.product).SetRequireProof(true).ExecX(w.ctx)
		require.Equal(t, device.StateForeign, w.checkIn(t, report(d.DeviceKey)).State)
	})
}
