package sim

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseOTAResponse(t *testing.T) {
	r, err := ParseOTAResponse([]byte(`{
		"mqtt": {"endpoint":"mqtt.example.com:8883","keepalive":240,"nested":{"a":1},"flag":true},
		"websocket": {"url":"wss://ws.example.com/xiaozhi/v1/","token":"tok","version":3},
		"server_time": {"timestamp":1794448800000,"timezone_offset":480},
		"firmware": {"version":"2.6.2","url":"https://firmware.example.com/a.bin"},
		"activation": {"code":"123456","message":"m","challenge":"c","timeout_ms":30000},
		"webrtc": {"url":"https://example.com/rtc","token":"rtc"},
		"unknown": [1,2]}`), "2.6.1")
	require.NoError(t, err)
	require.Equal(t, Settings{"endpoint": "mqtt.example.com:8883", "keepalive": 240}, r.MQTT)
	require.Equal(t, "tok", r.WebSocket.String("token"))
	require.Equal(t, 3, r.WebSocket.Int("version"))
	require.Equal(t, &ServerTime{TimestampMS: 1794448800000, TimezoneOffset: 480}, r.ServerTime)
	require.True(t, r.Firmware.Upgrade)
	require.Equal(t, &Activation{Message: "m", Code: "123456", Challenge: "c", TimeoutMS: 30000,
		HasCode: true, HasChallenge: true}, r.Activation)
	require.True(t, r.ActivationPending())
	require.Equal(t, &WebRTC{URL: "https://example.com/rtc", Token: "rtc"}, r.WebRTC)

	// Wrong types are ignored and keys match regardless of case.
	r, err = ParseOTAResponse([]byte(`{"WebSocket":{"url":1,"version":"3"},"mqtt":null,
		"activation":{"code":123456},"server_time":{"timestamp":"x"},"firmware":{"version":"9.0.0"}}`), "2.6.1")
	require.NoError(t, err)
	require.Nil(t, r.MQTT)
	require.NotNil(t, r.WebSocket)
	require.Zero(t, r.WebSocket.Int("version"))
	require.False(t, r.ActivationPending())
	require.Nil(t, r.ServerTime)
	require.False(t, r.Firmware.Upgrade)

	r, err = ParseOTAResponse([]byte(`{}`), "2.6.1")
	require.NoError(t, err)
	require.Equal(t, &OTAResponse{}, r)
	_, err = ParseOTAResponse([]byte(`{"a":`), "2.6.1")
	require.Error(t, err)
}

func TestFirmwareVersions(t *testing.T) {
	for _, c := range []struct {
		current, offered string
		want             bool
	}{
		{"2.6.1", "2.6.2", true}, {"2.6.1", "2.6.1", false}, {"2.6.1", "2.6.1.0", true},
		{"2.6.1", "2.5.9", false}, {"2.6.1", "3.0.0-beta", false}, {"dev", "9", false},
	} {
		require.Equal(t, c.want, newerVersion(c.current, c.offered), "%s -> %s", c.current, c.offered)
	}
	r, err := ParseOTAResponse([]byte(`{"firmware":{"version":"1.0.0","url":"u","force":1}}`), "2.6.1")
	require.NoError(t, err)
	require.True(t, r.Firmware.Upgrade)
}

func fastTimeouts() Timeouts {
	return Timeouts{
		ActivationPending: 10 * time.Millisecond, ActivationFailed: 10 * time.Millisecond,
		Activation: 5 * time.Second, Hello: 3 * time.Second, Reply: 3 * time.Second, ReplyTotal: 5 * time.Second,
		AbortGrace: 200 * time.Millisecond, AbortQuiet: 300 * time.Millisecond,
	}
}

func newTestDevice(t *testing.T, cfg Config) *Device {
	t.Helper()
	if cfg.Timeouts == (Timeouts{}) {
		cfg.Timeouts = fastTimeouts()
	}
	d, err := NewDevice(cfg)
	require.NoError(t, err)
	return d
}

func TestCheckInRequest(t *testing.T) {
	m := newMock(t)
	d := newTestDevice(t, Config{OTAURL: m.otaURL()})
	r, err := d.Boot(t.Context())
	require.NoError(t, err)
	require.Equal(t, m.wsURL(), r.WebSocket.String("url"))

	h := m.otaHeaders[0]
	require.Equal(t, DefaultBaseMAC, h.Get("Device-Id"))
	require.Regexp(t, `^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`, h.Get("Client-Id"))
	require.Equal(t, "aiiot-sim/"+DefaultVersion, h.Get("User-Agent"))
	require.Equal(t, "1", h.Get("Activation-Version"))
	require.Equal(t, "en-US", h.Get("Accept-Language"))
	require.Equal(t, "application/json", h.Get("Content-Type"))
	require.Empty(t, h.Values("Serial-Number"))

	b := m.otaBodies[0]
	require.EqualValues(t, 2, b["version"])
	require.Equal(t, h.Get("Client-Id"), b["uuid"])
	require.Equal(t, DefaultBaseMAC, b["mac_address"])
	require.Equal(t, DefaultVersion, b["application"].(map[string]any)["version"])
	require.Equal(t, map[string]any{"mcp": true, "mcp_20260728": true, "udp_probe": true, "aec": false,
		"glyph_push": false}, b["protocol"].(map[string]any)["features"])
}

func TestActivationV1(t *testing.T) {
	m := newMock(t)
	m.code, m.challenge, m.activations = "246810", "challenge-1", 2
	var codes []string
	d := newTestDevice(t, Config{OTAURL: m.otaURL(), OnEvent: func(e Event) {
		if e.Type == "activation" && e.State == "code" {
			codes = append(codes, e.Detail["code"].(string))
		}
	}})
	r, err := d.Boot(t.Context())
	require.NoError(t, err)
	require.False(t, r.ActivationPending())
	require.Equal(t, []string{"246810"}, codes)
	require.Equal(t, []string{"{}", "{}", "{}"}, m.actBodies)
	require.Equal(t, "/xiaozhi/ota/activate", m.actPaths[0])
	require.Equal(t, "1", m.actHeaders[0].Get("Activation-Version"))
	require.Len(t, m.otaBodies, 2, "OTA is queried again after activation")
}

func TestActivationV2(t *testing.T) {
	m := newMock(t)
	m.code, m.challenge = "1", "22222222-3333-4444-8555-666666666666"
	id, err := NewIdentity("", 0)
	require.NoError(t, err)
	id.SerialNumber, id.HMACKey = "SIM-SERIAL-0001", []byte("synthetic test key, not a secret")
	// The URL without a trailing slash gets one before "activate".
	d := newTestDevice(t, Config{OTAURL: m.srv.URL + "/xiaozhi/ota/", Identity: id})
	_, err = d.Boot(t.Context())
	require.NoError(t, err)
	require.Equal(t, "2", m.actHeaders[0].Get("Activation-Version"))
	require.Equal(t, id.SerialNumber, m.actHeaders[0].Get("Serial-Number"))
	mac := hmac.New(sha256.New, id.HMACKey)
	mac.Write([]byte(m.challenge))
	var got map[string]string
	require.NoError(t, json.Unmarshal([]byte(m.actBodies[0]), &got))
	require.Equal(t, map[string]string{"algorithm": "hmac-sha256", "serial_number": id.SerialNumber,
		"challenge": m.challenge, "hmac": hex.EncodeToString(mac.Sum(nil))}, got)
	require.Equal(t, "http://h/p/activate", activateURL("http://h/p"))
}

func TestLanguage(t *testing.T) {
	m := newMock(t)
	m.code, m.challenge = "1", "c"
	id, err := NewIdentity("", 0)
	require.NoError(t, err)
	id.Language = "ja-JP"
	var recorded []any
	d := newTestDevice(t, Config{OTAURL: m.otaURL(), Identity: id, OnEvent: func(e Event) {
		if e.Dir == DirSend {
			recorded = append(recorded, e.Detail["lang"])
		}
	}})
	_, err = d.Boot(t.Context())
	require.NoError(t, err)
	require.Equal(t, "ja-JP", m.otaHeaders[0].Get("Accept-Language"))
	require.Equal(t, "ja-JP", m.actHeaders[0].Get("Accept-Language"))
	require.Equal(t, "ja-JP", m.otaBodies[0]["language"])
	require.Equal(t, []any{"ja-JP", "ja-JP", "ja-JP"}, recorded) // check-in, activate, check-in
}

func TestActivationTimeout(t *testing.T) {
	for _, challenge := range []string{"c", ""} {
		m := newMock(t)
		m.code, m.challenge, m.activations = "1", challenge, -1
		to := fastTimeouts()
		to.Activation = 300 * time.Millisecond
		d := newTestDevice(t, Config{OTAURL: m.otaURL(), Timeouts: to})
		_, err := d.Boot(t.Context())
		require.ErrorIs(t, err, ErrActivationTimeout)
		m.mu.Lock() // the handler of a last request may still be writing
		if challenge == "" {
			require.Empty(t, m.actBodies, "no activate request without a challenge")
		} else {
			require.NotEmpty(t, m.actBodies)
			require.Greater(t, len(m.otaBodies), 1, "OTA is queried again after ten attempts")
		}
		m.mu.Unlock()
	}
}

func TestMQTTPreferred(t *testing.T) {
	m := newMock(t)
	m.ota = func(bool) map[string]any {
		return map[string]any{"mqtt": map[string]any{}, "websocket": map[string]any{"url": m.wsURL()}}
	}
	d := newTestDevice(t, Config{OTAURL: m.otaURL()})
	require.ErrorContains(t, d.Run(t.Context()).Err, "MQTT")
	d = newTestDevice(t, Config{OTAURL: m.otaURL(), IgnoreMQTT: true})
	require.NoError(t, d.Run(t.Context()).Err)
}

func TestTransportSelection(t *testing.T) {
	_, err := NewDevice(Config{OTAURL: "http://example.invalid/", Transport: "webrtc"})
	require.ErrorIs(t, err, ErrNotImplemented)
	require.ErrorContains(t, err, "not implemented yet")
	_, err = NewDevice(Config{OTAURL: "http://example.invalid/", Transport: "carrier-pigeon"})
	require.Error(t, err)
}
