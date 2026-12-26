package wakeword_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/device/devicetest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/wakeword"
)

const version = "2027-01"

// objects is a blob store that knows what it holds and can act in the middle of
// an upload.
type objects struct {
	blob.Store
	mu   sync.Mutex
	keys map[string]bool
	put  func() // runs once, after the next object has been written
}

func (o *objects) Put(ctx context.Context, key string, r io.Reader, size int64, opts blob.PutOptions) (blob.ObjectInfo, error) {
	info, err := o.Store.Put(ctx, key, r, size, opts)
	o.mu.Lock()
	o.keys[key] = true
	hook := o.put
	o.put = nil
	o.mu.Unlock()
	if hook != nil {
		hook()
	}
	return info, err
}

func (o *objects) Delete(ctx context.Context, key string) error {
	err := o.Store.Delete(ctx, key)
	o.mu.Lock()
	delete(o.keys, key)
	o.mu.Unlock()
	return err
}

func (o *objects) count() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.keys)
}

type world struct {
	s       *store.Store
	ctx     context.Context
	devices *device.Registry
	blob    *objects
	wakes   *wakeword.Service
	product uuid.UUID
	user    uuid.UUID
	device  uuid.UUID
}

func newWorld(t *testing.T, s *store.Store, o wakeword.Options) *world {
	t.Helper()
	ctx := storetest.Tenant(t, s)
	sealer, err := crypto.NewSealer(bytes.Repeat([]byte{7}, 32))
	require.NoError(t, err)
	w := &world{s: s, ctx: ctx, devices: device.New(s, infratest.NewKV(), devicetest.Options()),
		blob: &objects{Store: infratest.NewBlob("https://files.example.com"), keys: map[string]bool{}}}
	w.wakes = wakeword.New(s, w.blob, sealer, w.devices, slog.New(slog.DiscardHandler), o)
	w.product = s.Client(ctx).Product.Create().SetKey("p-" + uuid.NewString()).SetName("Toy").
		SetCategory("ai_toy").SetProtocol("xiaozhi").SetCapabilities([]string{"voice"}).SaveX(ctx).ID
	w.user = w.newUser(t)
	w.device = w.newDevice(t, w.user)
	return w
}

func (w *world) newUser(t *testing.T) uuid.UUID {
	return w.s.Client(w.ctx).EndUser.Create().SetEmail(uuid.NewString() + "@example.com").SaveX(w.ctx).ID
}

func (w *world) newDevice(t *testing.T, owner uuid.UUID) uuid.UUID {
	id := w.s.Client(w.ctx).Device.Create().SetProductID(w.product).SetDeviceKey(uuid.NewString()).
		SetStatus("active").SaveX(w.ctx).ID
	w.s.Client(w.ctx).DeviceBinding.Create().SetDeviceID(id).SetUserID(owner).SetRole(devicebinding.RoleOwner).ExecX(w.ctx)
	return id
}

func nothing(context.Context) error { return nil }

func (w *world) grant(t *testing.T) wakeword.Profile {
	t.Helper()
	_, err := w.wakes.Grant(w.ctx, w.user, w.device, version, false, nothing)
	require.NoError(t, err)
	p, err := w.wakes.Profile(w.ctx, w.device)
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, p.ConsentID)
	return p
}

func pcm() []int16 {
	out := make([]int16, 8000)
	for i := range out {
		out[i] = int16(i % 1000)
	}
	return out
}

func (w *world) record(t *testing.T, p wakeword.Profile) bool {
	t.Helper()
	saved, err := w.wakes.Record(w.ctx, p, pcm(), 16000)
	require.NoError(t, err)
	return saved
}

// nothingLeft checks that no row, no object and no pending removal is left.
func (w *world) nothingLeft(t *testing.T) {
	t.Helper()
	require.Zero(t, w.s.Client(w.ctx).WakeSample.Query().CountX(w.ctx), "recordings")
	// What could not be removed at once is left to the sweep.
	_, err := blobtrash.Sweep(tenancy.Bypass(t.Context(), tenancy.Background), w.s, w.blob)
	require.NoError(t, err)
	require.Zero(t, w.blob.count(), "objects")
	require.Zero(t, w.s.Client(w.ctx).BlobDeletion.Query().CountX(w.ctx), "pending removals")
}

func options() wakeword.Options { return wakeword.Options{ConsentVersion: version} }

func TestRecordingNeedsConsent(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, options())
		p, err := w.wakes.Profile(w.ctx, w.device)
		require.NoError(t, err)
		require.Equal(t, uuid.Nil, p.ConsentID, "off by default")
		require.False(t, w.record(t, p))
		require.Zero(t, w.blob.count())

		_, err = w.wakes.Grant(w.ctx, w.user, w.device, "2020-01", false, nothing)
		require.ErrorIs(t, err, wakeword.ErrOutdated)
		_, err = w.wakes.Grant(w.ctx, w.newUser(t), w.device, version, false, nothing)
		require.ErrorIs(t, err, device.ErrNotBound)
		member := w.newUser(t)
		w.s.Client(w.ctx).DeviceBinding.Create().SetDeviceID(w.device).SetUserID(member).
			SetRole(devicebinding.RoleMember).ExecX(w.ctx)
		_, err = w.wakes.Grant(w.ctx, member, w.device, version, false, nothing)
		require.ErrorIs(t, err, device.ErrNotBound, "only the owner")

		p = w.grant(t)
		require.True(t, w.record(t, p))
		row := w.s.Client(w.ctx).WakeConsent.GetX(w.ctx, p.ConsentID)
		require.Equal(t, version, row.Version)
		require.Equal(t, w.user, row.UserID)
		require.False(t, row.GrantedAt.IsZero())

		sample := w.s.Client(w.ctx).WakeSample.Query().OnlyX(w.ctx)
		require.Equal(t, int64(500), sample.DurationMs)
		_, wav, err := w.wakes.Export(w.ctx, sample.ID)
		require.NoError(t, err)
		got, err := audio.ReadWAV(bytes.NewReader(wav))
		require.NoError(t, err)
		require.Equal(t, pcm(), got.Samples)
		stored, _, err := w.blob.Get(w.ctx, sample.BlobKey)
		require.NoError(t, err)
		sealed, err := io.ReadAll(stored)
		require.NoError(t, err)
		require.NotContains(t, string(sealed), "RIFF", "stored encrypted")

		// A changed text is not agreed to.
		other := newWorld(t, s, wakeword.Options{ConsentVersion: "2028-01"})
		stale, err := wakeword.New(s, w.blob, nil, w.devices, nil,
			wakeword.Options{ConsentVersion: "2028-01"}).Profile(w.ctx, w.device)
		require.NoError(t, err)
		require.Equal(t, uuid.Nil, stale.ConsentID)
		_, err = wakeword.New(s, other.blob, nil, other.devices, nil, wakeword.Options{}).
			Grant(other.ctx, other.user, other.device, version, false, nothing)
		require.ErrorIs(t, err, wakeword.ErrUnavailable)
	})
}

func TestRevoking(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, options())
		p := w.grant(t)
		require.True(t, w.record(t, p))
		require.True(t, w.record(t, p))
		said := 0
		then := func(context.Context) error { said++; return nil }
		require.NoError(t, w.wakes.Revoke(w.ctx, w.user, w.device, then))
		require.NoError(t, w.wakes.Revoke(w.ctx, w.user, w.device, then))
		require.Equal(t, 1, said)
		w.nothingLeft(t)
		require.False(t, w.record(t, p), "a wake-up that was under way")
		w.nothingLeft(t)
		require.NotNil(t, w.s.Client(w.ctx).WakeConsent.GetX(w.ctx, p.ConsentID).RevokedAt, "the record stays")
		// Agreeing again is a new consent, and the old one records no more.
		again := w.grant(t)
		require.NotEqual(t, p.ConsentID, again.ConsentID)
		require.False(t, w.record(t, p))
		require.True(t, w.record(t, again))
	})
}

// The consent is taken back while the audio is being written.
func TestRevokingDuringAnUpload(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, options())
		p := w.grant(t)
		w.blob.put = func() { require.NoError(t, w.wakes.Revoke(w.ctx, w.user, w.device, nothing)) }
		require.False(t, w.record(t, p))
		w.nothingLeft(t)
	})
}

func TestRevokingAgainstRecording(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, options())
		for range 5 {
			p := w.grant(t)
			var wg sync.WaitGroup
			for range 4 {
				wg.Go(func() {
					for range 3 {
						_, err := w.wakes.Record(w.ctx, p, pcm(), 16000)
						require.NoError(t, err)
					}
				})
			}
			wg.Go(func() { require.NoError(t, w.wakes.Revoke(w.ctx, w.user, w.device, nothing)) })
			wg.Wait()
			w.nothingLeft(t)
		}
	})
}

// Whatever takes the device from its holder ends the consent and deletes what
// was recorded, also while recording goes on.
func TestChangeOfHandsEndsRecording(t *testing.T) {
	for name, change := range map[string]func(w *world) error{
		"unbound": func(w *world) error { _, err := w.devices.Unbind(w.ctx, w.user, w.device); return err },
		"reset":   func(w *world) error { _, err := w.devices.Reset(w.ctx, w.device, iam.System, true); return err },
		"deleted": func(w *world) error { _, err := w.devices.Delete(w.ctx, w.device, iam.System, true); return err },
	} {
		t.Run(name, func(t *testing.T) {
			storetest.Each(t, func(t *testing.T, s *store.Store) {
				w := newWorld(t, s, options())
				p := w.grant(t)
				require.True(t, w.record(t, p))
				var wg sync.WaitGroup
				for range 4 {
					wg.Go(func() {
						for range 3 {
							_, err := w.wakes.Record(w.ctx, p, pcm(), 16000)
							require.NoError(t, err)
						}
					})
				}
				wg.Go(func() { require.NoError(t, change(w)) })
				wg.Wait()
				require.False(t, w.record(t, p))
				w.nothingLeft(t)
				require.Zero(t, w.s.Client(w.ctx).WakeConsent.Query().Where().CountX(w.ctx)-countRevoked(w), "none in force")
			})
		})
		t.Run(name+" during an upload", func(t *testing.T) {
			storetest.Each(t, func(t *testing.T, s *store.Store) {
				w := newWorld(t, s, options())
				p := w.grant(t)
				w.blob.put = func() { require.NoError(t, change(w)) }
				require.False(t, w.record(t, p))
				w.nothingLeft(t)
			})
		})
	}
}

func countRevoked(w *world) int {
	n := 0
	for _, c := range w.s.Client(w.ctx).WakeConsent.Query().AllX(w.ctx) {
		if c.RevokedAt != nil {
			n++
		}
	}
	return n
}

func TestNothingOfADisabledAccount(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, options())
		p := w.grant(t)
		w.s.Client(w.ctx).EndUser.UpdateOneID(w.user).SetStatus(enduser.StatusDisabled).ExecX(w.ctx)
		require.False(t, w.record(t, p))
		w.nothingLeft(t)
		w.s.Client(w.ctx).EndUser.UpdateOneID(w.user).SetStatus(enduser.StatusActive).ExecX(w.ctx)
		require.True(t, w.record(t, p))
	})
}

func TestLimitsOfRecordings(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		o := options()
		o.MaxSamples, o.Retention = 2, time.Hour
		w := newWorld(t, s, o)
		p := w.grant(t)
		all := tenancy.Bypass(t.Context(), tenancy.Background)

		// What is kept for no time at all has expired when anybody looks.
		sealer, err := crypto.NewSealer(bytes.Repeat([]byte{7}, 32))
		require.NoError(t, err)
		o.Retention = time.Microsecond
		brief := *w
		brief.wakes = wakeword.New(s, w.blob, sealer, w.devices, nil, o)
		require.True(t, brief.record(t, p))
		require.True(t, brief.record(t, p))
		got, err := w.wakes.Collected(w.ctx, w.product)
		require.NoError(t, err)
		require.Equal(t, wakeword.Collected{ConsentingDevices: 1}, got, "what has expired is not there")
		n, err := w.wakes.Expire(all)
		require.NoError(t, err)
		require.Equal(t, 2, n)
		w.nothingLeft(t)

		require.True(t, w.record(t, p))
		require.True(t, w.record(t, p))
		require.False(t, w.record(t, p), "no room")
		require.Equal(t, 2, w.blob.count())
		n, err = w.wakes.Expire(all)
		require.NoError(t, err)
		require.Zero(t, n)
	})
}
