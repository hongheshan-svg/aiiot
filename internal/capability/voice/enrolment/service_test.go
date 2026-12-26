package enrolment

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker/fake"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/familymember"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/voiceprint"
)

type family struct {
	ctx    context.Context
	s      *Service
	user   uuid.UUID
	device core.DeviceRef
	store  *store.Store
}

func newFamily(t *testing.T, st *store.Store) *family {
	t.Helper()
	ctx := storetest.Tenant(t, st)
	c := st.Client(ctx)
	c.Brand.Create().SetAppKey(uuid.NewString()).SetName("Toys").SetFeatures([]string{"voiceprint"}).ExecX(ctx)
	user := c.EndUser.Create().SetPhone("+861" + uuid.NewString()[:10]).SaveX(ctx)
	product := c.Product.Create().SetKey(uuid.NewString()).SetName("Toy").SetCategory("ai_toy").SetProtocol("xiaozhi").SaveX(ctx)
	device := c.Device.Create().SetProduct(product).SetDeviceKey(uuid.NewString()).SaveX(ctx)
	c.DeviceBinding.Create().SetDevice(device).SetUser(user).SetRole(devicebinding.RoleOwner).ExecX(ctx)
	sealer, err := crypto.NewSealer(make([]byte, 32))
	require.NoError(t, err)
	bus := infratest.NewBus()
	t.Cleanup(func() { _ = bus.Close() })
	e := fake.New(fake.Answer{Vector: speaker.Vector{1, 0, 0, 0}})
	return &family{ctx: ctx, user: user.ID, store: st, s: New(st, sealer, bus, nil, e, nil),
		device: core.DeviceRef{TenantID: device.TenantID, ProductID: product.ID, DeviceID: device.ID}}
}

// enrol stores a voiceprint as Enrol does, with the given vector.
func (f *family) enrol(t *testing.T, name, role string, v speaker.Vector) *ent.FamilyMember {
	t.Helper()
	m := f.store.Client(f.ctx).FamilyMember.Create().SetOwnerUserID(f.user).SetName(name).
		SetRole(familyRole(role)).SaveX(f.ctx)
	enrolled, err := f.s.seal(f.ctx, m.ID, "enrolled", v)
	require.NoError(t, err)
	vector, err := f.s.seal(f.ctx, m.ID, "vector", v)
	require.NoError(t, err)
	f.store.Client(f.ctx).Voiceprint.Create().SetMemberID(m.ID).SetModel(fake.Model).SetEnrolled(enrolled).
		SetVector(vector).SetConsentedAt(time.Now()).ExecX(f.ctx)
	return m
}

func (f *family) vectorOf(t *testing.T, id uuid.UUID) speaker.Vector {
	t.Helper()
	members, err := f.s.Members(f.ctx, f.device)
	require.NoError(t, err)
	for _, m := range members {
		if m.ID == id {
			return m.Vector
		}
	}
	t.Fatal("no such member")
	return nil
}

func TestCalibration(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		f := newFamily(t, st)
		original := speaker.Vector{1, 0, 0, 0}
		mum := f.enrol(t, "Mum", "adult", original)
		dad := f.enrol(t, "Dad", "adult", speaker.Vector{0, 1, 0, 0})
		kid := f.enrol(t, "Kid", "child", speaker.Vector{0, 0, 1, 0})
		heard := func(id uuid.UUID, v speaker.Vector, change func(*speaker.Observation)) {
			o := speaker.Observation{Device: f.device, MemberID: id, Model: fake.Model, Vector: v,
				Score: 0.8, Speech: 4 * time.Second, Whole: true}
			if change != nil {
				change(&o)
			}
			f.s.Observe(f.ctx, o)
		}
		near := unit([]float64{1, 1}, original, speaker.Vector{0, 0, 0, 1})
		for name, change := range map[string]func(*speaker.Observation){
			"partly":   func(o *speaker.Observation) { o.Whole = false },
			"short":    func(o *speaker.Observation) { o.Speech = 2 * time.Second },
			"unsure":   func(o *speaker.Observation) { o.Score = 0.55 },
			"no model": func(o *speaker.Observation) { o.Model = "other" },
		} {
			heard(mum.ID, near, change)
			require.Equal(t, original, f.vectorOf(t, mum.ID), name)
		}
		// Closer to somebody else than by the lead: not towards them.
		heard(mum.ID, unit([]float64{1, 0.9}, original, speaker.Vector{0, 1, 0, 0}), nil)
		require.Equal(t, original, f.vectorOf(t, mum.ID))
		// A child is left as enrolled.
		heard(kid.ID, unit([]float64{1, 1}, speaker.Vector{0, 0, 1, 0}, speaker.Vector{0, 0, 0, 1}), nil)
		require.Equal(t, speaker.Vector{0, 0, 1, 0}, f.vectorOf(t, kid.ID))

		// It moves towards what is heard, and the original always dominates.
		for range 50 {
			heard(mum.ID, near, nil)
		}
		now := f.vectorOf(t, mum.ID)
		require.Greater(t, speaker.Similarity(now, near), speaker.Similarity(original, near))
		require.Greater(t, speaker.Similarity(now, original), speaker.Similarity(now, speaker.Vector{0, 0, 0, 1}))
		require.Greater(t, speaker.Similarity(now, original), 0.9)
		require.Equal(t, speaker.Vector{0, 1, 0, 0}, f.vectorOf(t, dad.ID))
		row := st.Client(f.ctx).Voiceprint.Query().Where().AllX(f.ctx)
		require.Len(t, row, 3)
	})
}

func TestMembersAndSealing(t *testing.T) {
	storetest.Each(t, func(t *testing.T, st *store.Store) {
		f := newFamily(t, st)
		m := f.enrol(t, "Mum", "adult", speaker.Vector{0.6, 0.8})
		members, err := f.s.Members(f.ctx, f.device)
		require.NoError(t, err)
		require.Equal(t, []speaker.Member{{ID: m.ID, Name: "Mum", Role: speaker.Adult, Model: fake.Model,
			Vector: speaker.Vector{0.6, 0.8}}}, members)
		// A voiceprint moved to another member cannot be opened.
		other := f.enrol(t, "Dad", "adult", speaker.Vector{1, 0})
		c := st.Client(f.ctx)
		rows := c.Voiceprint.Query().AllX(f.ctx)
		for _, r := range rows {
			if r.MemberID == other.ID {
				for _, from := range rows {
					if from.MemberID == m.ID {
						c.Voiceprint.UpdateOneID(r.ID).SetVector(from.Vector).ExecX(f.ctx)
					}
				}
			}
		}
		members, err = f.s.Members(f.ctx, f.device)
		require.NoError(t, err)
		require.Len(t, members, 1)

		// Another tenant sees none of it.
		stranger := storetest.Tenant(t, st)
		members, err = f.s.Members(stranger, f.device)
		require.NoError(t, err)
		require.Empty(t, members)

		require.NoError(t, f.s.SetLock(f.ctx, f.user, f.device.DeviceID, voiceprint.LockStrict))
		lock, err := f.s.Lock(f.ctx, f.device)
		require.NoError(t, err)
		require.Equal(t, speaker.LockStrict, lock)
		require.NoError(t, f.s.Delete(f.ctx, f.user, m.ID))
		require.NoError(t, f.s.Delete(f.ctx, f.user, other.ID))
		lock, err = f.s.Lock(f.ctx, f.device)
		require.NoError(t, err)
		require.Equal(t, speaker.LockOff, lock)
	})
}

// Other nodes, and this one, hear that a family changed.
func TestRevision(t *testing.T) {
	f := newFamily(t, storetest.New(t))
	_, err := f.s.Listen()
	require.NoError(t, err)
	require.Zero(t, f.s.Revision(f.user))
	f.s.Changed(f.ctx, f.user)
	require.Eventually(t, func() bool { return f.s.Revision(f.user) == 1 }, time.Second, time.Millisecond)
	require.Zero(t, f.s.Revision(uuid.New()))
}

func familyRole(r string) familymember.Role { return familymember.Role(r) }
