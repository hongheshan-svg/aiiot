package device_test

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/device/devicetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/activationcode"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

type clock struct {
	mu sync.Mutex
	d  time.Duration
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Add(c.d)
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.d += d
}

type world struct {
	s       *store.Store
	ctx     context.Context
	product uuid.UUID
	clock   *clock
	r       *device.Registry
}

func newWorld(t *testing.T, s *store.Store, o device.Options) *world {
	t.Helper()
	ctx := storetest.Tenant(t, s)
	p := s.Client(ctx).Product.Create().SetKey("p-" + uuid.NewString()).SetName("Toy").
		SetCategory("ai_toy").SetProtocol("xiaozhi").SaveX(ctx)
	c := &clock{}
	o.Now = c.now
	if o.Plugins == nil {
		o.Plugins = devicetest.Permissive{} // most tests do not care
	}
	return &world{s: s, ctx: ctx, product: p.ID, clock: c, r: device.New(s, infratest.NewKV(), o)}
}

func report(key string) device.Report {
	return device.Report{Key: key, ClientID: uuid.NewString(), FirmwareVersion: "2.6.1", BoardType: "b",
		Language: "zh-CN", IP: "192.0.2.1", Source: "192.0.2.1"}
}

func (w *world) checkIn(t *testing.T, r device.Report) device.Status {
	t.Helper()
	st, err := w.r.CheckIn(w.ctx, w.product, r)
	require.NoError(t, err)
	return st
}

func (w *world) user(t *testing.T) uuid.UUID {
	t.Helper()
	return w.s.Client(w.ctx).EndUser.Create().SetEmail(uuid.NewString() + "@example.com").SaveX(w.ctx).ID
}

func TestCheckInAndConfirm(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{})
		rep := report("02:00:00:00:00:01")
		rep.FirmwareVersion = strings.Repeat("1", 500)
		rep.BoardType = "bo\x00ard\n" + strings.Repeat("é", 100)
		first := w.checkIn(t, rep)
		require.Equal(t, device.StatePending, first.State)
		require.Regexp(t, `^[0-9]{6}$`, first.Activation.Code)
		require.NotEmpty(t, first.Activation.Challenge)
		require.Len(t, first.Device.FirmwareVersion, 64)
		require.LessOrEqual(t, len(first.Device.BoardType), 64)
		require.True(t, strings.HasPrefix(first.Device.BoardType, "boardé"))
		require.Equal(t, "zh-CN", first.Device.Language)
		require.NotNil(t, first.Device.LastSeenAt)

		again := w.checkIn(t, rep)
		require.Equal(t, first.Activation.Code, again.Activation.Code, "the code stays while it lives")
		require.Equal(t, first.Device.ID, again.Device.ID)

		user := w.user(t)
		d, err := w.r.Confirm(w.ctx, first.Activation.Code, &user)
		require.NoError(t, err)
		require.Equal(t, first.Device.ID, d.ID)
		require.EqualValues(t, "active", d.Status)
		require.NotNil(t, d.ActivatedAt)
		require.Equal(t, rep.ClientID, d.ClientID)
		b := s.Client(w.ctx).DeviceBinding.Query().Where(devicebinding.DeviceID(d.ID)).OnlyX(w.ctx)
		require.Equal(t, user, b.UserID)
		require.EqualValues(t, "owner", b.Role)

		st, err := w.r.Lookup(w.ctx, w.product, rep.Key, rep.ClientID)
		require.NoError(t, err)
		require.Equal(t, device.StateActive, st.State)
		require.True(t, st.Activation.Used)

		_, err = w.r.Confirm(w.ctx, first.Activation.Code, &user)
		require.ErrorIs(t, err, device.ErrAlreadyBound)

		// A bound device never re-enters activation.
		st = w.checkIn(t, rep)
		require.Equal(t, device.StateActive, st.State)
		require.Nil(t, st.Activation)

		// Another client id changes nothing and gets nothing.
		other := report(rep.Key)
		other.Language, other.IP = "en-US", "203.0.113.9"
		st = w.checkIn(t, other)
		require.Equal(t, device.StateForeign, st.State)
		require.Nil(t, st.Activation)
		now := s.Client(w.ctx).Device.GetX(w.ctx, d.ID)
		require.Equal(t, rep.ClientID, now.ClientID)
		require.Equal(t, "zh-CN", now.Language)
		require.Equal(t, "192.0.2.1", now.IP)
		require.False(t, s.Client(w.ctx).ActivationCode.Query().Where(activationcode.UsedAtIsNil()).ExistX(w.ctx))

		s.Client(w.ctx).Device.UpdateOneID(d.ID).SetStatus("disabled").ExecX(w.ctx)
		require.Equal(t, device.StateDisabled, w.checkIn(t, rep).State)
	})
}

func TestAnotherClientWithdrawsTheCode(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{})
		mine := report("02:00:00:00:00:02")
		a := w.checkIn(t, mine)
		require.NoError(t, w.r.SetSerial(w.ctx, a.Device.ID, mine.ClientID, "SN-1"))
		theirs := report(mine.Key)
		b := w.checkIn(t, theirs)
		require.NotEqual(t, a.Activation.Challenge, b.Activation.Challenge)
		require.Empty(t, b.Device.SerialNumber, "the proof was the other client's")
		if a.Activation.Code != b.Activation.Code {
			_, err := w.r.Confirm(w.ctx, a.Activation.Code, nil)
			require.ErrorIs(t, err, device.ErrCodeNotFound)
		}
		d, err := w.r.Confirm(w.ctx, b.Activation.Code, nil)
		require.NoError(t, err)
		require.Equal(t, theirs.ClientID, d.ClientID)
		st, err := w.r.Lookup(w.ctx, w.product, mine.Key, mine.ClientID)
		require.NoError(t, err)
		require.Equal(t, device.StateForeign, st.State)
		require.Nil(t, st.Activation)
	})
}

func TestExpiredCode(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{CodeTTL: time.Minute})
		rep := report("02:00:00:00:00:03")
		a := w.checkIn(t, rep)
		w.clock.advance(2 * time.Minute)
		_, err := w.r.Confirm(w.ctx, a.Activation.Code, nil)
		require.ErrorIs(t, err, device.ErrCodeExpired)
		st, err := w.r.Lookup(w.ctx, w.product, rep.Key, rep.ClientID)
		require.NoError(t, err)
		require.Equal(t, device.StatePending, st.State)
		require.Nil(t, st.Activation)
		b := w.checkIn(t, rep)
		require.NotEqual(t, a.Activation.Challenge, b.Activation.Challenge)
		_, err = w.r.Confirm(w.ctx, b.Activation.Code, nil)
		require.NoError(t, err)
	})
}

func TestConfirmRace(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{RegistrationsPerHour: 100})
		for i := range 10 {
			a := w.checkIn(t, report(fmt.Sprintf("02:00:00:00:01:%02x", i)))
			users := []uuid.UUID{w.user(t), w.user(t)}
			errs := make([]error, len(users))
			var wg sync.WaitGroup
			for j := range users {
				wg.Go(func() { _, errs[j] = w.r.Confirm(w.ctx, a.Activation.Code, &users[j]) })
			}
			wg.Wait()
			if errs[0] != nil {
				errs[0], errs[1] = errs[1], errs[0]
			}
			require.NoError(t, errs[0])
			require.ErrorIs(t, errs[1], device.ErrAlreadyBound)
			require.Equal(t, 1, s.Client(w.ctx).DeviceBinding.Query().
				Where(devicebinding.DeviceID(a.Device.ID)).CountX(w.ctx))
		}
	})
}

// A check-in of another client races with the confirmation: whatever wins, the
// activated device belongs to the client whose code was confirmed.
func TestConfirmRacesCheckIn(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{RegistrationsPerHour: 100})
		for i := range 20 {
			mine := report(fmt.Sprintf("02:00:00:00:02:%02x", i))
			a := w.checkIn(t, mine)
			theirs := report(mine.Key)
			user := w.user(t) // a binding is what keeps the other client out
			var confirmed, checked error
			var wg sync.WaitGroup
			wg.Go(func() { _, confirmed = w.r.Confirm(w.ctx, a.Activation.Code, &user) })
			wg.Go(func() { _, checked = w.r.CheckIn(w.ctx, w.product, theirs) })
			wg.Wait()
			require.NoError(t, checked)
			d := s.Client(w.ctx).Device.GetX(w.ctx, a.Device.ID)
			if confirmed == nil {
				require.EqualValues(t, "active", d.Status)
				require.Equal(t, mine.ClientID, d.ClientID)
			} else {
				require.ErrorIs(t, confirmed, device.ErrCodeNotFound)
				require.EqualValues(t, "inactive", d.Status)
				require.Equal(t, theirs.ClientID, d.ClientID)
			}
		}
	})
}

func TestConcurrentFirstCheckIn(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{})
		rep := report("02:00:00:00:00:04")
		got := make([]device.Status, 4)
		var wg sync.WaitGroup
		for i := range got {
			wg.Go(func() {
				var err error
				got[i], err = w.r.CheckIn(w.ctx, w.product, rep)
				if err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		require.False(t, t.Failed())
		require.Equal(t, 1, s.Client(w.ctx).Device.Query().CountX(w.ctx))
		require.Equal(t, 1, s.Client(w.ctx).ActivationCode.Query().CountX(w.ctx))
	})
}

func TestLimits(t *testing.T) {
	s := storetest.New(t)
	w := newWorld(t, s, device.Options{RegistrationsPerHour: 2, ConfirmFailures: 3})
	first := report("02:00:00:00:03:00")
	w.checkIn(t, first)
	a := w.checkIn(t, report("02:00:00:00:03:01"))
	_, err := w.r.CheckIn(w.ctx, w.product, report("02:00:00:00:03:02"))
	require.ErrorIs(t, err, device.ErrRateLimited)
	w.checkIn(t, first) // known devices are not counted
	elsewhere := report("02:00:00:00:03:02")
	elsewhere.Source = "198.51.100.7"
	w.checkIn(t, elsewhere)

	user := w.user(t)
	codes := map[string]bool{}
	for _, c := range s.Client(w.ctx).ActivationCode.Query().AllX(w.ctx) {
		codes[c.Code] = true
	}
	wrong := 0
	for n := 0; wrong < 3; n++ {
		code := fmt.Sprintf("%06d", n)
		if codes[code] {
			continue
		}
		_, err := w.r.Confirm(w.ctx, code, &user)
		require.ErrorIs(t, err, device.ErrCodeNotFound)
		wrong++
	}
	_, err = w.r.Confirm(w.ctx, a.Activation.Code, &user)
	require.ErrorIs(t, err, device.ErrTooManyAttempts)
	other := w.user(t)
	_, err = w.r.Confirm(w.ctx, " "+a.Activation.Code+" ", &other)
	require.NoError(t, err)

	_, err = w.r.Confirm(context.Background(), "000000", nil)
	require.Error(t, err)
}

func TestConcurrentGuessesDoNotPassTheLimit(t *testing.T) {
	s := storetest.New(t)
	w := newWorld(t, s, device.Options{ConfirmFailures: 3})
	user := w.user(t)
	errs := make([]error, 12)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() { _, errs[i] = w.r.Confirm(w.ctx, fmt.Sprintf("%06d", i), &user) })
	}
	wg.Wait()
	tried := 0
	for _, err := range errs {
		if errors.Is(err, device.ErrCodeNotFound) {
			tried++
		} else {
			require.ErrorIs(t, err, device.ErrTooManyAttempts)
		}
	}
	require.Equal(t, 3, tried)
}

func TestCodeNearExpiryIsReplaced(t *testing.T) {
	w := newWorld(t, storetest.New(t), device.Options{CodeTTL: 10 * time.Minute})
	rep := report("02:00:00:00:00:07")
	a := w.checkIn(t, rep)
	w.clock.advance(9*time.Minute + 30*time.Second)
	require.NotEqual(t, a.Activation.Challenge, w.checkIn(t, rep).Activation.Challenge)
}

func TestTenantsDoNotShareCodes(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{})
		other := newWorld(t, s, device.Options{})
		a := w.checkIn(t, report("02:00:00:00:00:05"))
		_, err := other.r.Confirm(other.ctx, a.Activation.Code, nil)
		require.ErrorIs(t, err, device.ErrCodeNotFound)
	})
}

func TestReclaim(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, device.Options{})
		rep := report("02:00:00:00:00:06")
		a := w.checkIn(t, rep)
		require.ErrorIs(t, w.r.Reclaim(w.ctx, a.Device.ID, "SN-1", "x"), device.ErrUnknownDevice)
		require.NoError(t, w.r.SetSerial(w.ctx, a.Device.ID, rep.ClientID, "SN-1"))
		_, err := w.r.Confirm(w.ctx, a.Activation.Code, nil)
		require.NoError(t, err)
		require.NoError(t, w.r.SetSerial(w.ctx, a.Device.ID, rep.ClientID, "SN-2"))
		d := s.Client(w.ctx).Device.GetX(w.ctx, a.Device.ID)
		require.Equal(t, "SN-1", d.SerialNumber, "kept once active")

		require.ErrorIs(t, w.r.Reclaim(w.ctx, d.ID, "SN-2", "x"), device.ErrUnknownDevice)
		require.ErrorIs(t, w.r.Reclaim(w.ctx, d.ID, "", "x"), device.ErrUnknownDevice)
		require.NoError(t, w.r.Reclaim(w.ctx, d.ID, "SN-1", "new-client"))
		now := s.Client(w.ctx).Device.GetX(w.ctx, d.ID)
		require.Equal(t, "new-client", now.ClientID)
		require.Equal(t, d.CredentialEpoch+1, now.CredentialEpoch)
		require.EqualValues(t, "active", now.Status)

		_, err = w.r.Lookup(w.ctx, w.product, "02:ff:ff:ff:ff:ff", "x")
		require.ErrorIs(t, err, device.ErrUnknownDevice)
	})
}

func TestSerialKey(t *testing.T) {
	master := make([]byte, 32)
	_, _ = rand.Read(master)
	key, err := device.SerialKey(master, "p1", "SN-1")
	require.NoError(t, err)
	require.Len(t, key, 32)
	for _, other := range [][2]string{{"p2", "SN-1"}, {"p1", "SN-2"}} {
		k, err := device.SerialKey(master, other[0], other[1])
		require.NoError(t, err)
		require.NotEqual(t, key, k)
	}
	for _, bad := range []string{"", strings.Repeat("x", 33), "a\x00b"} {
		_, err := device.SerialKey(master, "p1", bad)
		require.Error(t, err)
	}
	_, err = device.SerialKey(master[:16], "p1", "SN-1")
	require.Error(t, err)

	h := hmac.New(sha256.New, key)
	h.Write([]byte("challenge"))
	proof := hex.EncodeToString(h.Sum(nil))
	require.True(t, device.VerifyProof(key, "challenge", proof))
	require.False(t, device.VerifyProof(key, "other", proof))
	require.False(t, device.VerifyProof(key, "challenge", proof[:62]))
	require.False(t, device.VerifyProof(key, "challenge", "zz"))
}
