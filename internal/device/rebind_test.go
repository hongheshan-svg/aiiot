package device_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// The code of a toy that the user already owns answers with the toy; for
// anybody else it stays bound.
func TestBindOwnDeviceAgain(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{})
		code := w.checkIn(t, report("02:00:00:00:00:09")).Activation.Code
		owner, other := w.user(t), w.user(t)
		first, err := w.r.Bind(w.ctx, code, owner, "Toy")
		require.NoError(t, err)

		again, err := w.r.Bind(w.ctx, code, owner, "Another name")
		require.NoError(t, err)
		require.Equal(t, first.ID, again.ID)
		require.Equal(t, "Toy", again.Name, "nothing changes")
		require.NotNil(t, again.Edges.Product)
		_, err = w.r.Bind(w.ctx, code, other, "")
		require.ErrorIs(t, err, device.ErrAlreadyBound)

		s.Client(w.ctx).Device.UpdateOneID(first.ID).SetStatus(entdevice.StatusDisabled).ExecX(w.ctx)
		_, err = w.r.Bind(w.ctx, code, owner, "")
		require.ErrorIs(t, err, device.ErrDisabled)

		// Once given away, the code says nothing to the former owner.
		_, err = w.r.Unbind(w.ctx, owner, first.ID)
		require.NoError(t, err)
		_, err = w.r.Bind(w.ctx, code, owner, "")
		require.ErrorIs(t, err, device.ErrAlreadyBound)
	})
}
