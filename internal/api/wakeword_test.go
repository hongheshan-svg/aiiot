package api_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"mime/multipart"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/auditlog"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/wakeword"
)

const (
	consentText = "2027-01"
	checkText   = "check-1"
)

func TestWakeWordsSQLite(t *testing.T) { parallel(t); wakeScenario(t, storetest.New(t)) }

func TestWakeWordsPostgres(t *testing.T) { parallel(t); wakeScenario(t, storetest.NewPostgres(t)) }

// modelFile is a multipart body with one file.
func modelFile(t *testing.T, data []byte) (string, []string) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	part, err := w.CreateFormFile("file", "model.bin")
	require.NoError(t, err)
	_, err = part.Write(data)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return b.String(), []string{"Content-Type", w.FormDataContentType()}
}

func wakeScenario(t *testing.T, s *store.Store) {
	var vendor atomic.Pointer[string]
	use := func(name string) { vendor.Store(&name) }
	use("first")
	w := newWorld(t, s, apitest.Options{WakeConsent: consentText, WakeCheckConsent: checkText,
		SpeechProvider: func(context.Context, uuid.UUID) (string, string, error) {
			if v := vendor.Load(); v != nil {
				return *v, "The " + *v + " company", nil
			}
			return "", "", nil
		}})
	account(t, w.e, w.f.id, "boss", iam.TenantAdmin)
	account(t, w.e, w.f.id, "eye", iam.Viewer)
	boss, _ := signIn(t, w.e, "boss")
	eye, _ := signIn(t, w.e, "eye")
	product := "/products/" + w.product.ID.String()
	nowhere := uuid.NewString()
	silent := w.db().Product.Create().SetKey("lamp").SetName("Lamp").SetCategory("generic").SetProtocol("xiaozhi").SaveX(w.f.ctx)
	mute := "/products/" + silent.ID.String()

	// Words.
	word := body{"text": "小鲸布丁", "language": "zh-CN"}
	wordID := expect(t, boss.do("POST", product+"/wake-words", word), 201, "").String("id")
	expect(t, boss.do("POST", product+"/wake-words", word), 409, "wake_word.exists")
	expect(t, boss.do("POST", mute+"/wake-words", word), 409, "wake_word.unsupported")
	expect(t, boss.do("POST", "/products/"+nowhere+"/wake-words", word), 404, "product.not_found")
	expect(t, boss.do("GET", product+"/wake-words", nil), 200, "")
	expect(t, boss.do("GET", mute+"/wake-words", nil), 409, "wake_word.unsupported")
	expect(t, boss.do("PATCH", "/wake-words/"+wordID, body{"status": "retired"}), 200, "")
	expect(t, boss.do("PATCH", "/wake-words/"+wordID, body{"status": "active"}), 200, "")
	expect(t, boss.do("PATCH", "/wake-words/"+nowhere, body{"status": "active"}), 404, "wake_word.not_found")

	// Versions of the model.
	version := body{"version": "1.0.0", "engine": "multinet_assets", "chip": "esp32s3", "notes": "first"}
	models := "/wake-words/" + wordID + "/models"
	modelID := expect(t, boss.do("POST", models, version), 201, "").String("id")
	model := "/wake-models/" + modelID
	expect(t, boss.do("POST", models, version), 409, "wake_model.exists")
	expect(t, boss.do("POST", "/wake-words/"+nowhere+"/models", version), 404, "wake_word.not_found")
	expect(t, boss.do("PATCH", model, body{"state": "released"}), 409, "wake_model.no_file")
	settings := body{"model_id": modelID, "sensitivity": "high", "second_check": true}
	expect(t, boss.do("PUT", product+"/wake-settings", settings), 422, "request.validation_failed")

	file, header := modelFile(t, []byte("assets pack"))
	uploaded := expect(t, boss.do("PUT", model+"/file", file, header...), 200, "")
	require.Len(t, uploaded.String("sha256"), 64)
	file, header = modelFile(t, []byte("a better assets pack"))
	require.NotEqual(t, uploaded.String("sha256"), expect(t, boss.do("PUT", model+"/file", file, header...), 200, "").String("sha256"))
	expect(t, boss.do("PUT", "/wake-models/"+nowhere+"/file", file, header...), 404, "wake_model.not_found")
	expect(t, boss.do("PUT", model+"/file", "{}"), 400, "request.malformed")
	big, bigHeader := modelFile(t, make([]byte, 16<<20+1))
	expect(t, boss.do("PUT", model+"/file", big, bigHeader...), 413, "upload.too_large")
	empty, emptyHeader := modelFile(t, nil)
	expect(t, boss.do("PUT", model+"/file", empty, emptyHeader...), 422, "request.validation_failed")
	expect(t, boss.do("PATCH", model, body{"state": "released", "notes": "tried"}), 200, "")
	expect(t, boss.do("PUT", model+"/file", file, header...), 409, "wake_model.wrong_state")
	expect(t, boss.do("PATCH", model, body{"state": "draft"}), 409, "wake_model.wrong_state")
	expect(t, boss.do("PATCH", "/wake-models/"+nowhere, body{"state": "released"}), 404, "wake_model.not_found")

	// What the product uses.
	got := expect(t, boss.do("GET", product+"/wake-settings", nil), 200, "")
	require.Equal(t, "medium", got.String("sensitivity"))
	require.Equal(t, false, got.JSON["second_check"], "off by default")
	expect(t, boss.do("PUT", product+"/wake-settings", settings), 200, "")
	expect(t, boss.do("PUT", product+"/wake-settings", settings), 200, "")
	expect(t, boss.do("GET", mute+"/wake-settings", nil), 409, "wake_word.unsupported")
	expect(t, boss.do("PUT", mute+"/wake-settings", body{"model_id": nil, "sensitivity": "low", "second_check": false}), 409, "wake_word.unsupported")
	expect(t, boss.do("GET", "/products/"+nowhere+"/wake-settings", nil), 404, "product.not_found")
	expect(t, boss.do("PATCH", model, body{"state": "withdrawn"}), 409, "wake_model.in_use")

	// The owner of a toy.
	parent, userID := w.parent("owner@example.com")
	other, otherID := w.parent("member@example.com")
	toy := w.db().Device.Create().SetProductID(w.product.ID).SetDeviceKey("02:00:00:00:00:01").SetStatus("active").SaveX(w.f.ctx)
	w.db().DeviceBinding.Create().SetDeviceID(toy.ID).SetUserID(userID).SetRole(devicebinding.RoleOwner).ExecX(w.f.ctx)
	w.db().DeviceBinding.Create().SetDeviceID(toy.ID).SetUserID(otherID).SetRole(devicebinding.RoleMember).ExecX(w.f.ctx)
	path := "/devices/" + toy.ID.String() + "/wake-word"
	view := expect(t, parent.do("GET", path, nil), 200, "")
	require.Equal(t, "high", view.String("sensitivity"))
	require.Equal(t, "小鲸布丁", view.String("phrase"))
	require.Equal(t, false, view.Object("recording")["granted"], "off by default")
	view = expect(t, parent.do("PUT", path+"/sensitivity", body{"sensitivity": "low"}), 200, "")
	require.Equal(t, "low", view.String("sensitivity"))
	require.Equal(t, false, view.JSON["applied_to_device"])
	require.Equal(t, "high", expect(t, parent.do("PUT", path+"/sensitivity", body{"sensitivity": nil}), 200, "").String("sensitivity"))
	expect(t, parent.do("PUT", path+"/sensitivity", body{"sensitivity": "loud"}), 422, "request.validation_failed")
	expect(t, parent.do("PUT", path+"/sensitivity", body{}), 422, "request.validation_failed")
	expect(t, parent.do("PUT", path+"/sensitivity", "{"), 400, "request.malformed")
	expect(t, other.do("PUT", path+"/sensitivity", body{"sensitivity": "low"}), 403, "device.owner_required")
	expect(t, other.do("GET", path, nil), 200, "")
	consent := path + "/recording-consent"
	agreed := body{"version": consentText}
	expect(t, parent.do("PUT", consent, body{"version": "2000-01"}), 409, "wake_recording.consent_outdated")
	expect(t, parent.do("PUT", consent, body{}), 422, "request.validation_failed")
	expect(t, parent.do("PUT", consent, "{"), 400, "request.malformed")
	expect(t, other.do("PUT", consent, agreed), 403, "device.owner_required")
	expect(t, other.do("DELETE", consent, nil), 403, "device.owner_required")
	stranger, _ := w.parent("stranger@example.com")
	lampToy := w.db().Device.Create().SetProductID(silent.ID).SetDeviceKey("02:00:00:00:00:02").SetStatus("active").SaveX(w.f.ctx)
	w.db().DeviceBinding.Create().SetDeviceID(lampToy.ID).SetUserID(userID).SetRole(devicebinding.RoleOwner).ExecX(w.f.ctx)
	lamp := "/devices/" + lampToy.ID.String() + "/wake-word"
	anon := w.anon
	for _, q := range []struct {
		method, path string
		in           any
	}{
		{"GET", "", nil}, {"PUT", "/sensitivity", body{"sensitivity": "low"}},
		{"PUT", "/recording-consent", agreed}, {"DELETE", "/recording-consent", nil},
		{"PUT", "/second-check-consent", agreed}, {"DELETE", "/second-check-consent", nil},
	} {
		expect(t, parent.do(q.method, lamp+q.path, q.in), 409, "wake_word.unsupported")
		expect(t, stranger.do(q.method, path+q.path, q.in), 404, "device.not_found")
		expect(t, anon.do(q.method, path+q.path, q.in), 401, "auth.token_invalid")
		expect(t, app{e: w.e, key: "nobody"}.do(q.method, path+q.path, q.in), 403, "app.unknown_key")
		expect(t, parent.do(q.method, "/devices/nonsense/wake-word"+q.path, q.in), 404, "device.not_found")
	}

	view = expect(t, parent.do("PUT", consent, agreed), 200, "")
	require.Equal(t, true, view.Object("recording")["granted"])
	expect(t, parent.do("PUT", consent, agreed), 200, "")

	// A recording, as the voice capability would make it.
	sealed := wakeword.New(w.s, w.e.Blob, w.e.Sealer, w.devices, nil, wakeword.Options{ConsentVersion: consentText})
	record := func() bool {
		p, err := sealed.Profile(w.f.ctx, toy.ID)
		require.NoError(t, err)
		saved, err := sealed.Record(w.f.ctx, p, make([]int16, 16000), 16000)
		require.NoError(t, err)
		return saved
	}
	require.True(t, record())
	require.Equal(t, float64(1), expect(t, parent.do("GET", path, nil), 200, "").Object("recording")["count"])
	require.Equal(t, float64(0), expect(t, other.do("GET", path, nil), 200, "").Object("recording")["count"], "the owner's to know")

	// Operators see counts; audio takes a permission of its own.
	counts := expect(t, eye.do("GET", product+"/wake-recordings", nil), 200, "")
	require.Equal(t, float64(1), counts.JSON["recordings"])
	require.Equal(t, float64(1), counts.JSON["consenting_devices"])
	expect(t, boss.do("GET", mute+"/wake-recordings", nil), 409, "wake_word.unsupported")
	expect(t, boss.do("GET", "/products/"+nowhere+"/wake-recordings", nil), 404, "product.not_found")
	expect(t, boss.do("GET", product+"/wake-samples", nil), 403, "admin.permission_denied")
	self := expect(t, boss.do("GET", "/me", nil), 200, "").String("id")
	account(t, w.e, uuid.Nil, "root", iam.PlatformAdmin)
	root, _ := signIn(t, w.e, "root")
	root.tenant = w.f.id.String()
	expect(t, root.do("PATCH", "/accounts/"+self, body{"grants": []string{"wake_recording.export"}}), 200, "")
	list := expect(t, boss.do("GET", product+"/wake-samples", nil), 200, "")
	items := list.JSON["items"].([]any)
	require.Len(t, items, 1)
	sample := "/wake-samples/" + items[0].(map[string]any)["id"].(string)
	expect(t, boss.do("GET", mute+"/wake-samples", nil), 409, "wake_word.unsupported")
	expect(t, boss.do("GET", "/products/"+nowhere+"/wake-samples", nil), 404, "product.not_found")
	expect(t, boss.do("GET", "/wake-samples/"+nowhere, nil), 404, "wake_recording.not_found")
	exported := expect(t, boss.do("GET", sample, nil), 200, "")
	wav, err := base64.StdEncoding.DecodeString(exported.String("audio"))
	require.NoError(t, err)
	decoded, err := audio.ReadWAV(bytes.NewReader(wav))
	require.NoError(t, err)
	require.Len(t, decoded.Samples, 16000)
	require.Equal(t, 1, w.db().AuditLog.Query().Where(auditlog.Action("wake_recording.export")).CountX(w.f.ctx))

	// Withdrawn: gone at once.
	expect(t, parent.do("DELETE", consent, nil), 204, "")
	expect(t, parent.do("DELETE", consent, nil), 204, "")
	expect(t, boss.do("GET", sample, nil), 404, "wake_recording.not_found")
	require.False(t, record())
	require.Equal(t, 1, w.db().AuditLog.Query().Where(auditlog.Action("wake_recording.consent_grant")).CountX(w.f.ctx))
	require.Equal(t, 1, w.db().AuditLog.Query().Where(auditlog.Action("wake_recording.consent_revoke")).CountX(w.f.ctx))

	// Disabling the account deletes what was recorded and ends both consents;
	// enabling brings nothing back.
	expect(t, boss.do("PUT", product+"/wake-settings", settings), 200, "")
	second := path + "/second-check-consent"
	checkAgreed := body{"version": checkText, "provider": "first"}
	state := func(r apitest.Response, consent, want string, reason any) {
		require.Equal(t, want, r.Object(consent)["state"], consent)
		require.Equal(t, reason, r.Object(consent)["lapsed_reason"], consent)
	}
	state(expect(t, parent.do("GET", path, nil), 200, ""), "second_check", "none", nil)
	expect(t, parent.do("PUT", second, body{"version": checkText}), 422, "request.validation_failed")
	expect(t, parent.do("PUT", second, body{"version": checkText, "provider": "second"}), 409, "wake_check.provider_changed")
	require.Zero(t, w.db().WakeCheckConsent.Query().CountX(w.f.ctx), "nothing was recorded")
	expect(t, parent.do("PUT", second, body{"version": "old", "provider": "first"}), 409, "wake_check.consent_outdated")
	expect(t, parent.do("PUT", second, body{}), 422, "request.validation_failed")
	expect(t, parent.do("PUT", second, "{"), 400, "request.malformed")
	expect(t, other.do("PUT", second, body{"version": checkText, "provider": "first"}), 403, "device.owner_required")
	expect(t, other.do("DELETE", second, nil), 403, "device.owner_required")
	view = expect(t, parent.do("PUT", second, checkAgreed), 200, "")
	require.Equal(t, true, view.Object("second_check")["granted"])
	require.Equal(t, "speech_provider", view.Object("second_check")["sent_to"])
	require.Equal(t, "The first company", view.Object("second_check")["provider_name"])
	require.Equal(t, false, view.Object("second_check")["kept_by_platform"])
	require.Equal(t, "first", view.Object("second_check")["provider_id"])
	state(view, "second_check", "given", nil)
	// Another provider: the parent has not agreed to that one.
	use("second")
	view = expect(t, parent.do("GET", path, nil), 200, "")
	require.Equal(t, false, view.Object("second_check")["granted"])
	require.Equal(t, "The second company", view.Object("second_check")["provider_name"])
	state(view, "second_check", "lapsed", "provider_changed")
	state(expect(t, other.do("GET", path, nil), 200, ""), "second_check", "none", nil)
	expect(t, parent.do("PUT", second, checkAgreed), 409, "wake_check.provider_changed")
	later := wakeword.New(w.s, w.e.Blob, w.e.Sealer, w.devices, nil, wakeword.Options{CheckConsentVersion: "check-2"})
	why, err := later.CheckLapsed(w.f.ctx, toy.ID, "first")
	require.NoError(t, err)
	require.Equal(t, wakeword.TextChanged, why)
	vendor.Store(nil)
	require.Equal(t, false, expect(t, parent.do("GET", path, nil), 200, "").Object("second_check")["available"])
	expect(t, parent.do("PUT", second, checkAgreed), 409, "wake_check.unavailable")
	use("first")
	require.Equal(t, true, expect(t, parent.do("GET", path, nil), 200, "").Object("second_check")["granted"])

	// What was recorded under an earlier text is told, and covered only if asked.
	expect(t, parent.do("DELETE", consent, nil), 204, "")
	older := wakeword.New(w.s, w.e.Blob, w.e.Sealer, w.devices, nil, wakeword.Options{ConsentVersion: "2026-01"})
	_, err = older.Grant(w.f.ctx, userID, toy.ID, "2026-01", false, func(context.Context) error { return nil })
	require.NoError(t, err)
	under, err := older.Profile(w.f.ctx, toy.ID)
	require.NoError(t, err)
	saved, err := older.Record(w.f.ctx, under, make([]int16, 160), 16000)
	require.NoError(t, err)
	require.True(t, saved)
	earlier := func(r apitest.Response, n float64, covered bool) {
		require.Equal(t, n, r.Object("recording")["earlier_count"])
		require.Equal(t, covered, r.Object("recording")["earlier_covered"])
	}
	view = expect(t, parent.do("GET", path, nil), 200, "")
	earlier(view, 1, false)
	state(view, "recording", "lapsed", "text_changed")
	require.Equal(t, false, view.Object("recording")["granted"])
	require.Equal(t, float64(180), view.Object("recording")["retention_days"])
	// Lapsed is told with nothing recorded too.
	require.Equal(t, 1, w.db().WakeSample.Delete().ExecX(w.f.ctx))
	state(expect(t, parent.do("GET", path, nil), 200, ""), "recording", "lapsed", "text_changed")
	saved, err = older.Record(w.f.ctx, under, make([]int16, 160), 16000)
	require.NoError(t, err)
	require.True(t, saved)
	earlier(expect(t, parent.do("PUT", consent, agreed), 200, ""), 1, false)
	exportable := func() int {
		return len(expect(t, boss.do("GET", product+"/wake-samples", nil), 200, "").JSON["items"].([]any))
	}
	require.Zero(t, exportable())
	earlier(expect(t, parent.do("PUT", consent, body{"version": consentText, "include_earlier": true}), 200, ""), 1, true)
	require.Equal(t, 1, exportable())
	require.Equal(t, float64(1), expect(t, eye.do("GET", product+"/wake-recordings", nil), 200, "").JSON["second_check_devices"])
	expect(t, parent.do("DELETE", second, nil), 204, "")
	expect(t, parent.do("PUT", second, checkAgreed), 200, "")
	expect(t, parent.do("PUT", consent, agreed), 200, "")
	require.True(t, record())
	require.Equal(t, 1, w.db().AuditLog.Query().Where(auditlog.Action("wake_check.consent_revoke")).CountX(w.f.ctx))

	user := "/app-users/" + userID.String()
	expect(t, boss.do("PATCH", user, body{"status": "disabled"}), 200, "")
	require.Zero(t, w.db().WakeSample.Query().CountX(w.f.ctx))
	require.Zero(t, w.db().BlobDeletion.Query().CountX(w.f.ctx), "the objects are gone")
	for _, c := range w.db().WakeConsent.Query().AllX(w.f.ctx) {
		require.NotNil(t, c.RevokedAt)
	}
	for _, c := range w.db().WakeCheckConsent.Query().AllX(w.f.ctx) {
		require.NotNil(t, c.RevokedAt)
	}
	require.NotZero(t, w.db().DeviceBinding.Query().CountX(w.f.ctx), "the rest stays")
	expect(t, boss.do("PATCH", user, body{"status": "active"}), 200, "")
	parent = w.anon.as(expect(t, w.anon.do("POST", "/auth/email/login",
		body{"email": "owner@example.com", "password": userPassword}), 200, ""))
	view = expect(t, parent.do("GET", path, nil), 200, "")
	require.Equal(t, false, view.Object("second_check")["granted"])
	require.Equal(t, false, view.Object("recording")["granted"])
	expect(t, boss.do("PUT", product+"/wake-settings", body{"model_id": nil, "sensitivity": "medium", "second_check": false}), 200, "")
	require.Equal(t, false, expect(t, parent.do("GET", path, nil), 200, "").Object("second_check")["available"])
	expect(t, parent.do("PUT", second, checkAgreed), 409, "wake_check.unavailable")
	expect(t, boss.do("PUT", product+"/wake-settings", settings), 200, "")

	// Statistics.
	p, err := sealed.Profile(w.f.ctx, toy.ID)
	require.NoError(t, err)
	require.NoError(t, sealed.Count(w.f.ctx, p, wakeword.Counts{Wakes: 2, FollowedSpeech: 1, CheckRejected: 1}))
	require.NoError(t, sealed.Count(w.f.ctx, p, wakeword.Counts{Wakes: 1, FollowedSilence: 1}))
	stats := expect(t, eye.do("GET", product+"/wake-statistics", nil), 200, "")
	require.Len(t, stats.JSON["items"], 1)
	require.Equal(t, float64(3), stats.Object("totals")["wakes"])
	require.Equal(t, float64(1), stats.Object("totals")["followed_by_nothing"])
	expect(t, boss.do("GET", product+"/wake-statistics?from=yesterday", nil), 422, "request.validation_failed")
	expect(t, boss.do("GET", mute+"/wake-statistics", nil), 409, "wake_word.unsupported")
	expect(t, boss.do("GET", "/products/"+nowhere+"/wake-statistics", nil), 404, "product.not_found")

	// Delivery: a device that offers the tool of the firmware, and one that does
	// not.
	send := "/devices/" + toy.ID.String() + "/wake-model"
	key := func(n string) []string { return []string{"Idempotency-Key", "delivery-" + n} }
	expect(t, boss.do("POST", send, body{"wait_seconds": 0}, key("1")...), 409, "wake_model.not_deliverable")
	require.NoError(t, device.SaveServices(w.f.ctx, w.s, toy.ID, []core.ServiceSpec{{ID: "self.assets.set_download_url",
		Source: "mcp", Hidden: true, UserOnly: true,
		InputSchema: []byte(`{"type":"object","properties":{"url":{"type":"string"}},"required":["url"]}`)}}))
	sent := expect(t, boss.do("POST", send, body{"wait_seconds": 0}, key("2")...), 200, "")
	require.Equal(t, "queued", sent.String("outcome"))
	command := w.db().PendingCommand.Query().OnlyX(w.f.ctx)
	require.Equal(t, "pending", string(command.Status))
	require.Contains(t, string(command.Arguments), "https://files.example.com/")
	expect(t, boss.do("POST", send, body{"wait_seconds": 1}, key("2")...), 409, "request.idempotency_conflict")
	expect(t, boss.do("POST", "/devices/"+nowhere+"/wake-model", body{}, key("3")...), 404, "device.not_found")
	expect(t, boss.do("POST", "/devices/"+lampToy.ID.String()+"/wake-model", body{}, key("4")...), 409, "wake_word.unsupported")
	release := w.e.KV.Hold()
	done := make(chan apitest.Response)
	go func() { done <- boss.do("POST", send, body{"wait_seconds": 0}, key("5")...) }()
	release.Wait()
	expect(t, boss.do("POST", send, body{"wait_seconds": 0}, key("5")...), 503, "server.unavailable")
	release.Release()
	expect(t, <-done, 200, "")
	w.db().Device.UpdateOneID(toy.ID).SetStatus("disabled").ExecX(w.f.ctx)
	expect(t, boss.do("POST", send, body{}, key("6")...), 409, "device.disabled")
	w.db().Device.UpdateOneID(toy.ID).SetStatus("active").ExecX(w.f.ctx)

	// Another model for the product, and the old one can go.
	expect(t, boss.do("PUT", product+"/wake-settings", body{"model_id": nil, "sensitivity": "medium", "second_check": false}), 200, "")
	expect(t, boss.do("PATCH", model, body{"state": "withdrawn"}), 200, "")
	expect(t, boss.do("PATCH", model, body{"state": "released"}), 409, "wake_model.wrong_state")
	require.Zero(t, w.db().PendingCommand.Query().Where(pendingcommand.StatusEQ(pendingcommand.StatusPending)).CountX(w.f.ctx),
		"what was queued to send the withdrawn model is cancelled")

	// Deleting the account ends the consent and deletes what was recorded.
	expect(t, parent.do("PUT", consent, agreed), 200, "")
	require.True(t, record())
	held, err := sealed.Profile(w.f.ctx, toy.ID)
	require.NoError(t, err)
	expect(t, parent.do("DELETE", "/me", body{"password": userPassword}), 204, "")
	require.Zero(t, w.db().WakeSample.Query().CountX(w.f.ctx))
	for _, c := range w.db().WakeConsent.Query().AllX(w.f.ctx) {
		require.NotNil(t, c.RevokedAt)
	}
	saved, err = sealed.Record(w.f.ctx, held, make([]int16, 160), 16000)
	require.NoError(t, err)
	require.False(t, saved)
	require.Zero(t, w.db().BlobDeletion.Query().CountX(w.f.ctx))
}
