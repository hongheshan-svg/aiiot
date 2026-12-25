package xiaozhi_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// confirmed registers the default hand-made device and activates it.
// confirmed checks device 1 in and binds it to a new user.
func (s *server) confirmed() {
	s.t.Helper()
	_, res := s.post(request{})
	code, ok := section(res, "activation")["code"].(string)
	require.True(s.t, ok, "%v", res)
	user := s.store.Client(s.ctx).EndUser.Create().SetEmail(uuid.NewString() + "@example.com").SaveX(s.ctx)
	_, err := s.devices.Confirm(s.ctx, code, &user.ID)
	require.NoError(s.t, err)
}

func TestCheckInResponse(t *testing.T) {
	srv := newServer(t, storetest.New(t), options{})
	admin := tenancy.Bypass(t.Context(), tenancy.PlatformAdmin)
	srv.store.Client(admin).Tenant.UpdateOneID(srv.product.TenantID).SetTimezone("Asia/Kolkata").ExecX(admin)

	body := `{"version":2,"uuid":"` + clientID + `","application":{"version":"2.7.0"},"board":{"type":"body-board"}}`
	status, res := srv.post(request{body: body, headers: map[string]string{"Accept-Language": "zh-tw,en;q=0.5"}})
	require.Equal(t, http.StatusOK, status)
	require.ElementsMatch(t, []string{"server_time", "firmware", "websocket", "activation"}, keys(res), "never mqtt")
	require.EqualValues(t, 330, section(res, "server_time")["timezone_offset"])
	require.Equal(t, map[string]any{"version": "2.7.0", "url": ""}, section(res, "firmware"))
	ws := section(res, "websocket")
	require.Equal(t, "", ws["token"])
	require.EqualValues(t, 1, ws["version"])
	require.Equal(t, "ws"+strings.TrimPrefix(srv.url, "http")+"/xiaozhi/v1/", ws["url"])
	require.True(t, strings.HasPrefix(section(res, "activation")["message"].(string), "請在"))
	row := srv.device("02:00:00:00:00:01")
	require.Equal(t, "body-board", row.BoardType)
	require.Equal(t, "zh-TW", row.Language)

	// The firmware takes the address with or without the slash.
	status, _ = srv.post(request{path: "/d/" + srv.product.Key + "/xiaozhi/ota"})
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "test-board", srv.device("02:00:00:00:00:01").BoardType, "from the User-Agent")

	// The device id is taken in any case.
	status, _ = srv.post(request{headers: map[string]string{"Device-Id": "AA:BB:CC:00:00:01"}})
	require.Equal(t, http.StatusOK, status)
	srv.device("aa:bb:cc:00:00:01")
}

func keys(m map[string]any) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestTokenAndClientID(t *testing.T) {
	srv := newServer(t, storetest.New(t), options{})
	srv.confirmed()
	status, res := srv.post(request{headers: map[string]string{"Accept-Language": "ja-jp"}})
	require.Equal(t, http.StatusOK, status)
	require.NotContains(t, res, "activation")
	tok := section(res, "websocket")["token"].(string)
	srv.secret(tok)
	ref, err := srv.tokens.Verify("xiaozhi", tok)
	require.NoError(t, err)
	row := srv.device("02:00:00:00:00:01")
	require.Equal(t, core.Epoch(row.CredentialEpoch), ref.Epoch)
	require.Equal(t, "ja-JP", ref.Language)
	require.Equal(t, clientID, ref.ClientID)
	require.Equal(t, row.ID, ref.DeviceID)
	payload, err := base64.RawURLEncoding.DecodeString(strings.Split(tok, ".")[1])
	require.NoError(t, err)
	var claims struct{ Exp int64 }
	require.NoError(t, json.Unmarshal(payload, &claims))
	require.InDelta(t, time.Now().AddDate(1, 0, 0).Unix(), claims.Exp, 120)

	// Another client id: nothing, and nothing changes.
	status, res = srv.post(request{headers: map[string]string{"Client-Id": uuid.NewString(), "Accept-Language": "fr-FR"}})
	require.Equal(t, http.StatusOK, status)
	require.Empty(t, section(res, "websocket")["token"])
	require.NotContains(t, res, "activation")
	require.Equal(t, "ja-JP", srv.device("02:00:00:00:00:01").Language)
	require.Equal(t, clientID, srv.device("02:00:00:00:00:01").ClientID)
}

func TestProductChoice(t *testing.T) {
	s := storetest.New(t)
	bare := newServer(t, s, options{})
	ask := func(srv *server, path, host string) int {
		status, _ := srv.post(request{path: path, host: host})
		return status
	}
	require.Equal(t, http.StatusNotFound, ask(bare, "/xiaozhi/ota/", ""), "no default product")
	require.Equal(t, http.StatusNotFound, ask(bare, "/d/nope/xiaozhi/ota/", ""))
	other := bare.addProduct(bare.ctx, "mqtt-thing")
	require.Equal(t, http.StatusNotFound, ask(bare, "/d/"+other.Key+"/xiaozhi/ota/", ""), "another protocol")
	c := bare.store.Client(bare.ctx)
	c.Product.UpdateOneID(bare.product.ID).SetStatus("disabled").ExecX(bare.ctx)
	require.Equal(t, http.StatusNotFound, ask(bare, "/d/"+bare.product.Key+"/xiaozhi/ota/", ""))

	// A tenant's domain leads to its default product and its brand's texts.
	srv := newServer(t, s, options{})
	c = srv.store.Client(srv.ctx)
	c.Brand.Create().SetAppKey(uuid.NewString()).SetName("Acme").SetCustomDomain("toys.example.com").
		SetActivationMessage("在 Acme 里输入").
		SetLocalized(map[string]core.BrandText{"en": {ActivationMessage: "Type it into Acme"}}).SaveX(srv.ctx)
	require.Equal(t, http.StatusNotFound, ask(srv, "/xiaozhi/ota/", "toys.example.com"), "no default product yet")
	c.Product.UpdateOneID(srv.product.ID).SetIsDefault(true).ExecX(srv.ctx)
	for lang, want := range map[string]string{"en-GB": "Type it into Acme", "ja-JP": "在 Acme 里输入", "": "在 Acme 里输入"} {
		status, res := srv.post(request{path: "/xiaozhi/ota/", host: "Toys.Example.com:8443",
			headers: map[string]string{"Accept-Language": lang}})
		require.Equal(t, http.StatusOK, status)
		a := section(res, "activation")
		require.Equal(t, want+"\n"+a["code"].(string), a["message"], lang)
	}
	row := srv.device("02:00:00:00:00:01")
	require.Equal(t, srv.product.ID, row.ProductID)
	require.Equal(t, http.StatusNotFound, ask(srv, "/xiaozhi/ota/", "unknown.example.com"))

	configured := newServer(t, s, options{env: []string{"AIIOT_XIAOZHI__DEFAULT_PRODUCT=" + srv.product.Key}})
	require.Equal(t, http.StatusOK, ask(configured, "/xiaozhi/ota/", ""))
	status, _ := configured.post(request{path: "/xiaozhi/ota/activate", body: "{}"})
	require.Equal(t, http.StatusAccepted, status)

	admin := tenancy.Bypass(t.Context(), tenancy.PlatformAdmin)
	srv.store.Client(admin).Tenant.UpdateOneID(srv.product.TenantID).SetStatus("suspended").ExecX(admin)
	require.Equal(t, http.StatusNotFound, ask(configured, "/xiaozhi/ota/", ""), "the tenant is suspended")
}

func TestMalformedCheckIn(t *testing.T) {
	srv := newServer(t, storetest.New(t), options{})
	for name, r := range map[string]request{
		"no device id":   {headers: map[string]string{"Device-Id": ""}},
		"bad device id":  {headers: map[string]string{"Device-Id": "not-a-mac-address"}},
		"long device id": {headers: map[string]string{"Device-Id": "02:00:00:00:00:01:02:03"}},
		"no client id":   {headers: map[string]string{"Client-Id": ""}},
		"bad client id":  {headers: map[string]string{"Client-Id": strings.Repeat("x", 36)}},
		"not JSON":       {body: "{"},
		"not an object":  {body: "[1]"},
		"another uuid":   {body: `{"uuid":"` + uuid.NewString() + `"}`},
		"bad host":       {host: "a b"},
	} {
		status, _ := srv.post(r)
		require.Equal(t, http.StatusBadRequest, status, name)
	}
	status, _ := srv.post(request{body: `{"x":"` + strings.Repeat("a", 70000) + `"}`})
	require.Equal(t, http.StatusRequestEntityTooLarge, status)
	require.Zero(t, srv.store.Client(srv.ctx).Device.Query().CountX(srv.ctx))
	status, _ = srv.post(request{headers: map[string]string{"Accept-Language": "!!;;", "User-Agent": strings.Repeat("u", 500)}})
	require.Equal(t, http.StatusOK, status)
	require.Len(t, srv.device("02:00:00:00:00:01").BoardType, 64)
}

func TestLimitsOnAnonymousCallers(t *testing.T) {
	s := storetest.New(t)
	mac := func(n int) map[string]string {
		return map[string]string{"Device-Id": "02:00:00:00:09:0" + string(rune('0'+n))}
	}
	t.Run("registrations", func(t *testing.T) {
		srv := newServer(t, s, options{env: []string{"AIIOT_XIAOZHI__REGISTRATIONS_PER_HOUR=2"}})
		for n, want := range []int{200, 200, 429} {
			status, _ := srv.post(request{headers: mac(n)})
			require.Equal(t, want, status)
		}
		status, _ := srv.post(request{headers: mac(0)})
		require.Equal(t, http.StatusOK, status)
		require.Equal(t, 2, srv.store.Client(srv.ctx).Device.Query().CountX(srv.ctx))
	})
	t.Run("requests", func(t *testing.T) {
		srv := newServer(t, s, options{env: []string{"AIIOT_XIAOZHI__REQUESTS_PER_MINUTE=3"}})
		for _, want := range []int{200, 200, 200, 429} {
			status, _ := srv.post(request{})
			require.Equal(t, want, status)
		}
	})
	t.Run("activation failures", func(t *testing.T) {
		srv := newServer(t, s, options{env: []string{"AIIOT_XIAOZHI__ACTIVATION_FAILURES_PER_10M=3"}})
		path := "/d/" + srv.product.Key + "/xiaozhi/ota/activate"
		srv.post(request{})
		for _, want := range []int{404, 404, 404, 429} {
			status, _ := srv.post(request{path: path, body: "{}", headers: mac(5)})
			require.Equal(t, want, status)
		}
		status, _ := srv.post(request{path: path, body: "{}"})
		require.Equal(t, http.StatusTooManyRequests, status, "the source is blocked")
	})
}

func TestAddressesBehindAProxy(t *testing.T) {
	s := storetest.New(t)
	forwarded := map[string]string{"X-Forwarded-For": "198.51.100.1, 203.0.113.7, 10.1.2.3",
		"X-Forwarded-Proto": "https", "X-Forwarded-Host": "iot.example.com"}
	for _, c := range []struct {
		name, url, ip string
		env           []string
	}{
		{"untrusted headers are ignored", "ws://device.example.net:8080/xiaozhi/v1/", "127.0.0.1", nil},
		{"a trusted proxy", "wss://iot.example.com/xiaozhi/v1/", "203.0.113.7",
			[]string{"AIIOT_XIAOZHI__TRUSTED_PROXIES=127.0.0.1,10.0.0.0/8"}},
		{"the public URL wins", "wss://public.example.com/base/xiaozhi/v1/", "203.0.113.7",
			[]string{"AIIOT_XIAOZHI__TRUSTED_PROXIES=127.0.0.0/8,10.0.0.0/8", "AIIOT_HTTP__PUBLIC_URL=https://public.example.com/base/"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := newServer(t, s, options{env: c.env})
			status, res := srv.post(request{headers: forwarded, host: "device.example.net:8080"})
			require.Equal(t, http.StatusOK, status)
			require.Equal(t, c.url, section(res, "websocket")["url"])
			require.Equal(t, c.ip, srv.device("02:00:00:00:00:01").IP)
		})
	}
}

// A bound device under another client id is counted each time and logged once,
// without either client id.
func TestForeignCheckInIsReported(t *testing.T) {
	srv := newServer(t, storetest.New(t), options{})
	srv.confirmed()
	other := uuid.NewString()
	for range 3 {
		status, _ := srv.post(request{headers: map[string]string{"Client-Id": other}})
		require.Equal(t, http.StatusOK, status)
	}
	families, err := srv.metrics.Gather()
	require.NoError(t, err)
	require.Len(t, families, 1)
	require.Equal(t, "aiiot_xiaozhi_foreign_client_checkins_total", families[0].GetName())
	require.EqualValues(t, 3, families[0].GetMetric()[0].GetCounter().GetValue())
	logs := srv.logs.String()
	require.Equal(t, 1, strings.Count(logs, "check-in with another client id"))
	require.NotContains(t, logs, other)
	require.NotContains(t, logs, clientID)
}
