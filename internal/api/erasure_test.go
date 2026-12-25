package api_test

import (
	"bytes"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/chatmessage"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voice"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func TestEraseAppUser(t *testing.T) {
	parallel(t)
	storetest.Each(t, erasureScenario)
}

func erasureScenario(t *testing.T, s *store.Store) {
	w := newWorld(t, s, apitest.Options{})
	other := newTenant(t, w.e, "other")
	signedIn := func(tenant uuid.UUID, name string, role iam.Role) admin {
		account(t, w.e, tenant, name, role)
		a, _ := signIn(t, w.e, name)
		return a
	}
	boss := signedIn(w.f.id, "boss", iam.TenantAdmin)
	ops := signedIn(w.f.id, "ops", iam.Operator)
	eye := signedIn(w.f.id, "eye", iam.Viewer)
	stranger := signedIn(other.id, "stranger", iam.TenantAdmin)

	const email = "mum@example.com"
	a, userID := w.parent(email)
	device := w.bind(a, "aa:01")
	address := expect(t, a.upload(t, pngImage(t, 20, 20)), 201, "").String("url")
	expect(t, a.do("PATCH", "/me", body{"avatar_url": address}), 200, "")
	clone := w.cloned(userID, "C1", voice.StatusReady)
	expect(t, a.do("POST", "/agents", body{"name": "x", "persona_prompt": "x", "voice_id": clone.ID.String()}), 201, "")
	expect(t, a.do("POST", "/members", body{"name": "Ann", "role": "child"}), 201, "")
	_, err := w.e.Blob.Put(t.Context(), "audio/1.wav", bytes.NewReader([]byte("wave")), 4, blob.PutOptions{})
	require.NoError(t, err)
	chat := w.db().ChatSession.Create().SetDeviceID(uuid.MustParse(device)).SetUserID(userID).SaveX(w.f.ctx)
	w.db().ChatMessage.Create().SetSession(chat).SetRole(chatmessage.RoleUser).SetAudioKey("audio/1.wav").ExecX(w.f.ctx)
	avatarKey := w.objectKey(address)

	id := userID.String()
	path := "/app-users/" + id + "/erase"
	confirm := body{"confirm_user_id": id}
	key := []string{"Idempotency-Key", "erase-0001"}
	// Disabled accounts are deleted too.
	expect(t, boss.do("PATCH", "/app-users/"+id, body{"status": "disabled"}), 200, "")

	expect(t, ops.do("POST", path, confirm, key...), 403, "admin.permission_denied")
	expect(t, eye.do("POST", path, confirm, key...), 403, "admin.permission_denied")
	expect(t, stranger.do("POST", path, confirm, key...), 404, "app_user.not_found")
	require.Contains(t, refusedFields(expect(t, boss.do("POST", path, confirm), 422, "request.validation_failed")), "Idempotency-Key")
	for _, in := range []body{{}, {"confirm_user_id": uuid.NewString()}, {"confirm_user_id": "yes"}} {
		expect(t, boss.do("POST", path, in, key...), 422, "request.validation_failed")
	}
	require.Equal(t, enduser.StatusDisabled, w.db().EndUser.GetX(w.f.ctx, userID).Status)

	expect(t, boss.do("POST", path, confirm, key...), 204, "")
	expect(t, boss.do("POST", path, confirm, key...), 204, "")
	expect(t, boss.do("POST", path, `{"confirm_user_id": "`+id+`" }`, key...), 409, "request.idempotency_conflict")
	expect(t, boss.do("POST", path, confirm, "Idempotency-Key", "erase-0002"), 404, "app_user.not_found")
	expect(t, boss.do("GET", "/app-users/"+id, nil), 404, "app_user.not_found")
	require.Empty(t, entries(expect(t, boss.do("GET", "/app-users", nil), 200, "")))

	u := w.db().EndUser.GetX(w.f.ctx, userID)
	require.Equal(t, enduser.StatusDeleted, u.Status)
	require.Nil(t, u.Email)
	require.Nil(t, u.DisabledAt)
	require.Zero(t, w.db().DeviceBinding.Query().CountX(w.f.ctx))
	require.Zero(t, w.db().Agent.Query().CountX(w.f.ctx))
	require.Zero(t, w.db().Voice.Query().CountX(w.f.ctx))
	require.Zero(t, w.db().FamilyMember.Query().CountX(w.f.ctx))
	require.Zero(t, w.db().ImageUpload.Query().CountX(w.f.ctx))
	require.Zero(t, w.db().ChatSession.Query().CountX(w.f.ctx))
	require.Zero(t, w.db().ChatMessage.Query().CountX(w.f.ctx))
	require.Zero(t, w.db().RefreshToken.Query().CountX(w.f.ctx))
	for _, k := range []string{"audio/1.wav", "samples/C1.mp3", avatarKey} {
		_, err := w.e.Blob.Stat(t.Context(), k)
		require.Error(t, err, k)
	}

	log := expect(t, boss.do("GET", "/audit-logs?action=app_user.erase", nil), 200, "")
	require.Len(t, entries(log), 1)
	require.Equal(t, id, entries(log)[0]["target_id"])
	require.Equal(t, "boss", entries(log)[0]["actor_name"])
	require.Equal(t, map[string]any{"reason": "user_request"}, entries(log)[0]["detail"])
	require.NotContains(t, string(log.Raw), email)
}
