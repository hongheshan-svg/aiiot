package session

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/device/devicetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// A device that changes its place has not been reached there, whenever the
// renewal of presence runs: before the move, or between its reading the list of
// devices and its writing.
func TestRenewKeepsAMovedChildOffline(t *testing.T) {
	for name, c := range map[string]struct {
		during bool
		places []string // of the first device, one after the other; "" is out
	}{
		"to another address":                {false, []string{"9"}},
		"to another address while renewing": {true, []string{"9"}},
		"out and back":                      {false, []string{"", "1"}},
		"out and back while renewing":       {true, []string{"", "1"}},
	} {
		t.Run(name, func(t *testing.T) {
			storetest.Each(t, func(t *testing.T, s *store.Store) {
				ctx := storetest.Tenant(t, s)
				db := s.Client(ctx)
				p := db.Product.Create().SetKey("p-" + uuid.NewString()).SetName("P").SetCategory("generic").
					SetProtocol("x").SetProvisioning(category.ProvisioningPreregistered).SaveX(ctx)
				reg := device.New(s, nil, devicetest.Options())
				add := func(key string, parent *uuid.UUID, address string) uuid.UUID {
					d, err := reg.Register(ctx, device.Registration{ProductID: p.ID, Key: key, ParentID: parent, Address: address})
					require.NoError(t, err)
					return d.ID
				}
				gw := add("gw", nil, "")
				db.Device.UpdateOneID(gw).SetConnectionID("conn").ExecX(ctx)
				moved, other := add("m1", &gw, "1"), add("m2", &gw, "2")
				session := newChildren(s, reg, gw, "conn", false)
				require.NoError(t, session.reach(ctx, "1", moved, true))
				require.NoError(t, session.reach(ctx, "2", other, true))

				move := func() {
					for _, to := range c.places {
						parent := &gw
						if to == "" {
							parent = nil
						}
						require.NoError(t, reg.SetParent(ctx, moved, parent, to))
					}
				}
				// What a sweep gets wrong makes the renewal read the list again.
				db.Device.UpdateOneID(other).SetOnline(false).ClearConnectionID().ExecX(ctx)
				if !c.during {
					move()
				} else {
					done := false
					db.Device.Intercept(ent.InterceptFunc(func(next ent.Querier) ent.Querier {
						return ent.QuerierFunc(func(ctx context.Context, q ent.Query) (ent.Value, error) {
							v, err := next.Query(ctx, q)
							if !done {
								done = true
								move()
							}
							return v, err
						})
					}))
				}
				for range 3 {
					require.NoError(t, session.renew(ctx))
					require.False(t, db.Device.GetX(ctx, moved).Online, "nobody has reached it at its new place")
					require.True(t, db.Device.GetX(ctx, other).Online)
				}
			})
		})
	}
}

// A gateway's session that has not yet learnt that a device has left it does not
// activate it.
func TestStaleRosterActivatesNothing(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		ctx := storetest.Tenant(t, s)
		db := s.Client(ctx)
		p := db.Product.Create().SetKey("p-" + uuid.NewString()).SetName("P").SetCategory("generic").
			SetProtocol("x").SetProvisioning(category.ProvisioningPreregistered).SaveX(ctx)
		reg := device.New(s, nil, devicetest.Options())
		add := func(key string, parent *uuid.UUID, address string) uuid.UUID {
			d, err := reg.Register(ctx, device.Registration{ProductID: p.ID, Key: key, ParentID: parent, Address: address})
			require.NoError(t, err)
			return d.ID
		}
		gw, next := add("gw", nil, ""), add("next", nil, "")
		moved := add("m", &gw, "1")
		session := newChildren(s, reg, gw, "conn", false)
		_, why, err := session.find(ctx, "1", false)
		require.NoError(t, err)
		require.Empty(t, why)
		require.NoError(t, reg.SetParent(ctx, moved, &next, "1"))
		_, why, err = session.find(ctx, "1", true)
		require.NoError(t, err)
		require.Equal(t, dropUnknown, why)
		require.EqualValues(t, "inactive", db.Device.GetX(ctx, moved).Status)
	})
}
