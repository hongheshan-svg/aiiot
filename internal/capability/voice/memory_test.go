package voice_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/familymember"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/voiceprint"
)

// What a member was surely heard to say is remembered for them alone.
func TestMemoryByMember(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		a := voice.NewArchive(s)
		user := w.c.EndUser.Create().SetEmail("mum@example.com").SaveX(w.ctx)
		w.c.DeviceBinding.Create().SetDeviceID(w.ref.DeviceID).SetUserID(user.ID).
			SetRole(devicebinding.RoleOwner).ExecX(w.ctx)
		enrolled := func(name string) uuid.UUID {
			m := w.c.FamilyMember.Create().SetOwnerUserID(user.ID).SetName(name).SetRole(familymember.RoleAdult).SaveX(w.ctx)
			w.c.Voiceprint.Create().SetMemberID(m.ID).SetModel("m").SetEnrolled([]byte{1}).SetVector([]byte{1}).
				SetConsentedAt(time.Now()).ExecX(w.ctx)
			return m.ID
		}
		mum, dad := enrolled("Mum"), enrolled("Dad")
		key := voice.MemoryKey{DeviceID: w.ref.DeviceID, UserID: user.ID}
		of := func(member uuid.UUID) voice.MemoryKey { k := key; k.MemberID = member; return k }
		chat := voice.Chat{ID: store.NewID(), Key: key, StartedAt: time.Now().UTC()}
		turn := func(member uuid.UUID, sure bool, said string) {
			require.NoError(t, a.SaveTurn(w.ctx, chat, []voice.Entry{
				{ID: store.NewID(), At: time.Now().UTC(), Role: chatmessage.RoleUser, Text: said, Member: member, MemberName: "x", Sure: sure},
				{ID: store.NewID(), At: time.Now().UTC(), Role: chatmessage.RoleAssistant, Text: "re " + said},
			}))
		}
		turn(mum, true, "mine")
		turn(dad, false, "perhaps dad")
		turn(uuid.Nil, false, "anybody")
		require.NoError(t, a.SaveSummary(w.ctx, chat, key, "Household."))
		require.NoError(t, a.SaveSummary(w.ctx, chat, of(mum), "Mum's."))
		require.NoError(t, a.SaveSummary(w.ctx, chat, of(mum), "Mum's, later."))

		recall := func(k voice.MemoryKey) voice.Memory {
			m, err := a.Recall(w.ctx, k, 10)
			require.NoError(t, err)
			return m
		}
		require.Equal(t, "Mum's, later.", recall(of(mum)).Summary)
		require.Empty(t, recall(of(dad)))
		all := recall(key)
		require.Equal(t, "Household.", all.Summary)
		require.Equal(t, []voice.Exchange{
			{User: "mine", Assistant: "re mine", Member: mum, Owner: mum, Private: true},
			{User: "perhaps dad", Assistant: "re perhaps dad"},
			{User: "anybody", Assistant: "re anybody"},
		}, all.Recent)
		// A window that starts with an answer does not say whose it is.
		m, err := a.Recall(w.ctx, key, 1)
		require.NoError(t, err)
		require.Len(t, m.Recent, 1)

		// The voiceprint goes, and with it what was remembered by it.
		w.c.Voiceprint.Delete().ExecX(w.ctx)
		require.NoError(t, voiceprint.Forget(w.ctx, w.c, mum))
		require.Empty(t, recall(of(mum)))
		require.Len(t, recall(key).Recent, 2, "what was hers is nobody else's now")
		require.NoError(t, a.SaveSummary(w.ctx, chat, of(mum), "too late"))
		require.Zero(t, w.c.ChatMemory.Query().CountX(w.ctx))

		// A voiceprint made again is not the one the words were heard by: they
		// are not saved as its member's, and neither is a summary of them.
		kim := enrolled("Kim")
		w.c.FamilyMember.UpdateOneID(kim).AddVoiceRevision(1).ExecX(w.ctx)
		turn(kim, true, "before the new print")
		require.NoError(t, a.SaveSummary(w.ctx, chat, of(kim), "old"))
		require.Zero(t, w.c.ChatMemory.Query().CountX(w.ctx))
		// Words of a member who is deleted by the time they are stored are
		// nobody's, the household's included.
		ann := enrolled("Ann")
		w.c.FamilyMember.DeleteOneID(ann).ExecX(w.ctx)
		turn(ann, false, "said as she left")
		for _, e := range recall(key).Recent {
			require.NotContains(t, e.User, "before the new print")
			require.NotContains(t, e.User, "as she left")
		}

		// Removing the member, or the conversations (as unbinding and deleting
		// the account do), removes the memories.
		for _, remove := range []func(){
			func() { w.c.FamilyMember.DeleteOneID(dad).ExecX(w.ctx) },
			func() { w.c.ChatSession.Delete().ExecX(w.ctx) },
		} {
			w.c.ChatMemory.Create().SetSessionID(chat.ID).SetMemberID(dad).SetSummary("d").ExecX(w.ctx)
			remove()
			require.Zero(t, w.c.ChatMemory.Query().CountX(w.ctx))
			dad = enrolled("Dad again")
		}
	})
}
