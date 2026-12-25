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
