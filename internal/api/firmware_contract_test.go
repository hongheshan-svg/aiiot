package api_test

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicebinding"
)

func firmwareForm(t *testing.T, content []byte, fields map[string]string) ([]byte, string) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for k, v := range fields {
		require.NoError(t, w.WriteField(k, v))
	}
	if content != nil {
		part, err := w.CreateFormFile("file", "firmware.bin")
		require.NoError(t, err)
		_, err = part.Write(content)
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return b.Bytes(), w.FormDataContentType()
}

// toy adds an active toy of a product, as one that has checked in.
func (w *consoleWorld) toy(product string) string {
	w.t.Helper()
	d, err := w.e.Store.Client(w.f.ctx).Device.Create().SetProductID(uuid.MustParse(product)).SetDeviceKey("a").
		SetStatus(entdevice.StatusActive).SetFirmwareVersion("1.0.0").Save(w.f.ctx)
	require.NoError(w.t, err)
	return d.ID.String()
}

// The console from an upload to a campaign and the upgrade of one device.
func firmwareScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	toy := w.product(body{"name": "Toy", "category": "ai_toy", "protocol": "xiaozhi", "capabilities": []string{}})
	d := w.toy(toy)
	nothing := uuid.NewString()

	upload := func(content []byte, fields map[string]string) apitest.Response {
		t.Helper()
		b, kind := firmwareForm(t, content, fields)
		return w.boss.do("POST", "/firmware", b, "Content-Type", kind)
	}
	fields := func(version string) map[string]string {
		return map[string]string{"product_id": toy, "version": version, "kind": "binary",
			"release_notes": `{"en":"Better","zh-CN":"更好"}`}
	}
	f := expect(t, upload([]byte("image one"), fields("1.1.0")), 201, "").String("id")
	expect(t, upload([]byte("image one"), fields("1.1.0")), 409, "firmware.already_exists")
	expect(t, upload([]byte("image"), fields("one")), 422, "request.validation_failed")
	expect(t, upload(nil, fields("1.2.0")), 422, "request.validation_failed")
	expect(t, upload(make([]byte, 33<<20), fields("1.2.0")), 413, "firmware.too_large")
	expect(t, w.boss.do("POST", "/firmware", "{}"), 400, "request.malformed")

	expect(t, w.boss.do("GET", "/firmware?product_id="+toy+"&status=draft", nil), 200, "")
	expect(t, w.boss.do("GET", "/firmware?limit=0", nil), 422, "request.validation_failed")
	expect(t, w.boss.do("GET", "/firmware/"+f, nil), 200, "")
	expect(t, w.boss.do("GET", "/firmware/"+nothing, nil), 404, "firmware.not_found")
	expect(t, w.boss.do("PATCH", "/firmware/"+f, body{"release_notes": body{"en": "Best"}}), 200, "")
	expect(t, w.boss.do("PATCH", "/firmware/"+f, body{"release_notes": body{"_": "x"}}), 422, "request.validation_failed")
	expect(t, w.boss.do("PATCH", "/firmware/"+nothing, body{"release_notes": body{}}), 404, "firmware.not_found")
	expect(t, w.boss.do("DELETE", "/firmware/"+nothing, nil), 404, "firmware.not_found")
	expect(t, w.boss.do("POST", "/firmware/"+nothing+"/release", nil), 404, "firmware.not_found")
	expect(t, w.boss.do("POST", "/firmware/"+nothing+"/withdraw", nil), 404, "firmware.not_found")

	// What can be upgraded and how large a file may be is said, not guessed.
	require.Equal(t, true, expect(t, w.boss.do("GET", "/products/"+toy, nil), 200, "").JSON["takes_firmware"])
	takes := map[string]any{}
	for _, p := range expect(t, w.boss.do("GET", "/catalog", nil), 200, "").JSON["protocols"].([]any) {
		takes[p.(map[string]any)["key"].(string)] = p.(map[string]any)["takes_firmware"]
	}
	require.Equal(t, true, takes["xiaozhi"])
	require.Equal(t, true, takes["dtu"])
	require.EqualValues(t, 32<<20, expect(t, w.boss.do("GET", "/firmware-limits", nil), 200, "").JSON["max_size"])

	// A campaign needs a released firmware.
	campaign := body{"firmware_id": f, "target": "percent", "percent": 100, "name": "First"}
	expect(t, w.boss.do("POST", "/firmware-campaigns", campaign), 409, "firmware.wrong_status")
	expect(t, w.boss.do("POST", "/firmware/"+f+"/release", nil), 200, "")
	expect(t, w.boss.do("DELETE", "/firmware/"+f, nil), 409, "firmware.wrong_status")
	draft := expect(t, upload([]byte("image two"), fields("1.2.0")), 201, "").String("id")
	expect(t, w.boss.do("DELETE", "/firmware/"+draft, nil), 204, "")

	release := w.e.KV.Hold()
	done := make(chan apitest.Response)
	go func() { done <- w.boss.do("POST", "/firmware-campaigns", campaign, "Idempotency-Key", "running-0001") }()
	release.Wait()
	expect(t, w.boss.do("POST", "/firmware-campaigns", campaign, "Idempotency-Key", "running-0001"), 503, "server.unavailable")
	release.Release()
	k := "/firmware-campaigns/" + expect(t, <-done, 201, "").String("id")
	expect(t, w.boss.do("POST", "/firmware-campaigns", body{"firmware_id": nothing, "target": "all"}), 422,
		"request.validation_failed")
	unnamed := expect(t, w.boss.do("POST", "/firmware-campaigns", body{"firmware_id": f, "target": "all"}), 201, "")
	require.Empty(t, unnamed.String("name"))
	expect(t, w.boss.do("GET", "/firmware-campaigns", nil), 200, "")
	expect(t, w.boss.do("GET", "/firmware-campaigns?limit=0", nil), 422, "request.validation_failed")
	expect(t, w.boss.do("GET", k, nil), 200, "")
	expect(t, w.boss.do("GET", k+"/devices?status=failed", nil), 200, "")
	expect(t, w.boss.do("GET", k+"/devices?status=lost", nil), 422, "request.validation_failed")
	gone := "/firmware-campaigns/" + nothing
	for _, q := range []struct{ method, path string }{{"GET", ""}, {"PATCH", ""}, {"POST", "/start"}, {"POST", "/pause"},
		{"POST", "/resume"}, {"POST", "/end"}, {"GET", "/devices"}} {
		var in any
		if q.method == "PATCH" {
			in = body{"name": "x"}
		}
		expect(t, w.boss.do(q.method, gone+q.path, in), 404, "firmware.campaign_not_found")
	}
	expect(t, w.boss.do("POST", k+"/pause", nil), 409, "firmware.wrong_status")
	expect(t, w.boss.do("POST", k+"/resume", nil), 409, "firmware.wrong_status")
	expect(t, w.boss.do("POST", k+"/start", nil), 200, "")
	expect(t, w.boss.do("POST", k+"/pause", nil), 200, "")
	expect(t, w.boss.do("POST", k+"/start", nil), 409, "firmware.wrong_status")
	expect(t, w.boss.do("POST", k+"/resume", nil), 200, "")
	expect(t, w.boss.do("PATCH", k, body{"percent": 50}), 200, "")
	expect(t, w.boss.do("PATCH", k, body{"percent": 101}), 422, "request.validation_failed")
	expect(t, w.boss.do("PATCH", k, body{}), 422, "request.validation_failed")
	expect(t, w.boss.do("POST", k+"/end", nil), 200, "")
	expect(t, w.boss.do("PATCH", k, body{"name": "x"}), 409, "firmware.wrong_status")

	// How many devices run what.
	c := w.e.Store.Client(w.f.ctx)
	for key, v := range map[string]struct {
		board, version string
		parts          map[string]string
		status         entdevice.Status
	}{
		"b": {"", "1.0.0", nil, entdevice.StatusActive},
		"c": {"big", "1.0.0", map[string]string{"modem": "2.0"}, entdevice.StatusActive},
		"d": {"big", "1.1.0", map[string]string{"modem": "2.0"}, entdevice.StatusActive},
		"e": {"big", "0.9.0", map[string]string{"modem": "1.0"}, entdevice.StatusDisabled},
		"f": {"", "", nil, entdevice.StatusInactive},
	} {
		require.NoError(t, c.Device.Create().SetProductID(uuid.MustParse(toy)).SetDeviceKey(key).SetStatus(v.status).
			SetBoardType(v.board).SetFirmwareVersion(v.version).SetComponentVersions(v.parts).Exec(w.f.ctx))
	}
	running := func(query string) []string {
		var out []string
		for _, v := range expect(t, w.boss.do("GET", "/firmware-versions"+query, nil), 200, "").JSON["items"].([]any) {
			v := v.(map[string]any)
			require.Equal(t, toy, v["product_id"])
			out = append(out, fmt.Sprintf("%v/%v/%v=%v", v["component"], v["board_type"], v["version"], v["devices"]))
		}
		return out
	}
	// Those of another tenant are not counted.
	other := newTenant(t, w.e, "elsewhere")
	foreign := c.Product.Create().SetKey("elsewhere").SetName("p").SetCategory("generic").SetProtocol("xiaozhi").SaveX(other.ctx)
	c.Device.Create().SetProductID(foreign.ID).SetDeviceKey("z").SetStatus(entdevice.StatusActive).
		SetFirmwareVersion("1.0.0").SaveX(other.ctx)
	want := []string{"//1.0.0=2", "/big/1.0.0=1", "/big/1.1.0=1", "modem/big/2.0=2"}
	require.Equal(t, want, running(""))
	require.Equal(t, want, running("?product_id="+toy))
	require.Empty(t, running("?product_id="+nothing))
	expect(t, w.boss.do("GET", "/firmware-versions?product_id=x", nil), 422, "request.validation_failed")

	// One device.
	path := "/devices/" + d + "/firmware"
	state := expect(t, w.boss.do("GET", path, nil), 200, "")
	require.Len(t, state.JSON["available"], 1)
	require.Equal(t, "1.1.0", state.JSON["available"].([]any)[0].(map[string]any)["version"])
	require.Equal(t, "", state.String("blocked"))
	expect(t, w.boss.do("GET", "/devices/"+nothing+"/firmware", nil), 404, "device.not_found")
	expect(t, w.boss.do("POST", "/devices/"+nothing+"/firmware/upgrade", body{}), 404, "device.not_found")
	expect(t, w.boss.do("POST", "/devices/"+nothing+"/firmware/cancel", nil), 404, "device.not_found")
	expect(t, w.boss.do("POST", path+"/cancel", nil), 409, "firmware.nothing_to_upgrade")
	expect(t, w.boss.do("POST", path+"/upgrade", body{"firmware_id": nothing}), 422, "request.validation_failed")

	release = w.e.KV.Hold()
	go func() { done <- w.boss.do("POST", path+"/upgrade", body{}, "Idempotency-Key", "running-0002") }()
	release.Wait()
	expect(t, w.boss.do("POST", path+"/upgrade", body{}, "Idempotency-Key", "running-0002"), 503, "server.unavailable")
	release.Release()
	expect(t, <-done, 202, "")
	expect(t, w.boss.do("POST", path+"/upgrade", body{}), 409, "firmware.upgrade_in_progress")
	expect(t, w.boss.do("POST", path+"/cancel", nil), 204, "")
	expect(t, w.boss.do("GET", path, nil), 200, "")
	expect(t, w.boss.do("POST", "/firmware/"+f+"/withdraw", nil), 200, "")
	expect(t, w.boss.do("POST", "/firmware/"+f+"/release", nil), 409, "firmware.wrong_status")
	expect(t, w.boss.do("POST", path+"/upgrade", body{}), 409, "firmware.nothing_to_upgrade")
}

// The owner starts the upgrade of their device; members read.
func appFirmwareScenario(t *testing.T, s *store.Store) {
	w := newConsole(t, s)
	toy := w.product(body{"name": "Toy", "category": "ai_toy", "protocol": "xiaozhi", "capabilities": []string{}})
	id := uuid.MustParse(w.toy(toy))
	c := w.e.Store.Client(w.f.ctx)

	a := app{e: w.e, key: w.f.appKey}
	owner := register(t, a, "owner@example.com")
	mine := a.as(owner)
	userID := uuid.MustParse(owner.Object("user")["id"].(string))
	require.NoError(t, c.DeviceBinding.Create().SetUserID(userID).SetDeviceID(id).SetRole(devicebinding.RoleOwner).Exec(w.f.ctx))
	path := "/devices/" + id.String() + "/firmware"

	b, kind := firmwareForm(t, []byte("image"), map[string]string{"product_id": toy, "version": "1.1.0", "kind": "binary",
		"release_notes": `{"en":"Better","zh-CN":"更好"}`})
	f := expect(t, w.boss.do("POST", "/firmware", b, "Content-Type", kind), 201, "").String("id")
	require.Nil(t, expect(t, mine.do("GET", path, nil), 200, "").JSON["available"], "a draft is not offered")
	expect(t, w.boss.do("POST", "/firmware/"+f+"/release", nil), 200, "")

	r := expect(t, mine.do("GET", path, nil, "Accept-Language", "zh-CN"), 200, "")
	require.Equal(t, "1.0.0", r.String("current_version"))
	require.Equal(t, "更好", r.Object("available")["release_notes"])
	require.Equal(t, false, r.Object("available")["force"])
	require.Nil(t, r.JSON["upgrade_status"])

	r = expect(t, mine.do("POST", path+"/upgrade", nil), 202, "")
	require.Equal(t, "pending", r.String("upgrade_status"))
	expect(t, mine.do("POST", path+"/upgrade", nil), 409, "firmware.upgrade_in_progress")

	// A device behind a gateway cannot be upgraded.
	child, err := c.Device.Create().SetProductID(uuid.MustParse(toy)).SetDeviceKey("b").SetStatus(entdevice.StatusActive).
		SetParentID(id).SetAddress("1").Save(w.f.ctx)
	require.NoError(t, err)
	require.NoError(t, c.DeviceBinding.Create().SetUserID(userID).SetDeviceID(child.ID).SetRole(devicebinding.RoleOwner).
		Exec(w.f.ctx))
	expect(t, mine.do("GET", "/devices/"+child.ID.String()+"/firmware", nil), 409, "firmware.unavailable")
}
