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
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// Turns that are still queued when the owner goes are not stored.
func TestArchiveOwnerGone(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		a := voice.NewArchive(s)
		turn := func() []voice.Entry {
			return []voice.Entry{{ID: store.NewID(), At: time.Now().UTC(), Role: chatmessage.RoleUser, Text: "hello"}}
		}
		chat := func(user uuid.UUID) voice.Chat {
			return voice.Chat{ID: store.NewID(), Key: voice.MemoryKey{DeviceID: w.ref.DeviceID, UserID: user},
				StartedAt: time.Now().UTC()}
		}
		dropped := func(c voice.Chat) {
			first := turn()
			require.ErrorContains(t, a.SaveTurn(w.ctx, c, first), "dropped")
			require.ErrorContains(t, a.SaveTurn(w.ctx, c, first), "dropped", "a retry is told the same")
			require.NoError(t, a.SaveTurn(w.ctx, c, turn()), "later turns are dropped quietly")
		}
		user := w.c.EndUser.Create().SetEmail("mum@example.com").SaveX(w.ctx)
		w.c.DeviceBinding.Create().SetDeviceID(w.ref.DeviceID).SetUserID(user.ID).
			SetRole(devicebinding.RoleOwner).ExecX(w.ctx)

		kept := chat(user.ID)
		require.NoError(t, a.SaveTurn(w.ctx, kept, turn()))

		// Unbound while the chat goes on, and one that had not been saved yet.
		w.c.DeviceBinding.Delete().ExecX(w.ctx)
		dropped(kept)
		dropped(chat(user.ID))
		require.Equal(t, 1, w.c.ChatSession.Query().CountX(w.ctx))
		require.Equal(t, 1, w.c.ChatMessage.Query().CountX(w.ctx))

		// Unbound and bound again: a chat that started under the earlier binding
		// stays gone.
		old := chat(user.ID)
		old.StartedAt = old.StartedAt.Add(-time.Hour)
		w.c.DeviceBinding.Create().SetDeviceID(w.ref.DeviceID).SetUserID(user.ID).
			SetRole(devicebinding.RoleOwner).ExecX(w.ctx)
		dropped(old)
		w.c.DeviceBinding.Delete().ExecX(w.ctx)

		// Deleted: what the deletion removed does not come back.
		w.c.ChatSession.Delete().ExecX(w.ctx)
		// (The binding is put back to show that the account alone decides.)
		w.c.DeviceBinding.Create().SetDeviceID(w.ref.DeviceID).SetUserID(user.ID).
			SetRole(devicebinding.RoleOwner).ExecX(w.ctx)
		w.c.EndUser.UpdateOne(user).SetStatus(enduser.StatusDeleted).ExecX(w.ctx)
		dropped(chat(user.ID))
		require.Zero(t, w.c.ChatSession.Query().CountX(w.ctx))
		require.Zero(t, w.c.ChatMessage.Query().CountX(w.ctx))
	})
}

// Nothing said to the toy of a disabled account is stored, the toy is told
// nothing of it, and what was withheld stays withheld.
func TestArchiveOwnerDisabled(t *testing.T) {
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s)
		a := voice.NewArchive(s)
		user := w.c.EndUser.Create().SetEmail("mum@example.com").SaveX(w.ctx)
		w.c.DeviceBinding.Create().SetDeviceID(w.ref.DeviceID).SetUserID(user.ID).
			SetRole(devicebinding.RoleOwner).ExecX(w.ctx)
		chat := func() voice.Chat {
			return voice.Chat{ID: store.NewID(), Key: voice.MemoryKey{DeviceID: w.ref.DeviceID, UserID: user.ID},
				StartedAt: time.Now().UTC()}
		}
		save := func(c voice.Chat, said string) []voice.Entry {
			turn := []voice.Entry{{ID: store.NewID(), At: time.Now().UTC(), Role: chatmessage.RoleUser, Text: said}}
			require.NoError(t, a.SaveTurn(w.ctx, c, turn))
			return turn
		}
		status := func(v enduser.Status) { w.c.EndUser.UpdateOne(user).SetStatus(v).ExecX(w.ctx) }
		stored := func() []string {
			return w.c.ChatMessage.Query().Order(chatmessage.ByID()).Select(chatmessage.FieldText).StringsX(w.ctx)
		}

		ongoing := chat()
		save(ongoing, "before")
		status(enduser.StatusDisabled)
		withheld := save(ongoing, "while")
		fresh := chat()
		save(fresh, "while, in a new chat")
		require.NoError(t, a.SaveSummary(w.ctx, ongoing, ongoing.Key, "a summary with what was said"))
		require.Equal(t, []string{"before"}, stored())
		require.Equal(t, 1, w.c.ChatSession.Query().CountX(w.ctx))

		status(enduser.StatusActive)
		save(ongoing, "after")
		save(fresh, "after, in the new chat")
		require.Equal(t, []string{"before", "after", "after, in the new chat"}, stored())
		// A summary of the conversation would bring the withheld turn back.
		require.NoError(t, a.SaveSummary(w.ctx, ongoing, ongoing.Key, "a summary with what was said"))
		for _, session := range w.c.ChatSession.Query().AllX(w.ctx) {
			require.Empty(t, session.Summary)
		}
		require.NotContains(t, stored(), withheld[0].Text)
	})
}
