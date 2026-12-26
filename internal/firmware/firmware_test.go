package firmware

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/blob/localblob"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/kv"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/kv/memkv"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otacampaign"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otarecord"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

type clockT struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clockT) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clockT) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type env struct {
	t       *testing.T
	store   *store.Store
	kv      kv.Store
	blob    blob.Store
	ctx     context.Context
	clock   *clockT
	options Options
	s       *Service
	product *ent.Product
}

func newEnv(t *testing.T, st *store.Store, change ...func(*Options)) *env {
	t.Helper()
	b, err := blob.Open(t.Context(), config.Blob{Driver: config.BlobLocal}, blob.Env{
		DataDir: t.TempDir(), PublicURL: "http://node.test", SigningKey: bytes.Repeat([]byte{1}, 32),
	})
	require.NoError(t, err)
	k, err := kv.Open(t.Context(), config.KV{Driver: config.KVMemory}, kv.Env{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = k.Close(); _ = b.Close() })
	e := &env{t: t, store: st, kv: k, blob: b, ctx: storetest.Tenant(t, st),
		clock: &clockT{t: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)}}
	e.options = Options{Secret: bytes.Repeat([]byte{2}, 32), PublicURL: "https://node.test", Now: e.clock.now,
		Support: func(p string) (Support, bool) {
			switch p {
			case "ask":
				return Support{Restart: true, Kinds: []string{KindESP, KindBinary}}, true
			case "tell":
				return Support{Push: true, Kinds: []string{KindESP, KindBinary}}, true
			}
			return Support{}, false
		}}
	for _, f := range change {
		f(&e.options)
	}
	e.s = New(st, k, b, e.options)
	e.product = e.newProduct("p1", "ask")
	return e
}

func (e *env) newProduct(key, protocol string) *ent.Product {
	e.t.Helper()
	p, err := e.store.Client(e.ctx).Product.Create().SetKey(key + "-" + store.NewID().String()[24:]).SetName(key).SetCategory("generic").
		SetProtocol(protocol).Save(e.ctx)
	require.NoError(e.t, err)
	return p
}

func (e *env) device(key, version string) *ent.Device {
	e.t.Helper()
	d, err := e.store.Client(e.ctx).Device.Create().SetProductID(e.product.ID).SetDeviceKey(key).
		SetStatus("active").SetFirmwareVersion(version).SetBoardType("b1").Save(e.ctx)
	require.NoError(e.t, err)
	return d
}

func (e *env) release(version string, change ...func(*Spec)) *ent.Firmware {
	e.t.Helper()
	spec := Spec{ProductID: e.product.ID, Version: version, Kind: KindBinary}
	for _, f := range change {
		f(&spec)
	}
	file, err := e.s.Spool(strings.NewReader("image " + version + spec.BoardType + spec.Component + strings.Repeat("x", 100)))
	require.NoError(e.t, err)
	defer file.Close()
	f, err := e.s.Upload(e.ctx, spec, file)
	require.NoError(e.t, err)
	f, err = e.s.Release(e.ctx, f.ID)
	require.NoError(e.t, err)
	return f
}

func (e *env) campaign(f *ent.Firmware, change ...func(*CampaignSpec)) *ent.OTACampaign {
	e.t.Helper()
	spec := CampaignSpec{FirmwareID: f.ID, Target: "all"}
	for _, c := range change {
		c(&spec)
	}
	k, err := e.s.CreateCampaign(e.ctx, spec)
	require.NoError(e.t, err)
	k, err = e.s.StartCampaign(e.ctx, k.ID)
	require.NoError(e.t, err)
	return k
}

func (e *env) checkIn(d *ent.Device, version string) *Offer {
	e.t.Helper()
	require.NoError(e.t, e.store.Client(e.ctx).Device.UpdateOneID(d.ID).SetFirmwareVersion(version).Exec(e.ctx))
	o, err := e.s.CheckIn(e.ctx, d.ID, Seen{Version: version, Board: "b1", Encrypted: true})
	require.NoError(e.t, err)
	return o
}

func (e *env) record(d *ent.Device, f *ent.Firmware) *ent.OTARecord {
	e.t.Helper()
	r, err := e.store.Client(e.ctx).OTARecord.Query().
		Where(otarecord.DeviceID(d.ID), otarecord.FirmwareID(f.ID)).Only(e.ctx)
	require.NoError(e.t, err)
	return r
}

// get fetches an offer and returns the status and the body.
func (e *env) get(o *Offer, method string, header ...string) (int, []byte) {
	e.t.Helper()
	srv := httptest.NewServer(e.s)
	defer srv.Close()
	req, err := http.NewRequestWithContext(e.t.Context(), method, o.URL(srv.URL), nil)
	require.NoError(e.t, err)
	if len(header) == 2 {
		req.Header.Set(header[0], header[1])
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(e.t, err)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	require.NoError(e.t, err)
	return res.StatusCode, body
}

func TestVersions(t *testing.T) {
	require.True(t, newer("1.10.0", "1.9.9"))
	require.True(t, newer("1.0.1", "1.0"))
	require.False(t, newer("1.0", "1.0"))
	require.False(t, newer("2.0", "abc"), "an unknown present version is never upgraded")
	require.False(t, newer("abc", "1.0"))
}

func TestImages(t *testing.T) {
	head := make([]byte, 400)
	head[0] = 0xE9
	binary.LittleEndian.PutUint16(head[12:], 9)
	binary.LittleEndian.PutUint32(head[32:], 0xABCD5432)
	copy(head[48:], "2.0.0")
	copy(head[80:], "toy")
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		up := func(data []byte, change func(*Spec)) error {
			spec := Spec{ProductID: e.product.ID, Version: "2.0.0", Kind: KindESP}
			change(&spec)
			f, err := e.s.Spool(bytes.NewReader(data))
			require.NoError(t, err)
			defer f.Close()
			_, err = e.s.Upload(e.ctx, spec, f)
			return err
		}
		require.Error(t, up(head, func(s *Spec) { s.Version = "2.0.1" }))
		require.Error(t, up(head, func(s *Spec) { s.Chip = "esp32" }))
		require.Error(t, up(head, func(s *Spec) { s.ProjectName = "other" }))
		require.Error(t, up([]byte("nonsense"), func(*Spec) {}))
		require.NoError(t, up(head, func(*Spec) {}))
		require.ErrorIs(t, up(head, func(*Spec) {}), ErrExists)

		small := newEnv(t, st, func(o *Options) { o.MaxSize = 100 })
		_, err := small.s.Spool(bytes.NewReader(head))
		require.ErrorIs(t, err, ErrTooLarge)
	})
}

func TestWhoGetsWhat(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		d := e.device("d1", "1.0.0")
		f := e.release("1.1.0")

		// Released is available, and not installed unasked.
		require.Nil(t, e.checkIn(d, "1.0.0"))
		state, err := e.s.State(e.ctx, d.ID)
		require.NoError(t, err)
		require.Equal(t, f.ID, state.Available.ID)
		require.False(t, state.Automatic)

		// A campaign installs; neither an older nor the same version.
		e.campaign(f)
		for _, v := range []string{"1.1.0", "1.2.0", "", "dirty"} {
			require.Nil(t, e.checkIn(d, v), v)
		}
		o := e.checkIn(d, "1.0.0")
		require.NotNil(t, o)
		require.Equal(t, "1.1.0", o.Version)
		require.False(t, o.Force)

		// Board and minimum version.
		other := e.release("3.0.0", func(s *Spec) { s.BoardType = "b2" })
		late := e.release("4.0.0", func(s *Spec) { s.MinVersion = "2.0.0" })
		e.campaign(other)
		e.campaign(late)
		d2 := e.device("d2", "1.0.0")
		require.Equal(t, "1.1.0", e.checkIn(d2, "1.0.0").Version)
		d3 := e.device("d3", "2.0.0")
		require.Equal(t, "4.0.0", e.checkIn(d3, "2.0.0").Version)
	})
}

func TestReinstallIsForcedOnce(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		d := e.device("d1", "1.1.0")
		old := e.release("1.0.0")
		_, err := e.s.Start(e.ctx, d.ID, Request{FirmwareID: old.ID})
		require.ErrorIs(t, err, ErrNotNewer)
		_, err = e.s.Start(e.ctx, d.ID, Request{})
		require.ErrorIs(t, err, ErrNothing)
		_, err = e.s.Start(e.ctx, d.ID, Request{FirmwareID: old.ID, Reinstall: true})
		require.NoError(t, err)

		o := e.checkIn(d, "1.1.0")
		require.True(t, o.Force)
		code, _ := e.get(o, http.MethodGet)
		require.Equal(t, http.StatusOK, code)
		require.Nil(t, e.checkIn(d, "1.0.0"), "it arrived")
		require.Equal(t, otarecord.StatusSucceeded, e.record(d, old).Status)
		require.Nil(t, e.checkIn(d, "1.1.0"), "never again, even if it rolls back")

		// A campaign that reinstalls does not either.
		e.campaign(old, func(c *CampaignSpec) { c.Reinstall = true })
		require.Nil(t, e.checkIn(d, "1.0.0"))
		require.Nil(t, e.checkIn(d, "1.1.0"))
	})
}

func TestAttemptsAreBounded(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		for _, fetch := range []bool{false, true} {
			e := newEnv(t, st)
			d := e.device("d1", "1.0.0")
			f := e.release("1.1.0")
			e.campaign(f, func(c *CampaignSpec) { c.Reinstall = true })
			offers := 0
			for range 10 {
				o := e.checkIn(d, "1.0.0")
				if o == nil {
					continue
				}
				offers++
				if fetch {
					e.get(o, http.MethodGet)
				}
			}
			require.Equal(t, 3, offers)
			r := e.record(d, f)
			require.Equal(t, otarecord.StatusFailed, r.Status)
			want := codeNotDownloaded
			if fetch {
				want = codeNotInstalled
			}
			require.Equal(t, want, r.Error)

			// Until somebody starts it anew.
			_, err := e.s.Start(e.ctx, d.ID, Request{FirmwareID: f.ID, Owner: true})
			require.NoError(t, err)
			require.NotNil(t, e.checkIn(d, "1.0.0"))
		}
	})
}

func TestNeverReturns(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		d := e.device("d1", "1.0.0")
		f := e.release("1.1.0")
		_, err := e.s.Start(e.ctx, d.ID, Request{Owner: true})
		require.NoError(t, err)
		require.NotNil(t, e.checkIn(d, "1.0.0"))
		_, err = e.s.Start(e.ctx, d.ID, Request{Owner: true})
		require.ErrorIs(t, err, ErrInProgress)

		all := tenancy.Bypass(t.Context(), tenancy.Background)
		n, err := e.s.Sweep(all)
		require.NoError(t, err)
		require.Zero(t, n)
		e.clock.add(2 * time.Hour)
		n, err = e.s.Sweep(all)
		require.NoError(t, err)
		require.Equal(t, 1, n)
		require.Equal(t, codeNoReturn, e.record(d, f).Error)
		// It turns up after all.
		require.Nil(t, e.checkIn(d, "1.1.0"))
		require.Equal(t, otarecord.StatusSucceeded, e.record(d, f).Status)

		// Never came for it.
		d2 := e.device("d2", "1.0.0")
		_, err = e.s.Start(e.ctx, d2.ID, Request{Owner: true})
		require.NoError(t, err)
		e.clock.add(8 * 24 * time.Hour)
		_, err = e.s.Sweep(all)
		require.NoError(t, err)
		require.Equal(t, codeExpired, e.record(d2, f).Error)
	})
}

func TestRestartOncePerAttempt(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		d := e.device("d1", "1.0.0")
		f := e.release("1.1.0")
		restart := func() bool {
			ok, err := e.s.Restart(e.ctx, d.ID, true)
			require.NoError(t, err)
			return ok
		}
		require.False(t, restart(), "nothing is due")
		k := e.campaign(f)
		require.False(t, restart(), "the campaign does not restart")
		_, err := e.s.EndCampaign(e.ctx, k.ID)
		require.NoError(t, err)

		_, err = e.s.Start(e.ctx, d.ID, Request{Owner: true})
		require.NoError(t, err)
		require.True(t, restart())
		require.False(t, restart())
		require.NotNil(t, e.checkIn(d, "1.0.0"))
		require.False(t, restart(), "offered already")

		// A device told to restart that does not come back.
		d2 := e.device("d2", "1.0.0")
		_, err = e.s.Start(e.ctx, d2.ID, Request{Owner: true})
		require.NoError(t, err)
		ok, err := e.s.Restart(e.ctx, d2.ID, true)
		require.NoError(t, err)
		require.True(t, ok)
		e.clock.add(2 * time.Hour)
		_, err = e.s.Sweep(tenancy.Bypass(t.Context(), tenancy.Background))
		require.NoError(t, err)
		require.Equal(t, codeNoRestart, e.record(d2, f).Error)

		// A campaign that restarts makes the record itself, in its window only.
		e2 := newEnv(t, st)
		d4 := e2.device("d4", "1.0.0")
		g := e2.release("1.1.0")
		e2.campaign(g, func(c *CampaignSpec) {
			c.Restart, c.WindowStart, c.WindowEnd, c.Timezone = true, "13:00", "14:00", "UTC"
		})
		ok, err = e2.s.Restart(e2.ctx, d4.ID, true)
		require.NoError(t, err)
		require.False(t, ok)
		e2.clock.add(time.Hour)
		ok, err = e2.s.Restart(e2.ctx, d4.ID, true)
		require.NoError(t, err)
		require.True(t, ok)
		ok, err = e2.s.Restart(e2.ctx, d4.ID, true)
		require.NoError(t, err)
		require.False(t, ok)
		require.NotNil(t, e2.checkIn(d4, "1.0.0"))
	})
}

func TestCampaignTargets(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		f := e.release("1.1.0")
		var devices []*ent.Device
		for i := range 40 {
			devices = append(devices, e.device(uuid.NewString()[:8]+string(rune('a'+i%26)), "1.0.0"))
		}
		percent := func(p int) func(*CampaignSpec) {
			return func(c *CampaignSpec) { c.Target, c.Percent = "percent", p }
		}
		k := e.campaign(f, percent(0))
		in := func() map[uuid.UUID]bool {
			out := map[uuid.UUID]bool{}
			k, err := e.s.Campaign(e.ctx, k.ID)
			require.NoError(t, err)
			for _, d := range devices {
				if selected(k, d.ID) {
					out[d.ID] = true
				}
			}
			return out
		}
		last := in()
		require.Empty(t, last)
		for _, p := range []int{25, 60, 100} {
			_, err := e.s.UpdateCampaign(e.ctx, k.ID, CampaignChange{Percent: &p})
			require.NoError(t, err)
			now := in()
			for id := range last {
				require.True(t, now[id], "raising only adds")
			}
			last = now
		}
		require.Len(t, last, 40)

		_, err := e.s.PauseCampaign(e.ctx, k.ID)
		require.NoError(t, err)
		require.Nil(t, e.checkIn(devices[0], "1.0.0"))
		_, err = e.s.ResumeCampaign(e.ctx, k.ID)
		require.NoError(t, err)
		require.NotNil(t, e.checkIn(devices[0], "1.0.0"))

		listed := e.release("1.2.0")
		e.campaign(listed, func(c *CampaignSpec) { c.Target, c.DeviceIDs = "devices", []uuid.UUID{devices[1].ID} })
		require.Equal(t, "1.2.0", e.checkIn(devices[1], "1.0.0").Version)
		require.Equal(t, "1.1.0", e.checkIn(devices[2], "1.0.0").Version)
	})
}

func TestWindow(t *testing.T) {
	k := &ent.OTACampaign{WindowStart: "22:00", WindowEnd: "02:00"}
	at := func(h int) time.Time { return time.Date(2026, 1, 1, h, 0, 0, 0, time.UTC) }
	require.True(t, inWindow(k, "UTC", at(23)))
	require.True(t, inWindow(k, "UTC", at(1)))
	require.False(t, inWindow(k, "UTC", at(12)))
	require.True(t, inWindow(k, "Asia/Shanghai", at(15)), "23:00 there")
}

func TestPausesByItsFailures(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		f := e.release("1.1.0")
		minimum, percent := 4, 50
		k := e.campaign(f, func(c *CampaignSpec) { c.FailureMinimum, c.FailurePercent = &minimum, &percent })
		var ds []*ent.Device
		for _, key := range []string{"a", "b", "c", "d", "e"} {
			ds = append(ds, e.device(key, "1.0.0"))
			require.NotNil(t, e.checkIn(ds[len(ds)-1], "1.0.0"))
		}
		status := func() *ent.OTACampaign {
			k, err := e.s.Campaign(e.ctx, k.ID)
			require.NoError(t, err)
			return k
		}
		require.Nil(t, e.checkIn(ds[0], "1.1.0")) // success
		e.checkIn(ds[1], "1.0.0")                 // failed once
		e.checkIn(ds[2], "1.0.0")
		require.Equal(t, otacampaign.StatusRunning, status().Status, "too few tried")
		e.checkIn(ds[3], "1.0.0")
		require.Equal(t, otacampaign.StatusPaused, status().Status)
		require.Equal(t, PauseFailureRate, status().PauseReason)
		require.Nil(t, e.checkIn(e.device("z", "1.0.0"), "1.0.0"))
		p, err := e.s.Progress(e.ctx, k.ID)
		require.NoError(t, err)
		require.Equal(t, 4, p.Tried)
		require.Equal(t, 3, p.Failed)
		require.Equal(t, 3, p.Failures[codeNotDownloaded])

		_, err = e.s.EndCampaign(e.ctx, k.ID)
		require.NoError(t, err)
		require.Equal(t, otarecord.StatusOffered, e.record(ds[1], f).Status, "it is on its way")
		require.Nil(t, e.checkIn(ds[1], "1.0.0"))
		require.Equal(t, otarecord.StatusCancelled, e.record(ds[1], f).Status)
	})
}

func TestReports(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		e.product = e.newProduct("p2", "tell")
		d := e.device("d1", "1.0.0")
		f := e.release("1.1.0")
		_, err := e.s.Start(e.ctx, d.ID, Request{})
		require.NoError(t, err)
		offers := func(resend bool) []Offer {
			o, err := e.s.Offers(e.ctx, d.ID, resend, true)
			require.NoError(t, err)
			return o
		}
		require.Len(t, offers(true), 1)
		require.Empty(t, offers(false))
		require.Len(t, offers(true), 1)
		require.Equal(t, 1, e.record(d, f).Attempts, "a resent offer is no attempt")
		report := func(state core.OTAState) {
			require.NoError(t, e.s.Report(e.ctx, d.ID, core.OTAStatus{Version: "1.1.0", State: state}))
		}
		report(core.OTADownloading)
		require.Equal(t, otarecord.StatusDownloading, e.record(d, f).Status)
		// Connecting anew with the old version is no failure by itself.
		require.NoError(t, e.s.Connected(e.ctx, d.ID, Seen{Version: "1.0.0"}))
		require.Equal(t, otarecord.StatusDownloading, e.record(d, f).Status)
		report(core.OTAFailed)
		require.Equal(t, otarecord.StatusPending, e.record(d, f).Status)
		require.Len(t, offers(false), 1)
		require.NoError(t, e.s.Connected(e.ctx, d.ID, Seen{Version: "1.1.0"}))
		require.Equal(t, otarecord.StatusSucceeded, e.record(d, f).Status)
	})
}

func TestChangeOfHands(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		reg := device.New(st, e.kv, device.Options{})
		f := e.release("1.1.0")
		mine, campaigned := e.device("mine", "1.0.0"), e.device("campaigned", "1.0.0")
		c := st.Client(e.ctx)
		user := c.EndUser.Create().SetPhone("1").SaveX(e.ctx)
		for _, d := range []*ent.Device{mine, campaigned} {
			c.DeviceBinding.Create().SetUserID(user.ID).SetDeviceID(d.ID).SetRole("owner").SaveX(e.ctx)
		}
		_, err := e.s.Start(e.ctx, mine.ID, Request{Owner: true})
		require.NoError(t, err)
		e.campaign(f, func(c *CampaignSpec) { c.Target, c.DeviceIDs = "devices", []uuid.UUID{campaigned.ID} })
		require.NotNil(t, e.checkIn(campaigned, "1.0.0"))
		for _, d := range []*ent.Device{mine, campaigned} {
			_, err := reg.Unbind(e.ctx, user.ID, d.ID)
			require.NoError(t, err)
		}
		require.Equal(t, otarecord.StatusCancelled, e.record(mine, f).Status)
		require.Equal(t, codeChanged, e.record(mine, f).Error)
		require.Equal(t, otarecord.StatusOffered, e.record(campaigned, f).Status)
	})
}

func TestDownload(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st, func(o *Options) { o.MaxDownloads = 1 })
		e.release("1.1.0")
		e.campaign(e.release("1.2.0"))
		d, d2 := e.device("d1", "1.0.0"), e.device("d2", "1.0.0")
		o := e.checkIn(d, "1.0.0")
		require.NotNil(t, o)
		require.Nil(t, e.checkIn(d2, "1.0.0"), "no place: not offered this time")

		code, body := e.get(o, http.MethodHead)
		require.Equal(t, http.StatusOK, code)
		require.Empty(t, body)
		code, body = e.get(o, http.MethodGet)
		require.Equal(t, http.StatusOK, code)
		require.EqualValues(t, o.Size, len(body))
		code, part := e.get(o, http.MethodGet, "Range", "bytes=6-10")
		require.Equal(t, http.StatusPartialContent, code)
		require.Equal(t, body[6:11], part)

		bad := *o
		bad.path = o.path[:len(o.path)-2] + "AA"
		code, _ = e.get(&bad, http.MethodGet)
		require.Equal(t, http.StatusNotFound, code)
		e.clock.add(2 * time.Hour)
		code, _ = e.get(o, http.MethodGet)
		require.Equal(t, http.StatusNotFound, code, "expired")
		require.NotNil(t, e.checkIn(d2, "1.0.0"), "the place is free again")
	})
}

func TestWithdraw(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		d := e.device("d1", "1.0.0")
		f := e.release("1.1.0")
		k := e.campaign(f)
		o := e.checkIn(d, "1.0.0")
		require.NotNil(t, o)
		_, err := e.s.Withdraw(e.ctx, f.ID)
		require.NoError(t, err)
		code, _ := e.get(o, http.MethodGet)
		require.Equal(t, http.StatusNotFound, code)
		require.Nil(t, e.checkIn(d, "1.0.0"))
		require.Equal(t, codeWithdrawn, e.record(d, f).Error)
		got, err := e.s.Campaign(e.ctx, k.ID)
		require.NoError(t, err)
		require.Equal(t, otacampaign.StatusDone, got.Status)
		_, err = e.s.Release(e.ctx, f.ID)
		require.ErrorIs(t, err, ErrState)
	})
}

// Two nodes and whoever changes things at once: whatever the order, nothing is
// open after a withdrawal, and one device has one upgrade.
func TestRaces(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		for range 8 {
			e := newEnv(t, st)
			other := New(st, e.kv, e.blob, e.options)
			f, g := e.release("1.1.0"), e.release("1.2.0")
			k := e.campaign(f)
			d := e.device("d1", "1.0.0")
			var wg sync.WaitGroup
			check := func(s *Service) {
				wg.Go(func() {
					_, err := s.CheckIn(e.ctx, d.ID, Seen{Version: "1.0.0", Board: "b1", Encrypted: true})
					require.NoError(t, err)
				})
			}
			check(e.s)
			check(other)
			wg.Go(func() {
				_, err := e.s.Start(e.ctx, d.ID, Request{FirmwareID: g.ID})
				if err != nil {
					require.ErrorIs(t, err, ErrInProgress)
				}
			})
			wg.Go(func() {
				_, err := other.Withdraw(e.ctx, f.ID)
				require.NoError(t, err)
			})
			wg.Wait()
			c := st.Client(e.ctx)
			require.LessOrEqual(t, c.OTARecord.Query().Where(otarecord.Open(true)).CountX(e.ctx), 1)
			require.Zero(t, c.OTARecord.Query().Where(otarecord.Open(true), otarecord.FirmwareID(f.ID)).CountX(e.ctx))

			// A pause: what was offered before stays, nothing comes after.
			h := e.release("2.0.0")
			k = e.campaign(h)
			d2 := e.device("d2", "1.0.0")
			check(other)
			wg.Go(func() {
				_, err := e.s.CheckIn(e.ctx, d2.ID, Seen{Version: "1.0.0", Board: "b1", Encrypted: true})
				require.NoError(t, err)
			})
			wg.Go(func() {
				_, err := e.s.PauseCampaign(e.ctx, k.ID)
				require.NoError(t, err)
			})
			wg.Wait()
			require.Nil(t, e.checkIn(e.device("d3", "1.0.0"), "1.0.0"))
		}
	})
}

// Installing is control: over an unencrypted link nothing is offered unless the
// product allows it, and that is no failure.
func TestInsecureLink(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		e := newEnv(t, st)
		f := e.release("1.1.0")
		k := e.campaign(f)
		d, other := e.device("d1", "1.0.0"), e.device("d2", "1.0.0")
		plain := Seen{Version: "1.0.0", Board: "b1"}
		for range 5 {
			o, err := e.s.CheckIn(e.ctx, d.ID, plain)
			require.NoError(t, err)
			require.Nil(t, o)
		}
		r := e.record(d, f)
		require.Equal(t, otarecord.StatusPending, r.Status)
		require.Equal(t, Insecure, r.Error)
		require.Zero(t, r.Attempts)
		p, err := e.s.Progress(e.ctx, k.ID)
		require.NoError(t, err)
		require.Equal(t, 1, p.Insecure)
		require.Zero(t, p.Failed)
		require.Zero(t, p.Tried)

		// A restart and a pushed message are withheld alike.
		ok, err := e.s.Restart(e.ctx, other.ID, false)
		require.NoError(t, err)
		require.False(t, ok)
		require.Equal(t, Insecure, e.record(other, f).Error)
		none, err := e.s.Offers(e.ctx, other.ID, true, false)
		require.NoError(t, err)
		require.Empty(t, none)

		// What somebody started waits too, and says why.
		third := e.device("d3", "1.0.0")
		_, err = e.s.Start(e.ctx, third.ID, Request{Owner: true})
		require.NoError(t, err)
		o, err := e.s.CheckIn(e.ctx, third.ID, plain)
		require.NoError(t, err)
		require.Nil(t, o)
		require.Equal(t, Insecure, e.record(third, f).Error)

		// An encrypted link, or the product's consent, lets it through.
		require.NotNil(t, e.checkIn(d, "1.0.0"))
		require.Empty(t, e.record(d, f).Error)
		require.Equal(t, 1, e.record(d, f).Attempts)
		require.NoError(t, st.Client(e.ctx).Product.UpdateOneID(e.product.ID).SetAllowPlaintextControl(true).Exec(e.ctx))
		o, err = e.s.CheckIn(e.ctx, third.ID, plain)
		require.NoError(t, err)
		require.NotNil(t, o)
	})
}
