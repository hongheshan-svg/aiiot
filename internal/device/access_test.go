package device_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/claimcode"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// preregistered makes a product whose devices are entered beforehand.
func (w *world) preregistered(t *testing.T) uuid.UUID {
	t.Helper()
	return w.s.Client(w.ctx).Product.Create().SetKey("pre-" + uuid.NewString()).SetName("DTU").SetCategory("generic").
		SetProtocol("dtu").SetProvisioning(category.ProvisioningPreregistered).SaveX(w.ctx).ID
}

func (w *world) enter(t *testing.T, product uuid.UUID, parent *uuid.UUID, address string) uuid.UUID {
	t.Helper()
	d, err := w.r.Register(w.ctx, device.Registration{ProductID: product, Key: uuid.NewString(), ParentID: parent, Address: address})
	require.NoError(t, err)
	return d.ID
}

func (w *world) bindAs(t *testing.T, deviceID, userID uuid.UUID, role devicebinding.Role) {
	t.Helper()
	w.s.Client(w.ctx).DeviceBinding.Create().SetDeviceID(deviceID).SetUserID(userID).SetRole(role).ExecX(w.ctx)
}

func TestAccessTable(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{})
		product := w.preregistered(t)
		stranger, member, owner, former, disabled, neighbour := w.user(t), w.user(t), w.user(t), w.user(t), w.user(t), w.user(t)

		own := w.enter(t, product, nil, "")
		gateway := w.enter(t, product, nil, "")
		other := w.enter(t, product, nil, "")
		behind := w.enter(t, product, &gateway, "1")
		foreign := w.enter(t, product, &other, "1")
		moved := w.enter(t, product, &gateway, "2")
		for _, id := range []uuid.UUID{own, gateway} {
			w.bindAs(t, id, owner, devicebinding.RoleOwner)
			w.bindAs(t, id, member, devicebinding.RoleMember)
			w.bindAs(t, id, disabled, devicebinding.RoleMember)
		}
		w.bindAs(t, other, neighbour, devicebinding.RoleOwner)
		// The former owner had both and gave them up.
		s.Client(w.ctx).DeviceBinding.Delete().Where(devicebinding.UserID(former)).ExecX(w.ctx)
		s.Client(w.ctx).EndUser.UpdateOneID(disabled).SetStatus(enduser.StatusDisabled).ExecX(w.ctx)
		// A binding of its own on a device behind a gateway gives nothing.
		w.bindAs(t, behind, stranger, devicebinding.RoleOwner)
		require.ErrorIs(t, w.r.SetParent(w.ctx, moved, &other, "2"), device.ErrBound)
		_, err := w.r.Move(w.ctx, moved, &other, "2", true)
		require.NoError(t, err)

		// Somebody of another tenant, whose context is bound to that tenant.
		elsewhere := newWorld(t, s, device.Options{})
		abroad := elsewhere.user(t)

		none := devicebinding.Role("")
		devices := []uuid.UUID{own, behind, foreign, moved}
		for name, c := range map[string]struct {
			ctx  context.Context
			user uuid.UUID
			want []devicebinding.Role // by devices
		}{
			"stranger":             {w.ctx, stranger, []devicebinding.Role{none, none, none, none}},
			"member":               {w.ctx, member, []devicebinding.Role{"member", "member", none, none}},
			"owner":                {w.ctx, owner, []devicebinding.Role{"owner", "owner", none, none}},
			"former owner":         {w.ctx, former, []devicebinding.Role{none, none, none, none}},
			"other tenant":         {elsewhere.ctx, abroad, []devicebinding.Role{none, none, none, none}},
			"own id, other tenant": {elsewhere.ctx, owner, []devicebinding.Role{none, none, none, none}},
			"disabled":             {w.ctx, disabled, []devicebinding.Role{none, none, none, none}},
			"neighbour":            {w.ctx, neighbour, []devicebinding.Role{none, none, "owner", "owner"}},
		} {
			reach, err := w.r.Reach(c.ctx, c.user)
			require.NoError(t, err, name)
			for i, id := range devices {
				what := []string{"own", "behind own gateway", "behind another's gateway", "moved away"}[i]
				a, err := w.r.Access(c.ctx, c.user, id)
				listed := slices.ContainsFunc(reach, func(a device.Access) bool { return a.Device.ID == id })
				called := false
				write := w.r.WhileBound(c.ctx, c.user, id, false, func(context.Context) error { called = true; return nil })
				if c.want[i] == none {
					require.ErrorIs(t, err, device.ErrNotBound, "%s, %s", name, what)
					require.ErrorIs(t, write, device.ErrNotBound, "%s, %s", name, what)
					require.False(t, listed || called, "%s, %s", name, what)
					continue
				}
				require.NoError(t, err, "%s, %s", name, what)
				require.NoError(t, write, "%s, %s", name, what)
				require.True(t, listed && called, "%s, %s", name, what)
				require.Equal(t, c.want[i], a.Role, "%s, %s", name, what)
				require.Equal(t, id != own, a.Inherited, "%s, %s", name, what)
				// What only the owner may do.
				err = w.r.WhileBound(c.ctx, c.user, id, true, func(context.Context) error { return nil })
				if c.want[i] == "owner" {
					require.NoError(t, err)
				} else {
					require.ErrorIs(t, err, device.ErrNotBound)
				}
			}
		}

		// The home list has the gateway and not what is behind it.
		held, err := w.r.Holdings(w.ctx, owner, uuid.Nil, 10)
		require.NoError(t, err)
		require.Len(t, held, 2)
		held, err = w.r.Holdings(w.ctx, stranger, uuid.Nil, 10)
		require.NoError(t, err)
		require.Empty(t, held)

		// Unbinding the gateway ends the access at once, for the members too.
		_, err = w.r.Unbind(w.ctx, owner, gateway)
		require.NoError(t, err)
		for _, user := range []uuid.UUID{owner, member} {
			_, err = w.r.Access(w.ctx, user, behind)
			require.ErrorIs(t, err, device.ErrNotBound)
		}
	})
}

func TestClaimCodes(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{ConfirmFailures: 3})
		product := w.preregistered(t)
		first, second := w.user(t), w.user(t)
		id := w.enter(t, product, nil, "")
		behind := w.enter(t, product, &id, "1")
		code := func(id uuid.UUID, ttl time.Duration) string {
			made, err := w.r.NewClaimCodes(w.ctx, []uuid.UUID{id}, ttl, iam.System)
			require.NoError(t, err)
			return made[0].Code
		}
		refused := func(user uuid.UUID, code string, why error) {
			t.Helper()
			_, err := w.r.Bind(w.ctx, code, user, "")
			require.ErrorIs(t, err, why)
		}

		for _, c := range []struct {
			id  uuid.UUID
			why error
		}{{behind, device.ErrBehindGateway}, {uuid.New(), device.ErrUnknownDevice}} {
			_, err := w.r.NewClaimCodes(w.ctx, []uuid.UUID{id, c.id}, 0, iam.System)
			require.ErrorIs(t, err, c.why)
		}
		require.Zero(t, s.Client(w.ctx).ClaimCode.Query().CountX(w.ctx), "all or none")

		replaced := code(id, 0)
		expired := code(id, time.Minute)
		w.clock.advance(2 * time.Minute)
		// Wrong, replaced and expired codes are the same to the caller.
		refused(first, "00000-00000-00000-00000", device.ErrCodeNotFound)
		refused(first, replaced, device.ErrCodeNotFound)
		refused(first, expired, device.ErrCodeNotFound)
		// Three wrong codes: the limit holds for the right one as well.
		good := code(id, 0)
		refused(first, good, device.ErrTooManyAttempts)

		// Only the hash is kept.
		rows := s.Client(w.ctx).ClaimCode.Query().Where(claimcode.RevokedAtIsNil()).AllX(w.ctx)
		require.Len(t, rows, 1)
		normal, ok := device.NormalizeClaimCode(good)
		require.True(t, ok)
		require.Len(t, rows[0].CodeHash, 64)
		require.NotContains(t, rows[0].CodeHash, normal)

		revoked, err := w.r.RevokeClaimCode(w.ctx, id, iam.System)
		require.NoError(t, err)
		require.True(t, revoked)
		refused(second, good, device.ErrCodeNotFound)

		good = code(id, 0)
		d, err := w.r.Bind(w.ctx, " "+good+" ", second, "Plant")
		require.NoError(t, err)
		require.Equal(t, id, d.ID)
		require.Equal(t, "Plant", d.Name)
		// Repeating it gives the same device; another user learns nothing.
		_, err = w.r.Bind(w.ctx, good, second, "")
		require.NoError(t, err)
		third := w.user(t)
		refused(third, good, device.ErrCodeNotFound)
		// An owned device stays with its owner, and gets no new code.
		_, err = w.r.NewClaimCodes(w.ctx, []uuid.UUID{id}, 0, iam.System)
		require.ErrorIs(t, err, device.ErrAlreadyBound)
		// Given up, the used code is of no use again.
		_, err = w.r.Unbind(w.ctx, second, id)
		require.NoError(t, err)
		refused(second, good, device.ErrCodeNotFound)
	})
}
