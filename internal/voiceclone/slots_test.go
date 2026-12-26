package voiceclone_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	ttsfake "github.com/hongheshan-svg/aiiot/internal/capability/voice/tts/fake"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voice"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/voiceclone"
)

// requireSpoken: what stays of a finished voice is its sample and two fillers
// in each language of the catalogue.
func requireSpoken(t *testing.T, w *world) {
	t.Helper()
	files := w.files()
	require.Len(t, files, 5)
	require.Len(t, slices.DeleteFunc(files, func(k string) bool { return !strings.HasPrefix(k, "voice-fillers/") }), 4)
}

func (w *world) ready(n *voiceclone.Service) {
	w.t.Helper()
	require.NoError(w.t, n.Run(w.t.Context()))
	w.pass(time.Minute)
	require.NoError(w.t, n.Run(w.t.Context()))
}

// credential adds another set-up of the same vendor account.
func (w *world) credential(name string) *ent.ProviderCredential {
	return w.store.Client(w.ctx).ProviderCredential.Create().SetKind(providercredential.KindTts).SetProvider("fake").
		SetName(name).SetConfig(w.cred.Config).SaveX(w.ctx)
}

func (w *world) list(credentialID uuid.UUID, ids ...string) error {
	tenant, _ := tenancy.Tenant(w.ctx)
	return voiceclone.SetSlots(w.ctx, w.store, tenant, credentialID, ids)
}

// An operator moves a slot to another set-up of the same account while a voice
// is in it: nobody else gets it.
func TestAMovedSlotKeepsItsVoice(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		name := uuid.NewString()
		w.account = ttsfake.AccountNamed(name)
		w.account.Set(ttsfake.CloneScript{Slots: true})
		bg := tenancy.Bypass(t.Context(), tenancy.Background)
		s.Client(w.ctx).ProviderCredential.Delete().ExecX(w.ctx)
		platform := func(n string) *ent.ProviderCredential {
			return s.Client(bg).ProviderCredential.Create().SetKind(providercredential.KindTts).SetProvider("fake").
				SetName(n).SetConfig(map[string]any{"clone_account": name, "per_char_ms": 1}).SaveX(bg)
		}
		s.Client(bg).Tenant.Update().SetPlatformServices(true).ExecX(bg)
		a := platform("a")
		require.NoError(t, voiceclone.SetSlots(bg, s, uuid.Nil, a.ID, []string{"S_a"}))
		n := w.node()
		v1, err := w.create(n, w.user())
		require.NoError(t, err)
		w.ready(n)

		b := platform("b")
		require.ErrorIs(t, voiceclone.SetSlots(bg, s, uuid.Nil, b.ID, []string{"S_a"}), voiceclone.ErrSlotTaken)
		s.Client(bg).ProviderCredential.UpdateOneID(b.ID).SetIsDefault(true).ExecX(bg)
		require.NoError(t, voiceclone.SetSlots(bg, s, uuid.Nil, a.ID, nil))
		require.NoError(t, voiceclone.SetSlots(bg, s, uuid.Nil, b.ID, []string{"S_a"}))

		first := w.ctx
		w.ctx = storetest.Tenant(t, s)
		s.Client(bg).Tenant.Update().SetPlatformServices(true).ExecX(bg)
		_, err = w.create(n, w.user())
		require.ErrorIs(t, err, voiceclone.ErrUnavailable, "the slot holds another family's voice")
		// A tenant's own set-up of the same account may not take it either.
		tenant, _ := tenancy.Tenant(w.ctx)
		own := w.credential("own")
		require.ErrorIs(t, voiceclone.SetSlots(w.ctx, s, tenant, own.ID, []string{"S_a"}), voiceclone.ErrSlotTaken)
		require.Equal(t, "S_a", s.Client(first).Voice.Query().Where(voice.ID(v1.ID)).OnlyX(first).ProviderVoiceID)
	})
}

// A set-up is replaced: its voices have failed and count for nothing, and their
// slots serve the new one.
func TestAReplacedSetUp(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, "S_a", "S_b")
		n, user := w.node(), w.user()
		v, err := w.create(n, user)
		require.NoError(t, err)
		w.ready(n)
		a := w.store.Client(w.ctx).Agent.Create().SetOwnerUserID(user).SetName("A").SetVoiceID(v.ID).SaveX(w.ctx)

		old := w.cred
		b := w.credential("new")
		require.NoError(t, w.list(old.ID))
		w.store.Client(w.ctx).ProviderCredential.DeleteOne(old).ExecX(w.ctx)
		require.NoError(t, w.list(b.ID, "S_a", "S_b"))
		w.cred = b
		// The voice of the old set-up leaves room under the limit of two.
		_, err = w.create(n, user)
		require.NoError(t, err, "S_b is free")
		got := w.voice(v.ID)
		require.Equal(t, voice.StatusFailed, got.Status)
		require.Empty(t, got.SampleKey)
		require.Nil(t, s.Client(w.ctx).Agent.GetX(w.ctx, a.ID).VoiceID)
		require.NoError(t, n.Run(t.Context()))
		w.pass(time.Minute)
		require.Equal(t, 1, w.slots().Free, "the old voice has left its slot")
		require.NotContains(t, w.account.Voices(), "S_a")
	})
}

// Taking a slot off the list and entering it again forgets nothing.
func TestAReenteredSlotKeepsItsQuarantine(t *testing.T) {
	w := newWorld(t, storetest.New(t), "S_a")
	n, user := w.node(), w.user()
	v, err := w.create(n, user)
	require.NoError(t, err)
	w.ready(n)
	require.NoError(t, w.library.Delete(w.ctx, user, v.ID))
	require.Empty(t, w.files(), "the sample and the fillers go with the voice")
	n.Release(w.ctx, v.ID)
	require.NoError(t, w.list(w.cred.ID))
	require.NoError(t, w.list(w.cred.ID, "S_a"))
	_, err = w.create(n, w.user())
	require.ErrorIs(t, err, voiceclone.ErrUnavailable, "still in quarantine")
	w.pass(time.Minute)
	_, err = w.create(n, w.user())
	require.NoError(t, err)
}

// The vendor can neither delete nor overwrite: the slot is never used again.
func TestAKeptVoiceRetiresItsSlot(t *testing.T) {
	w := newWorld(t, storetest.New(t), "S_a")
	w.account.Set(ttsfake.CloneScript{Slots: true, Keeps: true})
	n, user := w.node(), w.user()
	v, err := w.create(n, user)
	require.NoError(t, err)
	w.ready(n)
	require.NoError(t, w.library.Delete(w.ctx, user, v.ID))
	require.NoError(t, n.Run(t.Context()))
	w.pass(time.Hour)
	require.Equal(t, voiceclone.SlotCounts{Total: 1, Retired: 1}, w.slots())
	require.NoError(t, w.list(w.cred.ID))
	require.NoError(t, w.list(w.cred.ID, "S_a"))
	_, err = w.create(n, w.user())
	require.ErrorIs(t, err, voiceclone.ErrUnavailable)
}

// The vendor takes the recording and the node never learns of it: the slot is
// not trained a second time.
func TestARecordingIsNotHandedOverTwice(t *testing.T) {
	for name, script := range map[string]ttsfake.CloneScript{
		"counting slots":    {Slots: true, Trainings: 15, Training: time.Hour},
		"still training":    {Slots: true, Training: time.Hour},
		"ids of our own":    {Training: time.Hour},
		"counted and ready": {Slots: true, Trainings: 15},
	} {
		t.Run(name, func(t *testing.T) {
			var slots []string
			if script.Slots {
				slots = []string{"S_a"}
			}
			w := newWorld(t, storetest.New(t), slots...)
			lost := script
			lost.LosesAnswers = true
			w.account.Set(lost)
			n := w.node()
			v, err := w.create(n, w.user())
			require.NoError(t, err)
			require.NoError(t, n.Run(t.Context()))
			require.Equal(t, 1, w.calls("create"))

			w.account.Set(script)
			w.pass(time.Minute)
			require.NoError(t, w.node().Run(t.Context()))
			require.Equal(t, 1, w.calls("create"), "asked first, and not trained again")
			require.NotNil(t, w.voice(v.ID).SubmittedAt)
		})
	}
}

// A voice is ready without its fillers if they cannot be said, and they are
// tried again a few times.
func TestAVoiceIsReadyWithoutItsFillers(t *testing.T) {
	for name, fails := range map[string]int{"for a while": 3, "for good": 1000} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, storetest.New(t))
			w.failFillers = fails
			n := w.node()
			v, err := w.create(n, w.user())
			require.NoError(t, err)
			w.ready(n)
			require.Equal(t, voice.StatusReady, w.voice(v.ID).Status)
			require.Less(t, len(w.files()), 5, "ready all the same")
			for range 10 {
				w.pass(time.Hour)
				require.NoError(t, n.Run(t.Context()))
			}
			if fails > 3 {
				require.Len(t, w.files(), 1)
				require.LessOrEqual(t, 1000-w.failFillers, 8, "not tried for ever")
			} else {
				require.Len(t, w.files(), 5)
			}
			require.Nil(t, w.voice(v.ID).FillerDue)
		})
	}
}

// The answer to the overwriting is lost: it is not done a second time.
func TestALostOverwriteSpendsOneTraining(t *testing.T) {
	w := newWorld(t, storetest.New(t), "S_a")
	script := ttsfake.CloneScript{Slots: true, Trainings: 15, Overwrites: true}
	w.account.Set(script)
	n, user := w.node(), w.user()
	v, err := w.create(n, user)
	require.NoError(t, err)
	w.ready(n)
	lost := script
	lost.LosesAnswers = true
	w.account.Set(lost)
	require.NoError(t, w.library.Delete(w.ctx, user, v.ID))
	require.Error(t, n.Run(t.Context()))
	w.account.Set(script)
	w.pass(time.Hour)
	require.NoError(t, n.Run(t.Context()))
	require.Equal(t, 1, w.calls("delete"))
	w.pass(time.Minute)
	require.Equal(t, voiceclone.SlotCounts{Total: 1, Free: 1}, w.slots())
}

// A set-up is about to be deleted: what can be overwritten is, and what cannot
// is never used again, also when the id is entered again.
func TestTheSlotsOfADeletedSetUp(t *testing.T) {
	for name, keeps := range map[string]bool{"overwritten": false, "kept": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, storetest.New(t), "S_a")
			n := w.node()
			_, err := w.create(n, w.user())
			require.NoError(t, err)
			w.ready(n)
			w.account.Set(ttsfake.CloneScript{Slots: true, Keeps: keeps})
			old, b := w.cred, w.credential("new")
			voiceclone.Overwrite(w.ctx, w.store, w.vendor(old), old.ID)
			require.NoError(t, w.list(old.ID))
			w.store.Client(w.ctx).ProviderCredential.DeleteOne(old).ExecX(w.ctx)
			require.NoError(t, n.Run(t.Context()))
			w.pass(time.Hour)
			require.NoError(t, w.list(b.ID, "S_a"))
			w.cred = b
			require.Equal(t, 1, w.calls("delete"))
			_, err = w.create(n, w.user())
			if keeps {
				require.ErrorIs(t, err, voiceclone.ErrUnavailable)
			} else {
				require.NoError(t, err)
				require.Empty(t, w.account.Voices())
			}
		})
	}
}

// The set-up went without anybody overwriting its slots: they are not used
// again.
func TestASlotOfASetUpThatIsGone(t *testing.T) {
	w := newWorld(t, storetest.New(t), "S_a")
	n := w.node()
	_, err := w.create(n, w.user())
	require.NoError(t, err)
	w.ready(n)
	old, b := w.cred, w.credential("new")
	require.NoError(t, w.list(old.ID))
	w.store.Client(w.ctx).ProviderCredential.DeleteOne(old).ExecX(w.ctx)
	require.NoError(t, n.Run(t.Context()))
	require.NoError(t, w.list(b.ID, "S_a"))
	w.cred = b
	require.Equal(t, voiceclone.SlotCounts{Total: 1, Retired: 1}, w.slots())
}
