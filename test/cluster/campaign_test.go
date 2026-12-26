//go:build cluster

package cluster

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

func command(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	return string(out), err
}

func release(t *testing.T, product, version string) string {
	t.Helper()
	token, err := admin.signIn()
	require.NoError(t, err)
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range map[string]string{"product_id": product, "version": version, "kind": "binary"} {
		require.NoError(t, w.WriteField(k, v))
	}
	part, err := w.CreateFormFile("file", "firmware.bin")
	require.NoError(t, err)
	_, err = part.Write([]byte(strings.Repeat("image "+version+" ", 20_000)))
	require.NoError(t, err)
	require.NoError(t, w.Close())
	req, err := http.NewRequest("POST", baseURL+"/api/admin/v1/firmware", &body)
	require.NoError(t, err)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", "drill-"+uuid.NewString())
	res, err := client.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.Equal(t, 201, res.StatusCode, "%s", raw)
	var f struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(raw, &f))
	admin.call(t, "POST", "/firmware/"+f.ID+"/release", nil)
	return f.ID
}

func campaign(t *testing.T) {
	const n = 30
	run := fmt.Sprint(time.Now().Unix())
	key := "drill-fw-" + run
	product := ensure(t, key, map[string]any{"name": "Drill firmware", "category": "industrial_gateway",
		"allow_plaintext_control": true})
	master, err := base64.StdEncoding.DecodeString(settings["AIIOT_MASTER_KEY"])
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(); wg.Wait() })
	dtus := make([]*sim.DTU, n)
	ids := make([]string, n)
	for i := range n {
		serial := fmt.Sprintf("fw-%s-%02d", run, i)
		ids[i] = enter(t, map[string]any{"product_id": product, "device_key": serial})
		secret, err := device.SerialKey(master, key, serial)
		require.NoError(t, err)
		dtus[i], err = sim.NewDTU(sim.DTUConfig{Address: dtuAddr, Product: key, Serial: serial, Key: secret,
			Retry: 500 * time.Millisecond, Firmware: "1.0.0", Upgrade: sim.UpgradeInstall})
		require.NoError(t, err)
		d := dtus[i]
		wg.Go(func() { _ = d.Run(ctx) })
	}
	online := func() string {
		return psql(t, "SELECT count(*) FROM devices WHERE online AND product_id = '"+product+"'")[0]
	}
	require.Eventually(t, func() bool { return online() == fmt.Sprint(n) }, 30*time.Second, time.Second)
	firmware := release(t, product, "2.0.0")
	id := admin.call(t, "POST", "/firmware-campaigns",
		map[string]any{"firmware_id": firmware, "target": "all", "name": "drill"})["id"].(string)
	admin.call(t, "POST", "/firmware-campaigns/"+id+"/start", map[string]any{})
	// One node goes down and comes back while the campaign runs.
	compose(t, "restart", "-t", "30", "aiiotd-2")
	healthy(t)
	done := "SELECT count(*), count(DISTINCT device_id), count(*) FILTER (WHERE status = 'succeeded'), " +
		"coalesce(max(attempts), 0) FROM ota_records WHERE device_id IN (SELECT id FROM devices WHERE product_id = '" + product + "')"
	require.Eventuallyf(t, func() bool { return strings.HasPrefix(psql(t, done)[0], fmt.Sprintf("%d|%d|%d|", n, n, n)) },
		150*time.Second, 2*time.Second, "records|devices|succeeded|most attempts")
	t.Logf("campaign: records|devices|succeeded|most attempts = %s", psql(t, done)[0])
	require.True(t, strings.HasSuffix(psql(t, done)[0], "|1"), "a device was offered twice")
	for _, d := range dtus {
		require.Equal(t, "2.0.0", d.Version())
	}
}
