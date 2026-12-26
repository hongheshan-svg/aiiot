package firmware

import (
	"fmt"
	"math/rand/v2"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otacampaign"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otarecord"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

func (e *env) sweep() {
	e.t.Helper()
	_, err := e.s.Sweep(tenancy.Bypass(e.ctx, tenancy.Background))
	require.NoError(e.t, err)
}

// A result that nobody can know is a device tried, not a failure of the others.
func TestUnverifiedCountsAsTried(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		f := e.release("1.1.0")
		threshold := 30
		k := e.campaign(f, func(c *CampaignSpec) { c.Reinstall, c.FailurePercent = true, &threshold })
		for i := range 40 {
			d := e.device(fmt.Sprintf("d%d", i), "1.1.0")
			o := e.checkIn(d, "1.1.0")
			require.NotNil(t, o, "device %d", i)
			if i < 30 {
				code, _ := e.get(o, http.MethodGet)
				require.Equal(t, http.StatusOK, code)
			}
			e.checkIn(d, "1.1.0")
		}
		p, err := e.s.Progress(e.ctx, k.ID)
		require.NoError(t, err)
		require.Equal(t, 40, p.Tried)
		require.Equal(t, 10, p.Failed)
		got, err := e.s.Campaign(e.ctx, k.ID)
		require.NoError(t, err)
		require.Equal(t, otacampaign.StatusRunning, got.Status)
	})
}

func TestPauseDoesNotCountTowardsExpiry(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		f := e.release("1.1.0")
		k := e.campaign(f)
		d := e.device("d1", "1.0.0")
		require.NotNil(t, e.checkIn(d, "1.0.0"))
		e.checkIn(d, "1.0.0") // not downloaded: offered again at once
		_, err := e.s.PauseCampaign(e.ctx, k.ID)
		require.NoError(t, err)
		e.checkIn(d, "1.0.0") // the offer of that check-in came to nothing
		require.Equal(t, otarecord.StatusPending, e.record(d, f).Status)
		e.clock.add(8 * 24 * time.Hour)
		e.sweep()
		require.Equal(t, otarecord.StatusPending, e.record(d, f).Status)
		_, err = e.s.ResumeCampaign(e.ctx, k.ID)
		require.NoError(t, err)
		e.sweep()
		require.Equal(t, otarecord.StatusPending, e.record(d, f).Status)
		require.NotNil(t, e.checkIn(d, "1.0.0"))
	})
}

func window(from, to string) func(*CampaignSpec) {
	return func(c *CampaignSpec) { c.WindowStart, c.WindowEnd, c.Timezone = from, to, "UTC" }
}

// Only the time inside the window counts: seven days of an hour a day is half a
// year.
func TestExpiryCountsTheWindowOnly(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		f := e.release("1.1.0")
		e.campaign(f, window("12:00", "13:00"))
		d := e.device("d1", "1.0.0")
		require.NotNil(t, e.checkIn(d, "1.0.0"))
		require.Nil(t, e.s.takeBack(e.ctx, e.record(d, f))) // waits
		e.clock.add(8 * 24 * time.Hour)
		e.sweep()
		require.Equal(t, otarecord.StatusPending, e.record(d, f).Status)
		require.NotNil(t, e.checkIn(d, "1.0.0"), "still offered")
		require.Nil(t, e.s.takeBack(e.ctx, e.record(d, f)))
		e.clock.add(161 * 24 * time.Hour)
		e.sweep()
		r := e.record(d, f)
		require.Equal(t, otarecord.StatusFailed, r.Status)
		require.Equal(t, codeExpired, r.Error)
	})
}

// An offer that the window or a pause cut short is no attempt.
func TestOfferCutShortIsNoAttempt(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		f := e.release("1.1.0")
		k := e.campaign(f, window("11:00", "13:00"))
		late, paused, silent := e.device("late", "1.0.0"), e.device("paused", "1.0.0"), e.device("silent", "1.0.0")
		requireWaiting := func(d *ent.Device) {
			r := e.record(d, f)
			require.Equal(t, otarecord.StatusPending, r.Status, d.DeviceKey)
			require.Zero(t, r.Attempts, d.DeviceKey)
			require.Zero(t, r.Failures, d.DeviceKey)
		}
		// Offered inside the window and silent for a whole attempt: a failure.
		require.NotNil(t, e.checkIn(silent, "1.0.0"))
		e.clock.add(59 * time.Minute)
		require.NotNil(t, e.checkIn(late, "1.0.0")) // 12:59
		e.clock.add(2 * time.Minute)
		e.sweep()
		require.Equal(t, otarecord.StatusFailed, e.record(silent, f).Status)
		require.Equal(t, codeNoReturn, e.record(silent, f).Error)
		e.clock.add(time.Hour)
		e.sweep()
		requireWaiting(late)

		e.clock.add(21 * time.Hour) // 12:01 the next day
		require.NotNil(t, e.checkIn(paused, "1.0.0"))
		_, err := e.s.PauseCampaign(e.ctx, k.ID)
		require.NoError(t, err)
		e.clock.add(61 * time.Minute)
		e.sweep()
		requireWaiting(paused)
	})
}

// A restart that waits does not hide that the link stopped being enough.
func TestRestartPendingOnAPlaintextLink(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		f := e.release("1.1.0")
		e.campaign(f, func(c *CampaignSpec) { c.Restart = true })
		d := e.device("d1", "1.0.0")
		yes, err := e.s.Restart(e.ctx, d.ID, true)
		require.NoError(t, err)
		require.True(t, yes)
		yes, err = e.s.Restart(e.ctx, d.ID, false)
		require.NoError(t, err)
		require.False(t, yes)
		require.Equal(t, Insecure, e.record(d, f).Error)
	})
}

func TestProgressCountsUnusableAddress(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st, func(o *Options) { o.PublicURL = "http://127.0.0.1:8080" })
		k := e.campaign(e.release("1.1.0"))
		require.Nil(t, e.checkIn(e.device("d1", "1.0.0"), "1.0.0"))
		p, err := e.s.Progress(e.ctx, k.ID)
		require.NoError(t, err)
		require.Equal(t, 1, p.Unusable)
		require.Zero(t, p.Insecure)
		require.Zero(t, p.Tried)
	})
}

// Whenever the read-only look says that there is nothing to do, the transaction
// that it saves would have changed nothing.
func TestQuietAgreesWithTheTransaction(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		f := e.release("1.1.0")
		k := e.campaign(f)
		rng := rand.New(rand.NewPCG(1, 2))
		of := func(values ...string) string { return values[rng.IntN(len(values))] }
		maybe := func() bool { return rng.IntN(2) == 0 }
		c := e.store.Client(e.ctx)
		quiets := 0
		for i := range 1500 {
			// A campaign that runs or not, inside its window or not.
			status := otacampaign.Status(of("running", "running", "running", "paused"))
			from := of("", "", "11:00", "14:00")
			to := map[string]string{"": "", "11:00": "13:00", "14:00": "15:00"}[from]
			require.NoError(t, c.OTACampaign.UpdateOneID(k.ID).SetStatus(status).SetRestart(maybe()).
				SetReinstall(rng.IntN(4) == 0).SetWindowStart(from).SetWindowEnd(to).SetTimezone("UTC").Exec(e.ctx))
			e.s.o.PublicURL = of("https://node.test", "https://node.test", "http://127.0.0.1:8080")
			d := e.device(fmt.Sprintf("d%d", i), of("1.0.0", "1.0.0", "1.1.0", "1.2.0", "dirty"))
			if rng.IntN(8) == 0 {
				require.NoError(t, c.Device.UpdateOneID(d.ID).SetStatus("disabled").Exec(e.ctx))
			}
			if rng.IntN(4) != 0 {
				state := otarecord.Status(of("pending", "pending", "pending", "offered", "failed", "cancelled"))
				u := c.OTARecord.Create().SetDeviceID(d.ID).SetFirmwareID(f.ID).SetCampaignID(k.ID).
					SetSource(otarecord.Source(of("campaign", "campaign", "operator"))).SetStatus(state).
					SetOpen(state == "pending" || state == "offered").SetForce(rng.IntN(4) == 0).
					SetFromVersion(of("1.0.0", "1.1.0")).SetToVersion("1.1.0").SetAttempts(rng.IntN(3)).
					SetError(of("", Insecure, UnusableAddress, codeNotDownloaded, codeNoReturn, codeSuperseded))
				if maybe() {
					u.SetRestartedAt(e.clock.now()).SetAwaitingRestart(state == "pending" && maybe()) // closing clears it
				}
				require.NoError(t, u.Exec(e.ctx))
			}
			records := func() string {
				rows, err := c.OTARecord.Query().Where(otarecord.DeviceID(d.ID)).Order(otarecord.ByID()).All(e.ctx)
				require.NoError(t, err)
				out := ""
				for _, r := range rows {
					r.UpdatedAt = time.Time{}
					out += r.String() + "\n"
				}
				return out
			}
			encrypted, resend, kind := rng.IntN(3) != 0, maybe(), rng.IntN(3)
			seen := Seen{Version: d.FirmwareVersion, Board: "b1", Encrypted: encrypted}
			p := []probe{{seen: &seen}, {restart: true, encrypted: encrypted}, {resend: resend, encrypted: encrypted}}[kind]
			quiet, err := e.s.quiet(e.ctx, d.ID, p)
			require.NoError(t, err)
			if !quiet {
				continue
			}
			quiets++
			before := records()
			e.s.loud = true
			switch kind {
			case 0:
				_, err = e.s.CheckIn(e.ctx, d.ID, seen)
			case 1:
				_, err = e.s.Restart(e.ctx, d.ID, encrypted)
			default:
				_, err = e.s.Offers(e.ctx, d.ID, resend, encrypted)
			}
			e.s.loud = false
			require.NoError(t, err)
			require.Equal(t, before, records(), "case %d, kind %d, %+v", i, kind, p)
		}
		require.Greater(t, quiets, 250, "the states are not interesting enough")
	})
}
