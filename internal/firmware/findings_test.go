package firmware

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otacampaign"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otarecord"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// A start that races a withdrawal leaves nothing open on the withdrawn file.
func TestStartRacesWithdraw(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		for i := range 30 {
			f := e.release(fmt.Sprintf("1.%d.0", i+1))
			d := e.device(fmt.Sprintf("d%d", i), "1.0.0")
			var wg sync.WaitGroup
			wg.Go(func() { _, _ = e.s.Start(e.ctx, d.ID, Request{FirmwareID: f.ID}) })
			wg.Go(func() {
				_, err := e.s.Withdraw(e.ctx, f.ID)
				require.NoError(t, err)
			})
			wg.Wait()
			open, err := e.store.Client(e.ctx).OTARecord.Query().
				Where(otarecord.DeviceID(d.ID), otarecord.Open(true)).Count(e.ctx)
			require.NoError(t, err)
			require.Zero(t, open, "round %d", i)
		}
	})
}

// A paused campaign, or one outside its window, neither offers again nor lets
// the file be had.
func TestPausedCampaignGivesNothing(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		e.product = e.newProduct("push", "tell")
		f := e.release("1.1.0")
		k := e.campaign(f, func(s *CampaignSpec) { s.WindowStart, s.WindowEnd, s.Timezone = "11:00", "12:30", "UTC" })
		d := e.device("d1", "1.0.0")
		offers := func() []Offer {
			o, err := e.s.Offers(e.ctx, d.ID, true, true)
			require.NoError(t, err)
			return o
		}
		stopped := func(stop, goOn func()) {
			o := offers()
			require.Len(t, o, 1)
			stop()
			require.Empty(t, offers(), "offered again")
			status, _ := e.get(&o[0], http.MethodGet)
			require.Equal(t, http.StatusNotFound, status, "downloaded")
			r := e.record(d, f)
			require.Equal(t, otarecord.StatusPending, r.Status)
			require.Zero(t, r.Attempts, "a stopped offer is no attempt")
			goOn()
		}
		stopped(func() {
			_, err := e.s.PauseCampaign(e.ctx, k.ID)
			require.NoError(t, err)
		}, func() {
			_, err := e.s.ResumeCampaign(e.ctx, k.ID)
			require.NoError(t, err)
		})
		stopped(func() { e.clock.add(40 * time.Minute) }, func() { e.clock.add(-40 * time.Minute) })
		require.Len(t, offers(), 1)
	})
}

// A reinstallation succeeds only if the device says so; a whole download that
// ends in the old version number proves nothing.
func TestReinstallNeedsProof(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		f := e.release("1.1.0")
		k := e.campaign(f, func(s *CampaignSpec) { s.Reinstall = true })
		d := e.device("d1", "1.1.0")
		last := fmt.Sprintf("bytes=%d-", f.Size-1)
		for _, part := range []string{"bytes=0-0", last} {
			o := e.checkIn(d, "1.1.0")
			require.NotNil(t, o)
			status, _ := e.get(o, http.MethodGet, "Range", part)
			require.Equal(t, http.StatusPartialContent, status)
		}
		e.checkIn(d, "1.1.0")
		require.NotEqual(t, otarecord.StatusSucceeded, e.record(d, f).Status)
		require.NotEqual(t, "unverified", string(e.record(d, f).Status), "parts are no download")

		// Resumed to the end, the download is whole.
		d2 := e.device("d2", "1.1.0")
		o := e.checkIn(d2, "1.1.0")
		e.get(o, http.MethodGet, "Range", "bytes=0-9")
		e.get(o, http.MethodGet, "Range", "bytes=10-")
		require.Nil(t, e.checkIn(d2, "1.1.0"))
		require.Equal(t, "unverified", string(e.record(d2, f).Status))
		p, err := e.s.Progress(e.ctx, k.ID)
		require.NoError(t, err)
		require.Zero(t, p.ByStatus["succeeded"])
		require.Equal(t, p.Failed+1, p.Tried, "unverified is tried, and no failure")

		// A device that reports is believed.
		e.product = e.newProduct("push", "tell")
		f2 := e.release("1.1.0")
		e.campaign(f2, func(s *CampaignSpec) { s.Reinstall = true })
		for _, says := range []bool{true, false} {
			d := e.device(fmt.Sprint("p", says), "1.1.0")
			offers, err := e.s.Offers(e.ctx, d.ID, true, true)
			require.NoError(t, err)
			require.Len(t, offers, 1)
			e.get(&offers[0], http.MethodGet)
			require.NoError(t, e.s.Connected(e.ctx, d.ID, Seen{Version: "1.1.0"}))
			require.Equal(t, otarecord.StatusDownloading, e.record(d, f2).Status, "it may still report")
			if says {
				require.NoError(t, e.s.Report(e.ctx, d.ID, core.OTAStatus{Version: "1.1.0", State: core.OTASucceeded}))
				require.Equal(t, otarecord.StatusSucceeded, e.record(d, f2).Status)
				continue
			}
			e.clock.add(2 * time.Hour)
			_, err = e.s.Sweep(tenancy.Bypass(e.ctx, tenancy.Background))
			require.NoError(t, err)
			require.Equal(t, "unverified", string(e.record(d, f2).Status))
		}
	})
}

// The failure rate is looked at after successes too.
func TestPausesWhenTheLastResultIsASuccess(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st, func(o *Options) { o.Attempts = 1 })
		f := e.release("1.1.0")
		k := e.campaign(f)
		for i := range 10 {
			d := e.device(fmt.Sprintf("d%d", i), "1.0.0")
			require.NotNil(t, e.checkIn(d, "1.0.0"), "device %d", i)
			if i < 9 {
				require.Nil(t, e.checkIn(d, "1.0.0"))
				continue
			}
			e.checkIn(d, "1.1.0")
		}
		got, err := e.s.Campaign(e.ctx, k.ID)
		require.NoError(t, err)
		require.Equal(t, otacampaign.StatusPaused, got.Status)
	})
}

// Nothing goes to a device whose version cannot be read.
func TestUnreadableVersionGetsNothing(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		f := e.release("1.1.0")
		waiting := e.device("d1", "1.0.0")
		_, err := e.s.Start(e.ctx, waiting.ID, Request{FirmwareID: f.ID})
		require.NoError(t, err)
		require.Nil(t, e.checkIn(waiting, "dev-build"))
		_, err = e.s.Start(e.ctx, e.device("d2", "dev-build").ID, Request{FirmwareID: f.ID, Reinstall: true})
		require.Error(t, err)
		e.campaign(f, func(s *CampaignSpec) { s.Reinstall = true })
		require.Nil(t, e.checkIn(e.device("d3", "dev-build"), "dev-build"))
	})
}

// A link is HTTPS, and not this machine, unless the product allows plaintext.
func TestDownloadAddress(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st, func(o *Options) { o.PublicURL = "http://127.0.0.1:8080" })
		f := e.release("1.1.0")
		e.campaign(f)
		d := e.device("d1", "1.0.0")
		for _, base := range []string{"", "http://node.test", "https://localhost:8443", "https://"} {
			o, err := e.s.CheckIn(e.ctx, d.ID, Seen{Version: "1.0.0", Board: "b1", Encrypted: true, Base: base})
			require.NoError(t, err)
			require.Nil(t, o, "base %q", base)
			require.Equal(t, UnusableAddress, e.record(d, f).Error)
		}
		none, err := e.s.Offers(e.ctx, d.ID, true, true)
		require.NoError(t, err)
		require.Empty(t, none)
		o, err := e.s.CheckIn(e.ctx, d.ID, Seen{Version: "1.0.0", Board: "b1", Encrypted: true, Base: "https://node.test"})
		require.NoError(t, err)
		require.NotNil(t, o)
		require.True(t, strings.HasPrefix(o.URL(""), "https://node.test/"), o.URL(""))
		require.Empty(t, e.record(d, f).Error)
	})
}

func TestVersionsHaveOneForm(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		require.Equal(t, "1.1.0", e.release("1.01.0").Version)
		file, err := e.s.Spool(strings.NewReader("another image"))
		require.NoError(t, err)
		defer file.Close()
		_, err = e.s.Upload(e.ctx, Spec{ProductID: e.product.ID, Version: "1.1.00", Kind: KindBinary}, file)
		require.ErrorIs(t, err, ErrExists)
	})
}

func TestDisabledDeviceCannotDownload(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		e.campaign(e.release("1.1.0"))
		d := e.device("d1", "1.0.0")
		o := e.checkIn(d, "1.0.0")
		require.NoError(t, e.store.Client(e.ctx).Device.UpdateOneID(d.ID).SetStatus("disabled").Exec(e.ctx))
		status, _ := e.get(o, http.MethodGet)
		require.Equal(t, http.StatusNotFound, status)
	})
}

// A check-in that changes nothing writes nothing, although a campaign runs.
func TestCheckInsReadOnly(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		f := e.release("1.1.0")
		e.campaign(f)
		transactions := func(what func()) int64 {
			before := e.s.txs.Load()
			what()
			return e.s.txs.Load() - before
		}
		current := e.device("current", "1.1.0")
		require.Zero(t, transactions(func() {
			for range 10 {
				require.Nil(t, e.checkIn(current, "1.1.0"))
			}
		}))
		d := e.device("d1", "1.0.0")
		require.EqualValues(t, 1, transactions(func() { require.NotNil(t, e.checkIn(d, "1.0.0")) }))
		e.checkIn(d, "1.1.0")
		require.Zero(t, transactions(func() {
			e.checkIn(d, "1.1.0")
			_, err := e.s.Restart(e.ctx, d.ID, true)
			require.NoError(t, err)
			_, err = e.s.Offers(e.ctx, d.ID, false, true)
			require.NoError(t, err)
		}))
		// Withheld once, and then left alone.
		plain := e.device("plain", "1.0.0")
		check := func() {
			_, err := e.s.CheckIn(e.ctx, plain.ID, Seen{Version: "1.0.0", Board: "b1"})
			require.NoError(t, err)
		}
		require.EqualValues(t, 1, transactions(check))
		require.Zero(t, transactions(func() {
			check()
			check()
		}))
	})
}
