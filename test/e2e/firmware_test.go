package e2e

// Firmware upgrades against the normal server code, with simulated toys and
// DTUs that install, fail in each way, or never come back. In every case the
// platform stops offering in the end.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

// espImage is the smallest image the library takes for an ESP32-S3.
func espImage(version string) []byte {
	b := make([]byte, 64<<10)
	b[0] = 0xE9
	binary.LittleEndian.PutUint16(b[12:], 9)
	binary.LittleEndian.PutUint32(b[32:], 0xABCD5432)
	copy(b[48:], version)
	copy(b[80:], "toy")
	return b
}

// release uploads and releases a firmware, and returns its id.
func (c *console) release(content []byte, fields map[string]string) string {
	c.t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range fields {
		require.NoError(c.t, w.WriteField(k, v))
	}
	part, err := w.CreateFormFile("file", "firmware.bin")
	require.NoError(c.t, err)
	_, err = part.Write(content)
	require.NoError(c.t, err)
	require.NoError(c.t, w.Close())
	req, err := http.NewRequestWithContext(c.t.Context(), "POST", c.base+"/firmware", &body)
	require.NoError(c.t, err)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	require.NoError(c.t, err)
	require.Equal(c.t, 201, res.StatusCode, "%s", raw)
	var f struct {
		ID string `json:"id"`
	}
	require.NoError(c.t, json.Unmarshal(raw, &f))
	c.call(200, "POST", "/firmware/"+f.ID+"/release", nil)
	return f.ID
}

// latestUpgrade is the newest upgrade of a device.
func (c *console) latestUpgrade(device string) (version string, record map[string]any) {
	c.t.Helper()
	out := c.call(200, "GET", "/devices/"+device+"/firmware", nil)
	if list := out["upgrades"].([]any); len(list) > 0 {
		record = list[0].(map[string]any)
	}
	return out["version"].(string), record
}

// ends waits until the newest upgrade of a device has this status.
func (c *console) ends(s *server, device, status, code string, attempts int) {
	c.t.Helper()
	require.Eventually(c.t, func() bool {
		_, r := c.latestUpgrade(device)
		return r != nil && r["status"] == status
	}, 40*time.Second, 100*time.Millisecond, "%s: %s", status, &s.logs)
	_, r := c.latestUpgrade(device)
	require.Contains(c.t, strings.Split(code, "|"), r["error"], "%v", r)
	require.EqualValues(c.t, attempts, r["attempts"], "%v", r)
}

func signIn(t *testing.T, s *server, addr, tenant string) *console {
	t.Helper()
	password := rand.Text()
	s.secret(password)
	s.env = append(s.env, "E2E_CONSOLE_PASSWORD="+password)
	args := []string{"account", "create", "--username", "firmware.admin", "--role", "tenant_admin",
		"--password-env", "E2E_CONSOLE_PASSWORD"}
	if tenant != "" {
		args = append(args, "--tenant", tenant)
	}
	s.must(t, args...)
	c := &console{t: t, base: "http://" + addr + "/api/admin/v1"}
	c.token = c.call(200, "POST", "/auth/login", map[string]any{"username": "firmware.admin", "password": password})["access_token"].(string)
	s.secret(c.token)
	return c
}

const attemptTimeout = 8 * time.Second

func TestFirmwareToysSQLite(t *testing.T) {
	parallel(t)
	toyUpgrades(t, config.Store{Driver: config.StoreSQLite}, "")
}

func TestMQTTFirmwareToysSQLite(t *testing.T) {
	parallel(t)
	toyUpgrades(t, config.Store{Driver: config.StoreSQLite}, sim.TransportMQTT)
}

func TestFirmwareToysPostgres(t *testing.T) {
	parallel(t)
	toyUpgrades(t, config.Store{Driver: config.StorePostgres, DSN: config.DSN(storetest.PostgresDSN(t))}, "")
}

func TestMQTTFirmwareToysPostgres(t *testing.T) {
	parallel(t)
	toyUpgrades(t, config.Store{Driver: config.StorePostgres, DSN: config.DSN(storetest.PostgresDSN(t))}, sim.TransportMQTT)
}

func toyUpgrades(t *testing.T, db config.Store, transport string) {
	if testing.Short() {
		t.Skip("builds and runs the server")
	}
	settings := []string{"AIIOT_STORE__DRIVER=" + db.Driver, "AIIOT_XIAOZHI__REQUESTS_PER_MINUTE=100000",
		"AIIOT_FIRMWARE__ATTEMPT_TIMEOUT=" + attemptTimeout.String(),
		"AIIOT_GATEWAY__IDLE_TIMEOUT=4s", "AIIOT_GATEWAY__PRESENCE_INTERVAL=1s"}
	if db.DSN != "" {
		settings = append(settings, "AIIOT_STORE__DSN="+db.DSN.Reveal())
	}
	s, base, first, session := connected(t, transport, settings...)
	addr := strings.TrimPrefix(base, "http://")
	c := signIn(t, s, addr, "")
	ota := ""
	{
		products := c.call(200, "GET", "/products", nil)
		p := products["items"].([]any)[0].(map[string]any)
		ota = base + "/d/" + p["key"].(string) + "/xiaozhi/ota/"
		// The toys of this test are not behind TLS, and a restart is control.
		c.call(200, "PATCH", "/products/"+p["id"].(string), map[string]any{"allow_plaintext_control": true})
		c.release(espImage("3.0.0"), map[string]string{"product_id": p["id"].(string), "version": "3.0.0",
			"release_notes": `{"en":"Better"}`})
	}
	deviceID := func(toy sim.Identity) string {
		t.Helper()
		list := c.call(200, "GET", "/devices?q="+toy.MAC, nil)["items"].([]any)
		require.Len(t, list, 1)
		return list[0].(map[string]any)["id"].(string)
	}
	newToy := func(identity sim.Identity, behavior sim.UpgradeBehavior) *sim.Device {
		t.Helper()
		d, err := sim.NewDevice(sim.Config{Identity: identity, OTAURL: ota, Upgrade: behavior, Transport: transport,
			Scenario: sim.Scenario{Speech: tone()}})
		require.NoError(t, err)
		return d
	}
	boot := func(d *sim.Device) (*sim.OTAResponse, error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		d.Disconnect() // as switching off and on does
		return d.Boot(ctx)
	}
	offered := func(r *sim.OTAResponse) bool { return r.Firmware != nil && r.Firmware.Upgrade }
	// enrolled adds a toy that has checked in once.
	enrolled := func(n int) (sim.Identity, string) {
		t.Helper()
		who := identity(t, n)
		d := newToy(who, sim.UpgradeSkip)
		r, err := d.CheckIn(t.Context())
		require.NoError(t, err)
		require.NotNil(t, r.Activation, "%s", &s.logs)
		s.secret("code=" + r.Activation.Code)
		s.must(t, "device", "confirm", r.Activation.Code)
		return who, deviceID(who)
	}
	start := func(device string) { c.call(202, "POST", "/devices/"+device+"/firmware/upgrade", map[string]any{}) }

	// Connected and idle: told to restart at once.
	id := deviceID(first)
	require.NoError(t, session.Close())
	d := newToy(first, sim.UpgradeSkip)
	_, err := d.CheckIn(t.Context())
	require.NoError(t, err)
	session, err = d.Connect(t.Context())
	require.NoError(t, err)
	start(id)
	require.ErrorIs(t, session.Wait(t.Context(), 20*time.Second), sim.ErrRebootRequested, "%s", &s.logs)
	d = newToy(first, sim.UpgradeInstall)
	r, err := boot(d)
	require.NoError(t, err, "%s", &s.logs)
	require.False(t, offered(r), "nothing is left to install")
	require.Equal(t, "3.0.0", d.Version())
	c.ends(s, id, "succeeded", "", 1)
	version, record := c.latestUpgrade(id)
	require.Equal(t, "3.0.0", version)
	require.NotNil(t, record["restarted_at"])

	// In a conversation: not until it ends.
	who, id := enrolled(1)
	d = newToy(who, sim.UpgradeInstall)
	_, err = d.CheckIn(t.Context())
	require.NoError(t, err)
	talking, err := d.Connect(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { _ = talking.Close() })
	require.NoError(t, talking.Detect(t.Context(), "hello"))
	require.NoError(t, talking.Wait(t.Context(), 500*time.Millisecond))
	start(id)
	require.NoError(t, talking.Wait(t.Context(), 2*time.Second), "not while it talks")
	told := talking.Wait(t.Context(), 20*time.Second)
	if transport == sim.TransportMQTT {
		// The conversation ends first; the idle toy is then told.
		require.ErrorIs(t, told, sim.ErrConnectionClosed, "%s", &s.logs)
		told = d.Idle(t.Context(), 20*time.Second)
	}
	require.ErrorIs(t, told, sim.ErrRebootRequested, "%s", &s.logs)
	_, err = boot(d)
	require.NoError(t, err)
	require.Equal(t, "3.0.0", d.Version())
	c.ends(s, id, "succeeded", "", 1)

	// Not connected: at the next check-in. Each way to fail ends.
	for i, f := range []struct {
		behavior sim.UpgradeBehavior
		boots    int // until it is given up
	}{{sim.UpgradeOldVersion, 1}, {sim.UpgradeNoBoot, 1}, {sim.UpgradeBrokenDownload, 4}} {
		who, id := enrolled(10 + i)
		start(id)
		d := newToy(who, f.behavior)
		for range f.boots {
			_, err = boot(d)
			require.NoError(t, err, "%s: %s", f.behavior, &s.logs)
		}
		code := "not_installed"
		if f.behavior == sim.UpgradeBrokenDownload {
			code += "|not_downloaded"
		}
		c.ends(s, id, "failed", code, 3)
		for range 2 {
			r, err = boot(d)
			require.NoError(t, err)
			require.False(t, offered(r), "%s: offered for ever", f.behavior)
		}
		require.Equal(t, sim.DefaultVersion, d.Version())
	}

	// With MQTT an idle toy, in no conversation, is reached at once: by an
	// upgrade now and by a campaign that restarts.
	if transport == sim.TransportMQTT {
		productID := c.call(200, "GET", "/products", nil)["items"].([]any)[0].(map[string]any)["id"].(string)
		var image string
		for _, v := range c.call(200, "GET", "/firmware?product_id="+productID, nil)["items"].([]any) {
			image = v.(map[string]any)["id"].(string)
		}
		for n, begin := range []func(device string){
			start,
			func(device string) {
				campaign := c.call(201, "POST", "/firmware-campaigns", map[string]any{"firmware_id": image,
					"target": "devices", "device_ids": []string{device}, "restart": true})["id"].(string)
				c.call(200, "POST", "/firmware-campaigns/"+campaign+"/start", map[string]any{})
			},
		} {
			who, id := enrolled(40 + n)
			d := newToy(who, sim.UpgradeInstall)
			_, err = d.CheckIn(t.Context())
			require.NoError(t, err)
			require.NoError(t, d.ConnectBroker(t.Context()))
			// Connected before it has anything to install.
			require.NoError(t, d.Idle(t.Context(), 1500*time.Millisecond))
			begin(id)
			require.ErrorIs(t, d.Idle(t.Context(), 20*time.Second), sim.ErrRebootRequested, "%d: %s", n, &s.logs)
			_, err = boot(d)
			require.NoError(t, err)
			require.Equal(t, "3.0.0", d.Version())
			c.ends(s, id, "succeeded", "", 1)
		}
	}

	// It restarts with the new image and is not heard of again.
	who, id = enrolled(20)
	start(id)
	d = newToy(who, sim.UpgradeVanish)
	_, err = boot(d)
	require.ErrorIs(t, err, sim.ErrVanished, "%s", &s.logs)
	// Told to restart, it never asks again.
	lostWho, lost := enrolled(21)
	d = newToy(lostWho, sim.UpgradeSkip)
	_, err = d.CheckIn(t.Context())
	require.NoError(t, err)
	gone, err := d.Connect(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { _ = gone.Close() })
	start(lost)
	require.ErrorIs(t, gone.Wait(t.Context(), 20*time.Second), sim.ErrRebootRequested, "%s", &s.logs)
	d.Disconnect()

	c.ends(s, id, "failed", "no_return", 1)
	// Without TLS and without the product's consent nothing is offered.
	productID := c.call(200, "GET", "/products", nil)["items"].([]any)[0].(map[string]any)["id"].(string)
	c.call(200, "PATCH", "/products/"+productID, map[string]any{"allow_plaintext_control": false})
	plainWho, plain := enrolled(30)
	start(plain)
	r, err = newToy(plainWho, sim.UpgradeInstall).CheckIn(t.Context())
	require.NoError(t, err)
	require.False(t, offered(r), "offered over an unencrypted link")
	_, waiting := c.latestUpgrade(plain)
	require.Equal(t, "pending", waiting["status"])
	require.Equal(t, "insecure_link", waiting["error"])

	c.ends(s, lost, "failed", "no_return_after_restart", 0)
	for _, identity := range []sim.Identity{who, lostWho} {
		r, err = newToy(identity, sim.UpgradeSkip).CheckIn(t.Context())
		require.NoError(t, err)
		require.False(t, offered(r), "offered after it was given up")
	}
}

func TestFirmwareDTUSQLite(t *testing.T) {
	parallel(t)
	dtuUpgrades(t, config.Store{Driver: config.StoreSQLite})
}

func TestFirmwareDTUPostgres(t *testing.T) {
	parallel(t)
	dtuUpgrades(t, config.Store{Driver: config.StorePostgres, DSN: config.DSN(storetest.PostgresDSN(t))})
}

func dtuUpgrades(t *testing.T, db config.Store) {
	if testing.Short() {
		t.Skip("builds and runs the server")
	}
	addr, dtuAddr, tlsAddr := freeAddr(t), freeAddr(t), freeAddr(t)
	certFile, keyFile, err := gatewaytest.Certificate(t.TempDir())
	require.NoError(t, err)
	s := &server{binary: build(t, "")}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "AIIOT_") {
			s.env = append(s.env, v)
		}
	}
	s.env = append(s.env,
		"AIIOT_DATA_DIR="+t.TempDir(), "AIIOT_HTTP__LISTEN="+addr, "AIIOT_HTTP__PUBLIC_URL=http://"+addr,
		"AIIOT_OPS__LISTEN="+freeAddr(t), "AIIOT_STORE__DRIVER="+db.Driver,
		"AIIOT_FIRMWARE__ATTEMPT_TIMEOUT="+attemptTimeout.String(), "AIIOT_GATEWAY__PRESENCE_INTERVAL=1s",
		"AIIOT_DTU__LISTEN="+dtuAddr, "AIIOT_DTU__HEARTBEAT=1s", "AIIOT_DTU__RELOAD_INTERVAL=1s",
		"AIIOT_DTU__TLS__LISTEN="+tlsAddr, "AIIOT_DTU__TLS__CERT_FILE="+certFile, "AIIOT_DTU__TLS__KEY_FILE="+keyFile)
	if db.DSN != "" {
		s.env = append(s.env, "AIIOT_STORE__DSN="+db.DSN.Reveal())
	}
	slug := "plant-" + uuid.NewString()[:8]
	s.must(t, "tenant", "create", "--name", "Plant", "--slug", slug)
	s.start(t, addr)
	c := signIn(t, s, addr, slug)
	key := "gateway-fw-" + uuid.NewString()[:8]
	product := c.call(201, "POST", "/products", map[string]any{"name": "Gateway", "key": key,
		"category": "industrial_gateway"})["id"].(string)
	// The public URL of this test has no TLS, so the product has to allow it.
	c.call(200, "PATCH", "/products/"+product, map[string]any{"allow_plaintext_control": true})
	image := []byte(strings.Repeat("image", 20_000))
	c.release(image, map[string]string{"product_id": product, "version": "2.0.0", "kind": "binary"})

	tlsConfig, err := sim.TLSConfig(certFile)
	require.NoError(t, err)
	// plug adds a gateway and connects it.
	plug := func(serial string, behavior sim.UpgradeBehavior) (*sim.DTU, string) {
		t.Helper()
		id := c.call(201, "POST", "/devices", map[string]any{"product_id": product, "device_key": serial})["id"].(string)
		encoded := s.must(t, "device", "serial-key", "--product", key, "--serial", serial)
		s.secret(encoded)
		secret, err := hex.DecodeString(encoded)
		require.NoError(t, err)
		d, err := sim.NewDTU(sim.DTUConfig{Address: tlsAddr, TLS: tlsConfig, Product: key, Serial: serial, Key: secret,
			Retry: 100 * time.Millisecond, Firmware: "1.0.0", Upgrade: behavior})
		require.NoError(t, err)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- d.Run(ctx) }()
		t.Cleanup(func() {
			cancel()
			require.NoError(t, <-done)
		})
		require.Eventually(t, func() bool { return c.call(200, "GET", "/devices/"+id, nil)["online"] == true },
			20*time.Second, 100*time.Millisecond, "%s", &s.logs)
		return d, id
	}
	type gateway struct {
		behavior sim.UpgradeBehavior
		status   string
		code     string
		attempts int
		d        *sim.DTU
		id       string
	}
	all := []*gateway{
		{behavior: sim.UpgradeInstall, status: "succeeded", attempts: 1},
		{behavior: sim.UpgradeBrokenDownload, status: "failed", code: "device_failed", attempts: 3},
		{behavior: sim.UpgradeNoBoot, status: "failed", code: "device_failed", attempts: 3},
		{behavior: sim.UpgradeOldVersion, status: "failed", code: "no_return", attempts: 1},
		{behavior: sim.UpgradeVanish, status: "failed", code: "no_return", attempts: 1},
	}
	for _, g := range all {
		g.d, g.id = plug("SN-"+string(g.behavior), g.behavior)
		c.call(202, "POST", "/devices/"+g.id+"/firmware/upgrade", map[string]any{})
	}
	for _, g := range all {
		c.ends(s, g.id, g.status, g.code, g.attempts)
	}
	require.Equal(t, "2.0.0", all[0].d.Version())
	version, _ := c.latestUpgrade(all[0].id)
	require.Equal(t, "2.0.0", version)
	// Several renewals of presence later, nothing has been offered again.
	time.Sleep(2500 * time.Millisecond)
	for _, g := range all {
		_, r := c.latestUpgrade(g.id)
		require.Equal(t, g.status, r["status"], "%s", g.behavior)
		require.EqualValues(t, g.attempts, r["attempts"], "%s", g.behavior)
	}
}
