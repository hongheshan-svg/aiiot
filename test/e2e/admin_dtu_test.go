package e2e

// The console's API, the DTU slice and the link gate together: everything is
// set up and written through the admin API of the normal build, against a
// simulated DTU that connects with and without TLS.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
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

func TestAdminDTUSQLite(t *testing.T) {
	parallel(t)
	adminIndustrial(t, config.Store{Driver: config.StoreSQLite})
}

func TestAdminDTUPostgres(t *testing.T) {
	parallel(t)
	adminIndustrial(t, config.Store{Driver: config.StorePostgres, DSN: config.DSN(storetest.PostgresDSN(t))})
}

// console is a signed-in client of the admin API.
type console struct {
	t     *testing.T
	base  string
	token string
}

// call sends a request and returns the members of the answer, which must have
// the status want.
func (c *console) call(want int, method, path string, in any) map[string]any {
	c.t.Helper()
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		require.NoError(c.t, err)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(c.t.Context(), method, c.base+path, body)
	require.NoError(c.t, err)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("Idempotency-Key", "e2e-"+uuid.NewString())
	res, err := http.DefaultClient.Do(req)
	require.NoError(c.t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	require.NoError(c.t, err)
	require.Equal(c.t, want, res.StatusCode, "%s %s: %s", method, path, raw)
	out := map[string]any{}
	require.NoError(c.t, json.Unmarshal(raw, &out))
	return out
}

func adminIndustrial(t *testing.T, db config.Store) {
	if testing.Short() {
		t.Skip("builds and runs the server")
	}
	data := t.TempDir()
	addr, dtuAddr, tlsAddr := freeAddr(t), freeAddr(t), freeAddr(t)
	certFile, keyFile, err := gatewaytest.Certificate(t.TempDir())
	require.NoError(t, err)
	s := &server{binary: build(t, "")}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "AIIOT_") {
			s.env = append(s.env, v)
		}
	}
	password := rand.Text()
	s.secret(password)
	s.env = append(s.env, "E2E_CONSOLE_PASSWORD="+password,
		"AIIOT_DATA_DIR="+data, "AIIOT_HTTP__LISTEN="+addr, "AIIOT_HTTP__PUBLIC_URL=http://"+addr,
		"AIIOT_OPS__LISTEN="+freeAddr(t), "AIIOT_STORE__DRIVER="+db.Driver,
		"AIIOT_DTU__LISTEN="+dtuAddr, "AIIOT_DTU__HEARTBEAT=1s", "AIIOT_DTU__RELOAD_INTERVAL=1s",
		"AIIOT_DTU__TLS__LISTEN="+tlsAddr, "AIIOT_DTU__TLS__CERT_FILE="+certFile, "AIIOT_DTU__TLS__KEY_FILE="+keyFile)
	if db.DSN != "" {
		s.env = append(s.env, "AIIOT_STORE__DSN="+db.DSN.Reveal())
	}

	// What can only be done beside the server: the tenant and its first account.
	s.must(t, "tenant", "create", "--name", "Plant", "--slug", "plant")
	s.must(t, "account", "create", "--username", "plant.admin", "--role", "tenant_admin",
		"--password-env", "E2E_CONSOLE_PASSWORD")
	s.start(t, addr)

	c := &console{t: t, base: "http://" + addr + "/api/admin/v1"}
	c.token = c.call(200, "POST", "/auth/login", map[string]any{"username": "plant.admin", "password": password})["access_token"].(string)
	s.secret(c.token)

	gatewayProduct := c.call(201, "POST", "/products", map[string]any{"name": "Gateway", "key": "gateway-api",
		"category": "industrial_gateway", "protocol_config": json.RawMessage(dtuLink)})
	meterProduct := c.call(201, "POST", "/products", map[string]any{"name": "Meter", "category": "modbus_meter",
		"thing_model": json.RawMessage(dtuMeterModel), "protocol_config": json.RawMessage(dtuMeterTable)})
	require.Equal(t, false, gatewayProduct["allow_plaintext_control"])
	gateway := c.call(201, "POST", "/devices", map[string]any{"product_id": gatewayProduct["id"], "device_key": "SN-API-1"})
	meter := c.call(201, "POST", "/devices", map[string]any{"product_id": meterProduct["id"], "device_key": "M1",
		"parent_id": gateway["id"], "address": "1"})
	meterPath := "/devices/" + meter["id"].(string)

	encoded := s.must(t, "device", "serial-key", "--product", "gateway-api", "--serial", "SN-API-1")
	s.secret(encoded)
	key, err := hex.DecodeString(encoded)
	require.NoError(t, err)

	simulated := sim.DefaultMeter(1, 11)
	simulated.SetHolding(0, 2301)
	plain := sim.DTUConfig{Address: dtuAddr, Product: "gateway-api", Serial: "SN-API-1", Key: key,
		Meters: []*sim.Meter{simulated}, Retry: 100 * time.Millisecond}
	// run connects a DTU; stop disconnects it for good.
	run := func(config sim.DTUConfig) (stop func()) {
		t.Helper()
		d, err := sim.NewDTU(config)
		require.NoError(t, err)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- d.Run(ctx) }()
		stopped := false
		stop = func() {
			if !stopped {
				stopped = true
				cancel()
				require.NoError(t, <-done)
			}
		}
		// Before the server is stopped, so that its cleanup finds no connection.
		t.Cleanup(stop)
		return stop
	}
	eventually := func(what string, f func() bool) {
		t.Helper()
		require.Eventually(t, f, 20*time.Second, 100*time.Millisecond, "%s: %s", what, &s.logs)
	}
	// linked reports whether the meter is online with that kind of link.
	linked := func(encrypted bool) func() bool {
		return func() bool {
			d := c.call(200, "GET", meterPath, nil)
			return d["online"] == true && d["link_encrypted"] == encrypted
		}
	}
	latest := func(property string) any {
		t.Helper()
		for _, v := range c.call(200, "GET", meterPath+"/data", nil)["items"].([]any) {
			if item := v.(map[string]any); item["property"] == property {
				return item["value"]
			}
		}
		return nil
	}
	write := func(setpoint float64) map[string]any {
		t.Helper()
		return c.call(200, "POST", meterPath+"/properties", map[string]any{"values": map[string]any{"setpoint": setpoint}})
	}

	// Over TLS: read, and write with read-back.
	secure := plain
	secure.Address = tlsAddr
	secure.TLS, err = sim.TLSConfig(certFile)
	require.NoError(t, err)
	stop := run(secure)
	eventually("online over TLS", linked(true))
	eventually("read", func() bool { return latest("voltage") == 230.1 })
	out := write(23.5)
	require.Equal(t, "applied", out["outcome"], "%v", out)
	require.Equal(t, map[string]any{"values": map[string]any{"setpoint": 23.5}}, out["result"])
	require.Equal(t, uint16(235), simulated.Holding(10))
	eventually("in the data", func() bool { return latest("setpoint") == 23.5 })

	// Over the plain listener, without the opt-in: refused, and nothing arrives.
	stop()
	eventually("offline", func() bool {
		d := c.call(200, "GET", meterPath, nil)
		return d["online"] == false && d["link_encrypted"] == nil
	})
	run(plain)
	eventually("online without TLS", linked(false))
	out = write(42)
	require.Equal(t, "refused", out["outcome"], "%v", out)
	require.Equal(t, "link_not_encrypted", out["error_code"])
	require.Nil(t, out["sent_at"])
	// Polling goes on, and shows the value the meter still has.
	since := time.Now()
	eventually("polled again", func() bool {
		for _, v := range c.call(200, "GET", meterPath+"/data", nil)["items"].([]any) {
			item := v.(map[string]any)
			at, err := time.Parse(time.RFC3339, item["at"].(string))
			require.NoError(t, err)
			if item["property"] == "setpoint" && at.After(since) {
				return item["value"] == 23.5
			}
		}
		return false
	})
	require.Equal(t, uint16(235), simulated.Holding(10))

	// With the opt-in the same write goes through.
	c.call(200, "PATCH", "/products/"+gatewayProduct["id"].(string), map[string]any{"allow_plaintext_control": true})
	out = write(42)
	require.Equal(t, "applied", out["outcome"], "%v", out)
	require.Equal(t, uint16(420), simulated.Holding(10))
	eventually("in the data", func() bool { return latest("setpoint") == 42.0 })
}
