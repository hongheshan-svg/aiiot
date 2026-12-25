package e2e

// The app as a general framework, from end to end: a DTU with a meter that the
// vendor enters, the customer who claims it with a code and follows it in the
// app, and a product that nothing was set up to show.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/gateway/gatewaytest"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

func TestAppFrameworkSQLite(t *testing.T) {
	parallel(t)
	appFramework(t, config.Store{Driver: config.StoreSQLite})
}

func TestAppFrameworkPostgres(t *testing.T) {
	parallel(t)
	appFramework(t, config.Store{Driver: config.StorePostgres, DSN: config.DSN(storetest.PostgresDSN(t))})
}

// items are the entries of a list in an answer.
func items(t *testing.T, answer map[string]any) []map[string]any {
	t.Helper()
	out := []map[string]any{}
	for _, v := range answer["items"].([]any) {
		out = append(out, v.(map[string]any))
	}
	return out
}

func appFramework(t *testing.T, db config.Store) {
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
	s.must(t, "setup", "--json", "--locale", "en-US", "--app-key", "e2e-app")
	s.must(t, "account", "create", "--username", "plant.admin", "--role", "tenant_admin",
		"--password-env", "E2E_CONSOLE_PASSWORD")
	s.start(t, addr)

	// The vendor enters the gateway and its meter.
	c := &console{t: t, base: "http://" + addr + "/api/admin/v1"}
	c.token = c.call(http.StatusOK, "POST", "/auth/login",
		map[string]any{"username": "plant.admin", "password": password})["access_token"].(string)
	s.secret(c.token)
	gatewayProduct := c.call(201, "POST", "/products", map[string]any{"name": "Gateway", "key": "gateway-app",
		"category": "industrial_gateway", "protocol_config": json.RawMessage(dtuLink)})
	meterProduct := c.call(201, "POST", "/products", map[string]any{"name": "Meter", "category": "modbus_meter",
		"thing_model": json.RawMessage(dtuMeterModel), "protocol_config": json.RawMessage(dtuMeterTable)})
	gateway := c.call(201, "POST", "/devices", map[string]any{"product_id": gatewayProduct["id"], "device_key": "SN-APP-1"})
	meter := c.call(201, "POST", "/devices", map[string]any{"product_id": meterProduct["id"], "device_key": "M1",
		"name": "Pump", "parent_id": gateway["id"], "address": "1"})
	c.call(201, "POST", "/alarm-rules", map[string]any{"product_id": meterProduct["id"], "property": "voltage",
		"comparison": ">", "threshold": 250, "clear_threshold": 245, "severity": "critical"})
	claimCode := c.call(201, "POST", "/devices/"+gateway["id"].(string)+"/claim-code", map[string]any{})["code"].(string)
	s.secret(claimCode)
	s.secret(strings.ReplaceAll(claimCode, "-", ""))

	encoded := s.must(t, "device", "serial-key", "--product", "gateway-app", "--serial", "SN-APP-1")
	s.secret(encoded)
	key, err := hex.DecodeString(encoded)
	require.NoError(t, err)
	simulated := sim.DefaultMeter(1, 11)
	simulated.SetHolding(0, 2301)
	d, err := sim.NewDTU(sim.DTUConfig{Address: dtuAddr, Product: "gateway-app", Serial: "SN-APP-1", Key: key,
		Meters: []*sim.Meter{simulated}, Retry: 100 * time.Millisecond})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})

	// The customer signs up and claims the gateway.
	a := &parent{t: t, base: "http://" + addr + "/api/app/v1", key: "e2e-app"}
	userPassword := rand.Text()
	s.secret(userPassword)
	a.token = a.call(201, "POST", "/auth/email/register", map[string]any{
		"email": "customer@example.com", "password": userPassword, "nickname": "Customer"})["access_token"].(string)
	s.secret(a.token)
	a.call(404, "POST", "/devices/bind", map[string]any{"activation_code": "00000-00000-00000-00000"})
	bound := a.call(201, "POST", "/devices/bind", map[string]any{"activation_code": strings.ToLower(claimCode)})
	require.Equal(t, gateway["id"], bound["id"])

	home := items(t, a.call(200, "GET", "/devices", nil))
	require.Len(t, home, 1)
	require.EqualValues(t, 1, home[0]["child_count"])
	children := items(t, a.call(200, "GET", "/devices/"+gateway["id"].(string)+"/children", nil))
	require.Len(t, children, 1)
	require.Equal(t, meter["id"], children[0]["id"])
	meterPath := "/devices/" + meter["id"].(string)

	eventually := func(what string, f func() bool) {
		t.Helper()
		require.Eventually(t, f, 20*time.Second, 200*time.Millisecond, "%s: %s", what, &s.logs)
	}
	card := func(property string) any {
		for _, child := range items(t, a.call(200, "GET", "/devices/"+gateway["id"].(string)+"/children", nil)) {
			for _, v := range child["values"].([]any) {
				if v := v.(map[string]any); v["property"] == property {
					return v["value"]
				}
			}
		}
		return nil
	}
	eventually("the reading on the card", func() bool { return card("voltage") == 230.1 })
	eventually("the reading in the history", func() bool {
		return len(a.call(200, "GET", meterPath+"/history?property=voltage", nil)["points"].([]any)) > 0
	})

	// A threshold raises an alarm, which the list shows and the owner answers.
	simulated.SetHolding(0, 2601)
	eventually("the alarm", func() bool {
		home = items(t, a.call(200, "GET", "/devices", nil))
		return home[0]["active_alarms"] == 1.0
	})
	require.Equal(t, "critical", home[0]["alarm_severity"])
	alarms := items(t, a.call(200, "GET", "/alarms", nil))
	require.Len(t, alarms, 1)
	require.Equal(t, "voltage", alarms[0]["property"])
	require.EqualValues(t, 260.1, alarms[0]["value"])
	require.EqualValues(t, 250, alarms[0]["threshold"])
	acked := a.call(200, "POST", "/alarms/"+alarms[0]["id"].(string)+"/acknowledge", nil)
	require.Equal(t, "user", acked["acknowledged_by"])

	// The link is not encrypted: nothing is written over it.
	write := a.call(200, "PUT", meterPath+"/properties", map[string]any{"setpoint": 23.5})
	require.Equal(t, "link_not_encrypted", write["failed"].(map[string]any)["setpoint"].(map[string]any)["code"], "%v", write)

	// A product of the generic category with no display settings is displayable.
	plainProduct := c.call(201, "POST", "/products", map[string]any{"name": "Box", "category": "generic",
		"protocol": "dtu", "provisioning": "preregistered",
		"thing_model": json.RawMessage(`{"properties":[{"id":"level","type":"int","access":"r"},
			{"id":"open","type":"bool","access":"rw"}],"services":[{"id":"reset"}]}`)})
	box := c.call(201, "POST", "/devices", map[string]any{"product_id": plainProduct["id"], "device_key": "BOX-1"})
	boxCode := c.call(201, "POST", "/devices/"+box["id"].(string)+"/claim-code", map[string]any{})["code"].(string)
	s.secret(boxCode)
	a.call(201, "POST", "/devices/bind", map[string]any{"activation_code": boxCode})
	shown := a.call(200, "GET", "/devices/"+box["id"].(string), nil)["display"].(map[string]any)
	require.Equal(t, "generic", shown["module"])
	require.Equal(t, "device", shown["icon"])
	require.NotEmpty(t, shown["words"].(map[string]any)["bind"])
	require.Len(t, shown["card"], 2)
	// Its service has no name: it is marked so, and kept off the page.
	require.Len(t, shown["sections"], 2)
	services := items(t, a.call(200, "GET", "/devices/"+box["id"].(string)+"/services", nil))
	require.Equal(t, false, services[0]["named"])
}
