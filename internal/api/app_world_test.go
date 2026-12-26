package api_test

// What the tests of the app's resources share: a tenant with everything a
// parent can see, and a stand-in for the device.

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/api/apitest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voice"
)

const testThingModel = `{
  "properties": [
    {"id":"volume","name":"Volume","type":"int","access":"rw","min":0,"max":100,"step":5,"unit":"%"},
    {"id":"gain","type":"float","access":"rw"},
    {"id":"light","type":"bool","access":"rw"},
    {"id":"theme","type":"enum","access":"rw","options":[{"value":"light","name":"Light"},{"value":"dark"}]},
    {"id":"label","type":"string","access":"rw"},
    {"id":"battery","type":"int","access":"r"}
  ],
  "services": [
    {"id":"self.audio.set_volume","name":"Set volume","source":"mcp","input_schema":
      {"type":"object","properties":{"volume":{"type":"integer","minimum":0,"maximum":100}},"required":["volume"]}},
    {"id":"reboot"},
    {"id":"remote_ref","input_schema":{"type":"object","properties":{"a":{"$ref":"https://example.com/s.json"}}}}
  ]
}`

var everything = []string{"custom_agents", "voiceprint", "voice_clone"}

type world struct {
	// heard is what computes voiceprints, unless a test brings its own.
	heard   *pitchEmbedder
	t       *testing.T
	e       *apitest.Env
	s       *store.Store
	f       tenantFixture
	anon    app
	product *ent.Product
	devices *device.Registry
}

func newWorld(t *testing.T, s *store.Store, o apitest.Options, slug ...string) *world {
	t.Helper()
	if o.Provided == nil {
		o.Provided = []string{"voiceprint", "voice_clone"}
	}
	heard := &pitchEmbedder{}
	if o.Voiceprints == nil {
		o.Voiceprints = voiceprints(heard, slices.Contains(o.Provided, "voiceprint"))
	}
	if o.OpenSecret == nil {
		o.OpenSecret, o.CloneVendors = credentialOptions().OpenSecret, credentialOptions().CloneVendors
	}
	e := apitest.New(t, s, o)
	w := &world{heard: heard, t: t, e: e, s: s, f: newTenant(t, e, append(slug, "acme")[0]), devices: device.New(s, e.KV, device.Options{Now: e.Clock.Now})}
	w.anon = app{e: e, key: w.f.appKey}
	require.NoError(t, w.f.brand(t, e).SetFeatures(everything).Exec(w.f.ctx))
	w.product = w.db().Product.Create().SetKey("toy").SetName("Talking Bear").SetCategory("ai_toy").
		SetProtocol("xiaozhi").SetCapabilities([]string{"voice", "mcp"}).SetThingModel([]byte(testThingModel)).SaveX(w.f.ctx)
	return w
}

func (w *world) db() *ent.Client { return w.s.Client(w.f.ctx) }

// parent signs a new user up.
func (w *world) parent(email string) (app, uuid.UUID) {
	w.t.Helper()
	r := register(w.t, w.anon, email)
	return w.anon.as(r), uuid.MustParse(r.Object("user")["id"].(string))
}

// code makes a device report itself and returns its activation code.
func (w *world) code(key string) (*ent.Device, string) {
	w.t.Helper()
	st, err := w.devices.CheckIn(w.f.ctx, w.product.ID, device.Report{Key: key, ClientID: "client-" + key,
		FirmwareVersion: "1.0.0", BoardType: "test-board", Source: key})
	require.NoError(w.t, err)
	require.NotNil(w.t, st.Activation)
	return st.Device, st.Activation.Code
}

// bind brings a device into a user's account.
func (w *world) bind(a app, key string) string {
	w.t.Helper()
	_, code := w.code(key)
	return expect(w.t, a.do("POST", "/devices/bind", body{"activation_code": code}), 201, "").String("id")
}

// member adds a second user to a device.
func (w *world) member(deviceID string, userID uuid.UUID) {
	w.t.Helper()
	w.db().DeviceBinding.Create().SetDeviceID(uuid.MustParse(deviceID)).SetUserID(userID).
		SetRole("member").ExecX(w.f.ctx)
}

func (w *world) preset(name, language string, enabled bool) *ent.Voice {
	w.t.Helper()
	return w.db().Voice.Create().SetProvider("test").SetProviderVoiceID(name).SetName(name).
		SetGender(voice.GenderFemale).SetLanguage(language).SetEnabled(enabled).SaveX(w.f.ctx)
}

func (w *world) cloned(owner uuid.UUID, name string, status voice.Status) *ent.Voice {
	w.t.Helper()
	c := w.db().Voice.Create().SetProvider("test").SetProviderVoiceID(name).SetName(name).
		SetGender(voice.GenderNeutral).SetLanguage("zh-CN").SetKind(voice.KindCloned).SetOwnerUserID(owner).
		SetStatus(status).SetConsentedAt(w.e.Clock.Now())
	if status == voice.StatusReady {
		key := "samples/" + name + ".mp3"
		_, err := w.e.Blob.Put(w.t.Context(), key, bytes.NewReader([]byte("sound")), 5, blob.PutOptions{})
		require.NoError(w.t, err)
		c.SetSampleKey(key)
	}
	if status == voice.StatusFailed {
		c.SetFailureCode("audio_unusable")
	}
	return c.SaveX(w.f.ctx)
}

// fake answers for the session of a device.
type fake struct {
	mu    sync.Mutex
	calls []core.ServiceCall
	// answer is what a call gets.
	answer downlink.Response
	nudges atomic.Int32
}

func (w *world) fake(deviceID string) *fake {
	w.t.Helper()
	d := &fake{answer: downlink.Response{Reply: &core.ServiceReply{Result: json.RawMessage(`true`)}}}
	sub, err := w.e.Bus.Subscribe(downlink.Subject(w.f.id, uuid.MustParse(deviceID)), func(m *bus.Msg) {
		var req downlink.Request
		if json.Unmarshal(m.Data, &req) != nil {
			return
		}
		if req.Op != downlink.OpCall {
			d.nudges.Add(1)
			_ = m.Respond([]byte(`{}`))
			return
		}
		var call core.ServiceCall
		if msg, err := core.Unmarshal(req.Message); err == nil {
			call, _ = msg.(core.ServiceCall)
		}
		d.mu.Lock()
		d.calls = append(d.calls, call)
		data, _ := json.Marshal(d.answer)
		d.mu.Unlock()
		_ = m.Respond(data)
	})
	require.NoError(w.t, err)
	w.t.Cleanup(func() { _ = sub.Unsubscribe() })
	return d
}

func (d *fake) set(r downlink.Response) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.answer = r
}

func (d *fake) received() []core.ServiceCall {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]core.ServiceCall(nil), d.calls...)
}

func pngImage(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 100, A: 255})
		}
	}
	var b bytes.Buffer
	require.NoError(t, png.Encode(&b, img))
	return b.Bytes()
}

// form is a multipart body with one file in the named part.
func form(t *testing.T, name string, data []byte) ([]byte, string) {
	t.Helper()
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	part, err := m.CreateFormFile(name, "photo")
	require.NoError(t, err)
	_, err = part.Write(data)
	require.NoError(t, err)
	require.NoError(t, m.Close())
	return b.Bytes(), m.FormDataContentType()
}

func (a app) upload(t *testing.T, data []byte, header ...string) apitest.Response {
	t.Helper()
	b, contentType := form(t, "file", data)
	return a.do("POST", "/uploads/images", b, append([]string{"Content-Type", contentType}, header...)...)
}

// list is the members of a page.
func list(r apitest.Response) []map[string]any {
	out := []map[string]any{}
	all, _ := r.JSON["items"].([]any)
	for _, v := range all {
		out = append(out, v.(map[string]any))
	}
	return out
}

// pages reads a list page by page and returns the given member of every item.
func pages(t *testing.T, a app, path string, limit int, member string) []string {
	t.Helper()
	var out []string
	cursor := ""
	for range 50 {
		sep := "?"
		if bytes.ContainsRune([]byte(path), '?') {
			sep = "&"
		}
		q := path + sep + "limit=" + strconv.Itoa(limit)
		if cursor != "" {
			q += "&cursor=" + cursor
		}
		r := expect(t, a.do("GET", q, nil), 200, "")
		require.LessOrEqual(t, len(list(r)), limit)
		for _, it := range list(r) {
			out = append(out, it[member].(string))
		}
		if cursor = r.String("next_cursor"); cursor == "" {
			return out
		}
		require.Len(t, list(r), limit, "only the last page may be short")
	}
	t.Fatal("the list does not end")
	return nil
}
