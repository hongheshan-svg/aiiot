package push

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	channel "github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/alarm"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushdelivery"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushevent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// noon in Shanghai, later than anything the fixtures are made at.
var noon = time.Date(2030, 3, 10, 4, 0, 0, 0, time.UTC)

type sent struct {
	token string
	channel.Message
}

type recorder struct {
	mu   sync.Mutex
	got  []sent
	next map[string][]channel.Result // by token
}

func (r *recorder) Send(_ context.Context, m channel.Message) channel.Result {
	r.mu.Lock()
	defer r.mu.Unlock()
	if q := r.next[m.Token]; len(q) > 0 {
		r.next[m.Token] = q[1:]
		if q[0].Status != channel.Sent {
			return q[0]
		}
	}
	r.got = append(r.got, sent{m.Token, m})
	return channel.Result{Status: channel.Sent}
}

func (r *recorder) take() []sent {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.got
	r.got = nil
	slices.SortStableFunc(out, func(a, b sent) int {
		if a.token < b.token {
			return -1
		}
		if a.token > b.token {
			return 1
		}
		return 0
	})
	return out
}

func tokens(all []sent) []string {
	out := []string{}
	for _, s := range all {
		out = append(out, s.token)
	}
	return out
}

type world struct {
	t       *testing.T
	s       *store.Store
	ctx     context.Context
	svc     *Service
	out     *recorder
	mu      sync.Mutex
	now     time.Time
	missing map[string]bool // channels that are not set up

	product      uuid.UUID
	device       *ent.Device
	owner, other *ent.EndUser
}

func newWorld(t *testing.T, s *store.Store, change ...func(*config.Push)) *world {
	t.Helper()
	w := &world{t: t, s: s, ctx: storetest.Tenant(t, s), now: noon, missing: map[string]bool{},
		out: &recorder{next: map[string][]channel.Result{}}}
	cfg := config.DefaultPush()
	for _, f := range change {
		f(&cfg)
	}
	var err error
	w.svc, err = New(s, Options{Config: cfg, Devices: device.New(s, nil, device.Options{}),
		Now: func() time.Time { w.mu.Lock(); defer w.mu.Unlock(); return w.now },
		Senders: func(_ context.Context, name string) (channel.Sender, error) {
			if w.missing[name] {
				return nil, nil
			}
			return w.out, nil
		}})
	require.NoError(t, err)
	c := s.Client(w.ctx)
	p := c.Product.Create().SetKey(uuid.NewString()).SetName("Meter").SetCategory("generic").SetProtocol("mqtt-thing").
		SaveX(w.ctx)
	w.product = p.ID
	w.device = w.newDevice("Pump room", nil)
	w.owner, w.other = w.user("owner"), w.user("member")
	w.bind(w.owner, w.device, devicebinding.RoleOwner)
	w.bind(w.other, w.device, devicebinding.RoleMember)
	w.phone(w.owner, "owner-token", "zh-CN")
	w.phone(w.other, "member-token", "en")
	return w
}

func (w *world) newDevice(name string, parent *ent.Device) *ent.Device {
	q := w.s.Client(w.ctx).Device.Create().SetProductID(w.product).SetDeviceKey(uuid.NewString()).SetStatus("active").SetName(name)
	if parent != nil {
		q.SetParentID(parent.ID).SetAddress(uuid.NewString()[:8])
	}
	return q.SaveX(w.ctx)
}

func (w *world) user(name string) *ent.EndUser {
	return w.s.Client(w.ctx).EndUser.Create().SetEmail(name + "-" + uuid.NewString() + "@example.com").SaveX(w.ctx)
}

func (w *world) bind(u *ent.EndUser, d *ent.Device, role devicebinding.Role) {
	w.s.Client(w.ctx).DeviceBinding.Create().SetUserID(u.ID).SetDeviceID(d.ID).SetRole(role).SaveX(w.ctx)
}

// session stores a sign-in of a user and returns its id.
func (w *world) session(u *ent.EndUser) uuid.UUID {
	id := uuid.New()
	w.s.Client(w.ctx).RefreshToken.Create().SetTokenHash(uuid.NewString()).SetFamilyID(id).SetUserID(u.ID).
		SetExpiresAt(noon.AddDate(5, 0, 0)).SaveX(w.ctx)
	return id
}

func (w *world) phone(u *ent.EndUser, token, locale string) Phone {
	w.t.Helper()
	p, err := w.svc.Register(w.ctx, u.ID, w.session(u), Phone{InstallationID: "install-" + token, Platform: "android",
		Channel: "fcm", Token: token, Locale: locale, Timezone: "Asia/Shanghai"})
	require.NoError(w.t, err)
	require.Empty(w.t, p.Token)
	return p
}

// raise raises an alarm as telemetry does, with its event.
func (w *world) raise(d *ent.Device, property string, severity alarm.Severity) *ent.Alarm {
	c := w.s.Client(w.ctx)
	a := c.Alarm.Create().SetDeviceID(d.ID).SetProperty(property).SetSeverity(severity).SetFirstAt(w.now).
		SetRaisedAt(w.now).SetLastAt(w.now).SetValue(12345).SaveX(w.ctx)
	c.PushEvent.Create().SetAlarmID(a.ID).SetStage(pushevent.StageFirst).SetDueAt(w.now).ExecX(w.ctx)
	return a
}

func (w *world) clear(a *ent.Alarm) {
	w.s.Client(w.ctx).Alarm.UpdateOneID(a.ID).SetActive(false).SetClearedAt(w.now).ExecX(w.ctx)
}

func (w *world) ack(a *ent.Alarm) {
	w.s.Client(w.ctx).Alarm.UpdateOneID(a.ID).SetAcknowledgedAt(w.now).ExecX(w.ctx)
}

// pass lets time go by and dispatches.
func (w *world) pass(d time.Duration) []sent {
	w.t.Helper()
	w.mu.Lock()
	w.now = w.now.Add(d)
	w.mu.Unlock()
	require.NoError(w.t, w.svc.Dispatch(context.Background()))
	return w.out.take()
}

// soon dispatches, lets the merge window go by and dispatches again.
func (w *world) soon() []sent {
	w.t.Helper()
	first := w.pass(0)
	return append(first, w.pass(w.svc.cfg.MergeWindow)...)
}

func (w *world) counts(a *ent.Alarm) Counts {
	got, err := Status(w.ctx, w.s, []uuid.UUID{a.ID})
	require.NoError(w.t, err)
	return got[a.ID]
}

func TestCriticalIsRepeatedOnceToAll(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		a := w.raise(w.device, "voltage", alarm.SeverityCritical)
		got := w.soon()
		require.Equal(t, []string{"owner-token"}, tokens(got))
		require.Equal(t, "严重告警", got[0].Title)
		require.Equal(t, "Pump room 有一条告警", got[0].Body)
		require.Equal(t, map[string]string{"kind": "alarm", "alarm_id": a.ID.String(), "device_id": w.device.ID.String()}, got[0].Data)
		require.NotContains(t, got[0].Body+got[0].Title, "12345", "no values")
		require.Equal(t, Counts{Sent: 1}, w.counts(a))

		require.Empty(t, w.pass(14*time.Minute))
		w.pass(time.Minute)
		got = w.pass(w.svc.cfg.MergeWindow)
		require.Equal(t, []string{"member-token", "owner-token"}, tokens(got))
		require.Equal(t, "Critical alarm not acknowledged", got[0].Title)
		require.Equal(t, "alarm_repeat", got[0].Data["kind"])
		require.Empty(t, w.pass(time.Hour), "once")
		require.Equal(t, Counts{Sent: 2}, w.counts(a))
	})
}

func TestNotSent(t *testing.T) {
	for name, tc := range map[string]struct {
		severity alarm.Severity
		do       func(w *world, a *ent.Alarm)
	}{
		"cleared":      {"warning", func(w *world, a *ent.Alarm) { w.clear(a) }},
		"acknowledged": {"critical", func(w *world, a *ent.Alarm) { w.ack(a) }},
		"disabled account": {"warning", func(w *world, _ *ent.Alarm) {
			w.s.Client(w.ctx).EndUser.Update().Where(enduser.ID(w.owner.ID)).SetStatus(enduser.StatusDisabled).ExecX(w.ctx)
		}},
		"signed out": {"warning", func(w *world, _ *ent.Alarm) {
			w.s.Client(w.ctx).RefreshToken.Update().SetRevokedAt(w.now).ExecX(w.ctx)
		}},
		"changed hands": {"warning", func(w *world, _ *ent.Alarm) {
			r := device.New(w.s, nil, device.Options{})
			_, err := r.Unbind(w.ctx, w.owner.ID, w.device.ID)
			require.NoError(w.t, err)
			w.bind(w.user("next"), w.device, devicebinding.RoleOwner)
		}},
		"new owner gets nothing old": {"warning", func(w *world, _ *ent.Alarm) {
			w.s.Client(w.ctx).DeviceBinding.Delete().ExecX(w.ctx)
			next := w.user("next")
			w.bind(next, w.device, devicebinding.RoleOwner)
			w.phone(next, "next-token", "en")
			w.s.Client(w.ctx).Device.UpdateOneID(w.device.ID).SetHeldSince(w.now.Add(time.Second)).ExecX(w.ctx)
		}},
		"muted": {"critical", func(w *world, _ *ent.Alarm) { require.NoError(w.t, w.svc.Mute(w.ctx, w.owner.ID, w.device.ID, true)) }},
		"switched off": {"critical", func(w *world, _ *ent.Alarm) {
			off := false
			_, err := w.svc.SetPreferences(w.ctx, w.owner.ID, Change{Enabled: &off})
			require.NoError(w.t, err)
		}},
		"below the chosen severity": {"warning", func(w *world, _ *ent.Alarm) {
			least := "critical"
			_, err := w.svc.SetPreferences(w.ctx, w.owner.ID, Change{MinSeverity: &least})
			require.NoError(w.t, err)
		}},
		"too old": {"critical", func(w *world, _ *ent.Alarm) { w.now = w.now.Add(25 * time.Hour) }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, storetest.New(t))
			a := w.raise(w.device, "voltage", tc.severity)
			// Before anything is resolved, and between that and the sending.
			require.Empty(t, w.pass(0))
			tc.do(w, a)
			require.Empty(t, w.pass(w.svc.cfg.MergeWindow))
		})
	}
}

func TestQuietHoursAreSummedUp(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		w.now = noon.Add(11 * time.Hour) // 23:00 there
		a := w.raise(w.device, "a", alarm.SeverityWarning)
		b := w.raise(w.device, "b", alarm.SeverityWarning)
		c := w.raise(w.device, "c", alarm.SeverityInfo)
		cleared := w.raise(w.device, "d", alarm.SeverityWarning)
		require.Empty(t, w.soon())
		require.Equal(t, Counts{Waiting: 1}, w.counts(a))
		urgent := w.raise(w.device, "e", alarm.SeverityCritical)
		got := w.soon()
		require.Equal(t, []string{"owner-token"}, tokens(got))
		require.Equal(t, urgent.ID.String(), got[0].Data["alarm_id"])
		w.ack(urgent)

		w.clear(cleared)
		w.ack(c)
		require.Empty(t, w.pass(8*time.Hour), "07:00")
		got = w.pass(time.Hour)
		require.Equal(t, []string{"owner-token"}, tokens(got))
		require.Equal(t, map[string]string{"kind": "alarm_summary"}, got[0].Data)
		require.Equal(t, "还有 2 条告警未处理", got[0].Body)
		require.Equal(t, "免打扰时段的告警", got[0].Title)
		require.Empty(t, w.pass(time.Hour))
		require.Equal(t, Counts{Sent: 1}, w.counts(b))
	})
}

func TestOneGatewayGivesOnePush(t *testing.T) {
	w := newWorld(t, storetest.New(t))
	w.raise(w.newDevice("Meter 1", w.device), "a", alarm.SeverityWarning)
	worst := w.raise(w.newDevice("Meter 2", w.device), "a", alarm.SeverityCritical)
	w.raise(w.device, "a", alarm.SeverityWarning)
	got := w.soon()
	require.Len(t, got, 1)
	require.Equal(t, "Pump room 有 3 条告警", got[0].Body)
	require.Equal(t, map[string]string{"kind": "alarm_group", "alarm_id": worst.ID.String(), "device_id": w.device.ID.String()}, got[0].Data)
}

func TestTheSameConditionWaitsOutTheWindow(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		for i := range 3 {
			a := w.raise(w.device, "voltage", alarm.SeverityWarning)
			got := w.soon()
			require.Equal(t, i == 0, len(got) == 1, "flapping pushes once")
			w.clear(a)
		}
		require.Empty(t, w.pass(time.Hour), "what cleared while it waited is not sent")

		first := w.raise(w.device, "current", alarm.SeverityCritical)
		require.Len(t, w.soon(), 1, "the first always goes")
		w.clear(first)
		again := w.raise(w.device, "current", alarm.SeverityCritical)
		require.Empty(t, w.soon())
		require.Empty(t, w.pass(20*time.Minute))
		got := w.pass(10 * time.Minute)
		require.Contains(t, tokens(got), "owner-token", "still going on when the window ends")
		for _, m := range got {
			require.Equal(t, again.ID.String(), m.Data["alarm_id"])
		}
	})
}

func TestTheHourIsCapped(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, func(c *config.Push) { c.HourlyCap = 2 })
		for i := range 2 {
			w.raise(w.newDevice(fmt.Sprint("d", i), nil), "a", alarm.SeverityWarning)
		}
		for _, d := range w.s.Client(w.ctx).Device.Query().AllX(w.ctx) {
			if d.ID != w.device.ID {
				w.bind(w.owner, d, devicebinding.RoleOwner)
			}
		}
		require.Len(t, w.soon(), 2)
		for i := range 3 {
			d := w.newDevice(fmt.Sprint("e", i), nil)
			w.bind(w.owner, d, devicebinding.RoleOwner)
			w.raise(d, "a", alarm.SeverityWarning)
		}
		require.Empty(t, w.soon())
		d := w.newDevice("fire", nil)
		w.bind(w.owner, d, devicebinding.RoleOwner)
		w.raise(d, "a", alarm.SeverityCritical)
		require.Len(t, w.soon(), 1, "a critical alarm is not held back")
		got := w.pass(time.Hour)
		var merged []sent
		for _, m := range got {
			if m.Data["kind"] == "alarm_summary" {
				merged = append(merged, m)
			}
		}
		require.Len(t, merged, 1)
		require.Equal(t, "还有 3 条告警未处理", merged[0].Body)
	})
}

func TestFailures(t *testing.T) {
	retry := channel.Result{Status: channel.Retry}
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, func(c *config.Push) { c.MaxAttempts = 3 })
		w.phone(w.owner, "second-token", "zh")
		w.out.next["second-token"] = []channel.Result{{Status: channel.Retry, RetryAfter: 10 * time.Minute}}
		a := w.raise(w.device, "a", alarm.SeverityWarning)
		require.Equal(t, []string{"owner-token"}, tokens(w.soon()))
		require.Empty(t, w.pass(9*time.Minute), "as long as the channel asked")
		require.Equal(t, []string{"second-token"}, tokens(w.pass(time.Minute)), "and not the first again")
		require.Equal(t, Counts{Sent: 1}, w.counts(a))

		// Tries end.
		w.clear(a)
		w.out.next["owner-token"] = []channel.Result{retry, retry, retry}
		w.out.next["second-token"] = []channel.Result{retry, retry, retry}
		b := w.raise(w.device, "b", alarm.SeverityWarning)
		require.Empty(t, w.soon())
		require.Equal(t, Counts{Waiting: 1}, w.counts(b))
		require.Empty(t, w.pass(time.Minute))
		require.Empty(t, w.pass(2*time.Minute))
		require.Empty(t, w.pass(time.Hour))
		require.Equal(t, Counts{Failed: 1}, w.counts(b))

		// A token that is of no use is forgotten.
		w.out.next["second-token"] = []channel.Result{{Status: channel.InvalidToken}}
		w.raise(w.device, "c", alarm.SeverityWarning)
		require.Equal(t, []string{"owner-token"}, tokens(w.soon()))
		require.Equal(t, 2, w.s.Client(w.ctx).PushPhone.Query().CountX(w.ctx))

		w.missing["fcm"] = true
		d := w.raise(w.device, "d", alarm.SeverityWarning)
		require.Empty(t, w.soon())
		require.Equal(t, Counts{Failed: 1}, w.counts(d))
	})
}

func TestManyWorkersSendOnce(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		for i := range 5 {
			w.raise(w.device, fmt.Sprint("p", i), alarm.SeverityCritical)
		}
		var wg sync.WaitGroup
		race := func() []sent {
			for range 6 {
				wg.Go(func() {
					// A worker that loses a race reports it and leaves the
					// rest to the next pass.
					_ = w.svc.Dispatch(context.Background())
				})
			}
			wg.Wait()
			return w.out.take()
		}
		got := race()
		w.now = w.now.Add(w.svc.cfg.MergeWindow)
		got = append(got, race()...)
		got = append(got, w.pass(time.Second)...)
		require.Len(t, got, 1)
		require.Equal(t, "Pump room 有 5 条告警", got[0].Body)
		require.Equal(t, 5, w.s.Client(w.ctx).PushDelivery.Query().Where(pushdelivery.StatusEQ(pushdelivery.StatusSent)).CountX(w.ctx))
	})
}

func TestPhones(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, func(c *config.Push) { c.MaxPhones = 2 })
		phones := func() map[string]uuid.UUID {
			out := map[string]uuid.UUID{}
			for _, p := range w.s.Client(w.ctx).PushPhone.Query().AllX(w.ctx) {
				out[p.Token] = p.UserID
			}
			return out
		}
		// The same token under another account moves.
		w.phone(w.other, "owner-token", "en")
		require.Equal(t, map[string]uuid.UUID{"owner-token": w.other.ID, "member-token": w.other.ID}, phones())
		// A third one pushes out the oldest.
		w.now = w.now.Add(time.Minute)
		w.phone(w.other, "third-token", "en")
		require.Len(t, phones(), 2)
		require.Contains(t, phones(), "third-token")
		require.NoError(t, w.svc.Remove(w.ctx, w.owner.ID, "install-third-token"))
		require.Len(t, phones(), 2, "not another's")
		require.NoError(t, w.svc.Remove(w.ctx, w.other.ID, "install-third-token"))
		require.Len(t, phones(), 1)

		_, err := w.svc.Register(w.ctx, w.other.ID, uuid.New(), Phone{InstallationID: "x", Platform: "android",
			Channel: "apns", Token: "", Locale: "zh_CN", Timezone: "Local"})
		require.Equal(t, Invalid{"installation_id", "channel", "token", "locale", "timezone"}, err)

		w.s.Client(w.ctx).RefreshToken.Update().SetRevokedAt(w.now).ExecX(w.ctx)
		w.now = w.now.Add(time.Hour)
		require.NoError(t, w.svc.Clean(context.Background()))
		require.Empty(t, phones())

		gone := w.user("gone")
		w.s.Client(w.ctx).EndUser.Update().Where(enduser.ID(gone.ID)).SetStatus(enduser.StatusDeleted).ExecX(w.ctx)
		_, err = w.svc.Register(w.ctx, gone.ID, uuid.New(), Phone{InstallationID: "installation", Platform: "ios",
			Channel: "apns", Token: "t", Locale: "en", Timezone: "UTC"})
		require.ErrorIs(t, err, iam.ErrTokenInvalid)
	})
}
