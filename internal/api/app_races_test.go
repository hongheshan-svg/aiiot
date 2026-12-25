package api_test

// What a request that was under way finds when the account or the binding it
// relied on has gone: the checks made inside the transactions that write.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/devicecontrol"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/imagestore"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func TestAppGoneMeanwhile(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{})
		a, userID := w.parent("mum@example.com")
		id := uuid.MustParse(w.bind(a, "aa:01"))
		control := devicecontrol.New(s, w.devices, w.e.Bus, nil, 0)
		d := w.db().Device.Query().Where(entdevice.ID(id)).WithProduct().OnlyX(w.f.ctx)
		volume := map[string]json.RawMessage{"volume": json.RawMessage(`5`)}

		_, dadID := w.parent("dad@example.com")
		w.member(id.String(), dadID)
		ran := false
		run := func(context.Context) error { ran = true; return nil }
		require.ErrorIs(t, w.devices.WhileBound(w.f.ctx, dadID, id, true, run), device.ErrNotBound)
		require.False(t, ran)

		// Unbound between the check of the request and its write.
		expect(t, a.do("DELETE", "/devices/"+id.String()+"/binding", nil), 204, "")
		_, err := control.SetProperties(w.f.ctx, userID, d, volume)
		require.ErrorIs(t, err, device.ErrNotBound)
		require.Zero(t, w.db().DeviceShadow.Query().CountX(w.f.ctx))
		require.Zero(t, w.db().PendingCommand.Query().CountX(w.f.ctx))
		require.ErrorIs(t, w.devices.WhileBound(w.f.ctx, userID, id, true, run), device.ErrNotBound)

		// Deleted between authentication and the write.
		_, code := w.code("aa:02")
		expect(t, a.do("DELETE", "/me", nil), 204, "")
		_, err = w.devices.Bind(w.f.ctx, code, userID, "Bear")
		require.ErrorIs(t, err, iam.ErrTokenInvalid)
		_, err = w.devices.Confirm(w.f.ctx, code, &userID)
		require.ErrorIs(t, err, iam.ErrTokenInvalid)
		left := w.db().Device.Query().Where(entdevice.DeviceKey("aa:02")).OnlyX(w.f.ctx)
		require.Equal(t, entdevice.StatusInactive, left.Status)
		require.Empty(t, left.Name)

		images := imagestore.New(s, w.e.Blob, nil, w.e.Clock.Now)
		_, err = images.Save(w.f.ctx, userID, pngImage(t, 4, 4))
		require.ErrorIs(t, err, iam.ErrTokenInvalid)
		require.Zero(t, w.db().ImageUpload.Query().CountX(w.f.ctx))

		nickname := "back"
		_, err = w.e.Accounts.UpdateUser(w.f.ctx, userID, iam.UserUpdate{Nickname: &nickname})
		require.ErrorIs(t, err, iam.ErrTokenInvalid)
		require.Empty(t, w.db().EndUser.GetX(w.f.ctx, userID).Nickname)
	})
}

func TestAppConcurrentPropertyChanges(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{})
		a, _ := w.parent("mum@example.com")
		dad, dadID := w.parent("dad@example.com")
		id := w.bind(a, "aa:01")
		w.member(id, dadID)

		var wg sync.WaitGroup
		for i, in := range []body{{"volume": 5}, {"gain": 2}, {"light": true}, {"label": "x"}, {"theme": "dark"}, {"volume": 10}} {
			who := []app{a, dad}[i%2]
			wg.Go(func() { expect(t, who.do("PUT", "/devices/"+id+"/properties", in), 200, "") })
		}
		wg.Wait()

		waiting := w.db().PendingCommand.Query().Where(pendingcommand.StatusEQ(pendingcommand.StatusPending)).AllX(w.f.ctx)
		require.Len(t, waiting, 1)
		desired, err := json.Marshal(w.db().DeviceShadow.Query().OnlyX(w.f.ctx).Desired)
		require.NoError(t, err)
		require.JSONEq(t, string(desired), string(waiting[0].Arguments))
	})
}

// stuck is an object store that can refuse to delete.
type stuck struct {
	blob.Store
	refuse bool
}

func (s *stuck) Delete(ctx context.Context, key string) error {
	if s.refuse {
		return errors.New("the object store is away")
	}
	return s.Store.Delete(ctx, key)
}

func TestAppDiscardedObjects(t *testing.T) {
	parallel(t)
	storetest.Each(t, func(t *testing.T, s *store.Store) {
		w := newWorld(t, s, apitest.Options{})
		put := func(key string) {
			_, err := w.e.Blob.Put(t.Context(), key, strings.NewReader("x"), 1, blob.PutOptions{})
			require.NoError(t, err)
		}
		exists := func(key string) bool {
			_, err := w.e.Blob.Stat(t.Context(), key)
			return err == nil
		}
		objects := &stuck{Store: w.e.Blob}
		bin := blobtrash.Bin{Store: s, Blob: objects}

		// A client that has hung up does not stop the removal.
		put("a")
		require.NoError(t, bin.Discard(w.f.ctx, "a", ""))
		gone, cancel := context.WithCancel(w.f.ctx)
		cancel()
		bin.Empty(gone, "a")
		require.False(t, exists("a"))
		require.Zero(t, w.db().BlobDeletion.Query().CountX(w.f.ctx))

		// What cannot be removed stays recorded and is tried again.
		put("b")
		objects.refuse = true
		require.NoError(t, bin.Discard(w.f.ctx, "b"))
		bin.Empty(w.f.ctx, "b")
		n, err := blobtrash.Sweep(w.f.ctx, s, objects)
		require.Error(t, err)
		require.Zero(t, n)
		require.True(t, exists("b"))
		require.Equal(t, 1, w.db().BlobDeletion.Query().CountX(w.f.ctx))
		objects.refuse = false
		n, err = blobtrash.Sweep(w.f.ctx, s, objects)
		require.NoError(t, err)
		require.Equal(t, 1, n)
		require.False(t, exists("b"))
		require.Zero(t, w.db().BlobDeletion.Query().CountX(w.f.ctx))
	})
}
