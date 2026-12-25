package device_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func (w *world) requireProof() {
	w.s.Client(w.ctx).Product.UpdateOneID(w.product).SetRequireProof(true).ExecX(w.ctx)
}

func TestProductThatRequiresProof(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{})
		w.requireProof()
		rep := report("02:00:00:00:00:07")
		first := w.checkIn(t, rep)
		require.Equal(t, device.StateUnproven, first.State)
		require.Nil(t, first.Activation)
		require.Zero(t, s.Client(w.ctx).ActivationCode.Query().CountX(w.ctx))
		st, err := w.r.Lookup(w.ctx, w.product, rep.Key, rep.ClientID)
		require.NoError(t, err)
		require.Equal(t, device.StateUnproven, st.State)

		require.NoError(t, w.r.Prove(w.ctx, first.Device.ID, rep.ClientID, "SN-1"))
		proven := w.checkIn(t, rep)
		require.Equal(t, device.StatePending, proven.State)
		require.NotEmpty(t, proven.Activation.Code)

		// Somebody without the key can neither take the device nor its code.
		other := report(rep.Key)
		st = w.checkIn(t, other)
		require.Equal(t, device.StateUnproven, st.State)
		require.Nil(t, st.Activation)
		require.Equal(t, rep.ClientID, s.Client(w.ctx).Device.GetX(w.ctx, first.Device.ID).ClientID)
		require.Equal(t, proven.Activation.Code, w.checkIn(t, rep).Activation.Code)

		// Somebody with a key can, and the code issued before is withdrawn.
		require.NoError(t, w.r.Prove(w.ctx, first.Device.ID, other.ClientID, "SN-2"))
		_, err = w.r.Confirm(w.ctx, proven.Activation.Code, nil)
		require.ErrorIs(t, err, device.ErrCodeNotFound)
		code := w.checkIn(t, other).Activation.Code
		d, err := w.r.Confirm(w.ctx, code, nil)
		require.NoError(t, err)
		require.EqualValues(t, "active", d.Status)
		require.Equal(t, "SN-2", d.SerialNumber)
		require.ErrorIs(t, w.r.Prove(w.ctx, d.ID, rep.ClientID, "SN-1"), device.ErrUnknownDevice, "bound")
	})
}

func TestProofRequiredLater(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{})
		bound, waiting := report("02:00:00:00:00:08"), report("02:00:00:00:00:09")
		code := w.checkIn(t, bound).Activation.Code
		_, err := w.r.Confirm(w.ctx, code, nil)
		require.NoError(t, err)
		old := w.checkIn(t, waiting).Activation.Code
		w.requireProof()

		// A code from before cannot be used any more, also not by a user.
		user := w.user(t)
		_, err = w.r.Confirm(w.ctx, old, &user)
		require.ErrorIs(t, err, device.ErrProofRequired)
		require.Equal(t, device.StateUnproven, w.checkIn(t, waiting).State)
		_, err = w.r.Confirm(w.ctx, old, &user)
		require.ErrorIs(t, err, device.ErrCodeNotFound, "withdrawn at the check-in")

		// What is bound stays bound.
		require.Equal(t, device.StateActive, w.checkIn(t, bound).State)
	})
}
