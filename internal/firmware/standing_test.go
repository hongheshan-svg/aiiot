package firmware

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// What an operator is told about a device is what a check-in would go by.
func TestStanding(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		f := e.release("1.1.0")
		of := func(d *ent.Device) (string, []string) {
			got, err := e.s.Standing(e.ctx, d.ID)
			require.NoError(t, err)
			var versions []string
			for _, a := range got.Available {
				versions = append(versions, a.Version)
			}
			return got.Blocked, versions
		}
		is := func(d *ent.Device, blocked string, versions ...string) {
			t.Helper()
			gotBlocked, got := of(d)
			require.Equal(t, blocked, gotBlocked, d.DeviceKey)
			require.Equal(t, versions, got, d.DeviceKey)
		}
		set := func(d *ent.Device, change func(*ent.DeviceUpdateOne)) *ent.Device {
			u := e.store.Client(e.ctx).Device.UpdateOneID(d.ID)
			change(u)
			require.NoError(t, u.Exec(e.ctx))
			return d
		}

		is(e.device("plain", "1.0.0"), "", "1.1.0")
		is(e.device("current", "1.1.0"), "")
		is(set(e.device("disabled", "1.0.0"), func(u *ent.DeviceUpdateOne) { u.SetStatus("disabled") }), BlockedDisabled, "1.1.0")
		is(set(e.device("inactive", "1.0.0"), func(u *ent.DeviceUpdateOne) { u.SetStatus("inactive") }), BlockedInactive, "1.1.0")
		parent := e.device("parent", "1.1.0")
		is(set(e.device("child", "1.0.0"), func(u *ent.DeviceUpdateOne) { u.SetParentID(parent.ID).SetAddress("1") }),
			BlockedBehindGateway, "1.1.0")
		is(e.device("dev", "dev-build"), BlockedNoVersion)
		online := func(encrypted bool) func(*ent.DeviceUpdateOne) {
			return func(u *ent.DeviceUpdateOne) { u.SetOnline(true).SetLinkEncrypted(encrypted) }
		}
		is(set(e.device("clear", "1.0.0"), online(false)), Insecure, "1.1.0")
		is(set(e.device("tls", "1.0.0"), online(true)), "", "1.1.0")

		// What the last check-in found stands while the device is away.
		away := e.device("away", "1.0.0")
		k := e.campaign(f, window("11:00", "13:00"))
		_, err := e.s.CheckIn(e.ctx, away.ID, Seen{Version: "1.0.0", Board: "b1"})
		require.NoError(t, err)
		is(away, Insecure, "1.1.0")

		spent := e.device("spent", "1.0.0")
		for range DefaultAttempts + 1 {
			e.checkIn(spent, "1.0.0")
		}
		is(spent, BlockedGivenUp, "1.1.0")

		waiting := e.device("waiting", "1.0.0")
		require.NotNil(t, e.checkIn(waiting, "1.0.0"))
		require.NoError(t, e.s.takeBack(e.ctx, e.record(waiting, f)))
		is(waiting, "", "1.1.0")
		e.clock.add(2 * 60 * 60 * 1e9) // 14:00
		is(waiting, BlockedOutsideWindow, "1.1.0")
		_, err = e.s.PauseCampaign(e.ctx, k.ID)
		require.NoError(t, err)
		is(waiting, BlockedCampaignPaused, "1.1.0")

		// A node without an address that a device may fetch from.
		e.s.o.PublicURL = "http://files.example"
		is(e.device("noaddress", "1.0.0"), "", "1.1.0")
		e.s.o.Support = func(string) (Support, bool) { return Support{Push: true}, true }
		is(e.device("noaddress2", "1.0.0"), UnusableAddress, "1.1.0")
		e.s.o.Support = func(string) (Support, bool) { return Support{}, false }
		is(e.device("unsupported", "1.0.0"), BlockedUnsupported)
	})
}
