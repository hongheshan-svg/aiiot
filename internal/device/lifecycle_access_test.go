package device_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// Resetting, deleting, moving and importing keep claim codes and the start of
// an access right.
func TestLifecycleAndAccess(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{})
		product := w.preregistered(t)
		owner := w.user(t)
		claim := func(code string) error {
			_, err := w.r.Bind(w.ctx, code, w.user(t), "")
			return err
		}
		single := w.enter(t, product, nil, "")
		made, err := w.r.NewClaimCodes(w.ctx, []uuid.UUID{single}, 0, iam.System)
		require.NoError(t, err)
		_, err = w.r.Reset(w.ctx, single, iam.System, false)
		require.NoError(t, err)
		require.ErrorIs(t, claim(made[0].Code), device.ErrCodeNotFound, "reset")

		made, err = w.r.NewClaimCodes(w.ctx, []uuid.UUID{single}, 0, iam.System)
		require.NoError(t, err)
		_, err = w.r.Delete(w.ctx, single, iam.System, false)
		require.NoError(t, err)
		require.ErrorIs(t, claim(made[0].Code), device.ErrCodeNotFound, "delete")
		require.Zero(t, s.Client(w.ctx).ClaimCode.Query().CountX(w.ctx))

		// A code of a device that goes behind a gateway stays dead.
		gateway := w.enter(t, product, nil, "")
		moving := w.enter(t, product, nil, "")
		made, err = w.r.NewClaimCodes(w.ctx, []uuid.UUID{moving}, 0, iam.System)
		require.NoError(t, err)
		require.NoError(t, w.r.SetParent(w.ctx, moving, &gateway, "1"))
		require.NoError(t, w.r.SetParent(w.ctx, moving, nil, ""))
		require.ErrorIs(t, claim(made[0].Code), device.ErrCodeNotFound, "moved")

		// Registered behind a gateway, as an import does it, and moved.
		child := w.enter(t, product, &gateway, "2")
		since := func() time.Time {
			at := s.Client(w.ctx).Device.GetX(w.ctx, child).ParentSince
			require.NotNil(t, at)
			return *at
		}
		entered := since()
		require.NoError(t, w.r.SetParent(w.ctx, child, &gateway, "3"))
		require.True(t, since().Equal(entered), "a new address is the same place")

		// Held only through the gateway, it is in use all the same.
		w.bindAs(t, gateway, owner, devicebinding.RoleOwner)
		for _, end := range []func() error{
			func() error { _, err := w.r.Reset(w.ctx, child, iam.System, false); return err },
			func() error { _, err := w.r.Delete(w.ctx, child, iam.System, false); return err },
		} {
			require.ErrorIs(t, end(), device.ErrBound)
		}
		_, err = w.r.Delete(w.ctx, gateway, iam.System, true)
		require.ErrorIs(t, err, device.ErrDevicesBehind)

		w.clock.advance(time.Hour)
		_, err = w.r.Reset(w.ctx, child, iam.System, true)
		require.NoError(t, err)
		require.True(t, since().After(entered), "what was before the reset is hidden")
		a, err := w.r.Access(w.ctx, owner, child)
		require.NoError(t, err, "the gateway's owner keeps the device")
		require.True(t, a.Since.Equal(since()))
		_, err = w.r.Delete(w.ctx, child, iam.System, true)
		require.NoError(t, err)
	})
}
