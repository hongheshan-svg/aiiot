package sim

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// OTAResponse is what the firmware reads from the OTA response. Unknown keys
// and values of an unexpected JSON type are ignored, as in the firmware.
type OTAResponse struct {
	Activation *Activation
	// MQTT and WebSocket hold the string and number members of their section;
	// a nil map means the section is absent.
	MQTT       Settings
	WebSocket  Settings
	ServerTime *ServerTime
	Firmware   *Firmware
	// WebRTC is a platform extension the stock firmware ignores.
	WebRTC *WebRTC
}

// Activation is the pending binding of a device.
type Activation struct {
	Message   string
	Code      string
	Challenge string
	TimeoutMS int // parsed by the firmware but unused

	HasCode      bool
	HasChallenge bool
}

// Settings mirrors the NVS namespace a config section is stored in.
type Settings map[string]any // string or int

// String returns a string setting, or "".
func (s Settings) String(key string) string { v, _ := s[key].(string); return v }

// Int returns a numeric setting, or 0.
func (s Settings) Int(key string) int { v, _ := s[key].(int); return v }

// ServerTime is the server clock.
type ServerTime struct {
	TimestampMS    float64
	TimezoneOffset int // minutes east of UTC
}

// Firmware describes the offered firmware.
type Firmware struct {
	Version string
	URL     string
	Force   bool
	// Upgrade reports whether the firmware would download and install it.
	Upgrade bool
}

// WebRTC is the optional webrtc section.
type WebRTC struct {
	URL   string
	Token string
}

// ActivationPending reports whether the firmware would stay in its activation
// loop.
func (r *OTAResponse) ActivationPending() bool {
	return r.Activation != nil && (r.Activation.HasCode || r.Activation.HasChallenge)
}

type object = map[string]json.RawMessage

// member looks a key up as cJSON_GetObjectItem does (ignoring case).
func member(o object, key string) json.RawMessage {
	if v, ok := o[key]; ok {
		return v
	}
	for k, v := range o {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return nil
}

func asObject(raw json.RawMessage) (object, bool) {
	var o object
	if len(raw) == 0 || json.Unmarshal(raw, &o) != nil || o == nil {
		return nil, false
	}
	return o, true
}

func asString(raw json.RawMessage) (string, bool) {
	var s *string
	if len(raw) == 0 || json.Unmarshal(raw, &s) != nil || s == nil {
		return "", false
	}
	return *s, true
}

func asNumber(raw json.RawMessage) (float64, bool) {
	var f *float64
	if len(raw) == 0 || json.Unmarshal(raw, &f) != nil || f == nil {
		return 0, false
	}
	return *f, true
}

// valueInt is cJSON's valueint: truncated and saturated.
func valueInt(f float64) int {
	return int(max(math.MinInt32, min(math.MaxInt32, f)))
}

// ParseOTAResponse parses a response body for a device running current.
func ParseOTAResponse(body []byte, current string) (*OTAResponse, error) {
	if !json.Valid(body) {
		return nil, errors.New("sim: OTA response is not valid JSON")
	}
	root, _ := asObject(body)
	r := &OTAResponse{}

	if o, ok := asObject(member(root, "activation")); ok {
		a := &Activation{}
		a.Message, _ = asString(member(o, "message"))
		a.Code, a.HasCode = asString(member(o, "code"))
		a.Challenge, a.HasChallenge = asString(member(o, "challenge"))
		if f, ok := asNumber(member(o, "timeout_ms")); ok {
			a.TimeoutMS = valueInt(f)
		}
		r.Activation = a
	}

	section := func(name string) Settings {
		o, ok := asObject(member(root, name))
		if !ok {
			return nil
		}
		s := Settings{}
		for k, raw := range o {
			if v, ok := asString(raw); ok {
				s[k] = v
			} else if f, ok := asNumber(raw); ok {
				s[k] = valueInt(f)
			}
		}
		return s
	}
	r.MQTT = section("mqtt")
	r.WebSocket = section("websocket")

	if o, ok := asObject(member(root, "server_time")); ok {
		if ts, ok := asNumber(member(o, "timestamp")); ok {
			st := &ServerTime{TimestampMS: ts}
			if f, ok := asNumber(member(o, "timezone_offset")); ok {
				st.TimezoneOffset = valueInt(f)
			}
			r.ServerTime = st
		}
	}

	if o, ok := asObject(member(root, "firmware")); ok {
		fw := &Firmware{}
		var hasVersion, hasURL bool
		fw.Version, hasVersion = asString(member(o, "version"))
		fw.URL, hasURL = asString(member(o, "url"))
		if f, ok := asNumber(member(o, "force")); ok {
			fw.Force = valueInt(f) == 1
		}
		if hasVersion && hasURL {
			fw.Upgrade = fw.Force || newerVersion(current, fw.Version)
		}
		r.Firmware = fw
	}

	if o, ok := asObject(member(root, "webrtc")); ok {
		w := &WebRTC{}
		w.URL, _ = asString(member(o, "url"))
		w.Token, _ = asString(member(o, "token"))
		r.WebRTC = w
	}
	return r, nil
}

// newerVersion compares dot-separated decimal versions as the firmware does.
func newerVersion(current, offered string) bool {
	parse := func(s string) []int {
		var out []int
		for _, seg := range strings.Split(s, ".") {
			n, err := strconv.ParseInt(seg, 10, 32)
			if err != nil || strings.HasPrefix(seg, "+") {
				return nil
			}
			out = append(out, int(n))
		}
		return out
	}
	c, n := parse(current), parse(offered)
	if c == nil || n == nil {
		return false
	}
	for i := range min(len(c), len(n)) {
		if n[i] != c[i] {
			return n[i] > c[i]
		}
	}
	return len(n) > len(c)
}

// systemInfo is the request body, shaped like docs/ota_zh.md section 2.2.
func (d *Device) systemInfo() ([]byte, error) {
	id := d.cfg.Identity
	return json.Marshal(map[string]any{
		"version":                2,
		"language":               id.Language,
		"flash_size":             16777216,
		"minimum_free_heap_size": "65536",
		"mac_address":            id.MAC,
		"uuid":                   id.ClientID,
		"chip_model_name":        "esp32s3",
		"chip_info":              map[string]any{"model": 9, "cores": 2, "revision": 2, "features": 18},
		"application": map[string]any{
			"name":         "xiaozhi",
			"version":      id.Version,
			"compile_time": "Jan  1 2026T00:00:00Z",
			"idf_version":  "v6.1",
			"elf_sha256":   strings.Repeat("0", 64),
		},
		"partition_table": []map[string]any{
			{"label": "nvs", "type": 1, "subtype": 2, "address": 36864, "size": 16384},
			{"label": "ota_0", "type": 0, "subtype": 16, "address": 131072, "size": 4128768},
			{"label": "ota_1", "type": 0, "subtype": 17, "address": 4259840, "size": 4128768},
		},
		"ota": map[string]any{"label": "ota_0"},
		"board": map[string]any{
			"type": id.Board, "name": id.Board, "manufacturer": "aiiot-sim",
			"ssid": "aiiot-sim", "rssi": -55, "channel": 6, "ip": "192.0.2.10", "mac": id.MAC,
		},
		"protocol": map[string]any{"features": d.features()},
	})
}

func (d *Device) post(ctx context.Context, url string, body []byte) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, d.cfg.Timeouts.HTTP)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	id := d.cfg.Identity
	version := "1"
	if id.SerialNumber != "" {
		version = "2"
		req.Header.Set("Serial-Number", id.SerialNumber)
	}
	req.Header.Set("Activation-Version", version)
	req.Header.Set("Device-Id", id.MAC)
	req.Header.Set("Client-Id", id.ClientID)
	req.Header.Set("User-Agent", id.UserAgent())
	req.Header.Set("Accept-Language", id.Language)
	req.Header.Set("Content-Type", "application/json")
	res, err := d.cfg.HTTPClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, data, err
}

// CheckIn performs one OTA query and remembers the websocket settings.
func (d *Device) CheckIn(ctx context.Context) (*OTAResponse, error) {
	if d.cfg.OTAURL == "" {
		return nil, errors.New("sim: no OTA URL")
	}
	body, err := d.systemInfo()
	if err != nil {
		return nil, err
	}
	d.emit(Event{Dir: DirSend, Type: "ota", Size: len(body), Message: body,
		Detail: map[string]any{"lang": d.cfg.Identity.Language}})
	start := time.Now()
	status, data, err := d.post(ctx, d.cfg.OTAURL, body)
	if err != nil {
		return nil, fmt.Errorf("sim: OTA check-in: %w", err)
	}
	if status != http.StatusOK {
		d.emit(Event{Dir: DirRecv, Type: "ota", Size: len(data), Detail: map[string]any{"status": status}})
		return nil, fmt.Errorf("sim: OTA check-in: status %d", status)
	}
	r, err := ParseOTAResponse(data, d.cfg.Identity.Version)
	if err != nil {
		return nil, err
	}
	detail := map[string]any{
		"status":      status,
		"websocket":   r.WebSocket != nil,
		"mqtt":        r.MQTT != nil,
		"webrtc":      r.WebRTC != nil,
		"server_time": r.ServerTime != nil,
		"firmware":    r.Firmware != nil,
		"activation":  r.ActivationPending(),
		"request_ms":  millis(time.Since(start)),
	}
	if r.WebSocket != nil {
		detail["websocket_url"] = r.WebSocket.String("url")
		detail["websocket_version"] = r.WebSocket.Int("version")
	}
	if r.WebRTC != nil {
		detail["webrtc_url"] = r.WebRTC.URL
	}
	if r.ServerTime != nil {
		detail["timestamp"] = r.ServerTime.TimestampMS
		detail["timezone_offset"] = r.ServerTime.TimezoneOffset
	}
	if r.Firmware != nil {
		detail["firmware_version"] = r.Firmware.Version
		detail["firmware_upgrade"] = r.Firmware.Upgrade
	}
	d.emit(Event{Dir: DirRecv, Type: "ota", Size: len(data), Detail: detail})
	d.logf("OTA check-in ok (websocket=%t mqtt=%t activation=%t)", r.WebSocket != nil, r.MQTT != nil, r.ActivationPending())
	// NVS semantics: absent keys keep their old value.
	for k, v := range r.WebSocket {
		d.websocket[k] = v
	}
	if d.mqtt != nil {
		for k, v := range r.MQTT {
			d.mqttSettings[k] = v
		}
	}
	return r, nil
}

func (d *Device) checkInRetry(ctx context.Context) (*OTAResponse, error) {
	delay := d.cfg.Timeouts.OTARetry
	for attempt := 1; ; attempt++ {
		r, err := d.CheckIn(ctx)
		if err == nil || attempt >= d.cfg.OTAAttempts {
			return r, err
		}
		d.logf("%v; retrying in %s", err, delay)
		if err := sleep(ctx, delay); err != nil {
			return nil, err
		}
		delay *= 2
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// ActivationPayload is the body of the activate request.
func ActivationPayload(id Identity, challenge string) []byte {
	if id.SerialNumber == "" {
		return []byte("{}")
	}
	var sum string // empty when the chip has no HMAC key
	if len(id.HMACKey) > 0 {
		mac := hmac.New(sha256.New, id.HMACKey)
		mac.Write([]byte(challenge))
		sum = hex.EncodeToString(mac.Sum(nil))
	}
	b, _ := json.Marshal(struct {
		Algorithm    string `json:"algorithm"`
		SerialNumber string `json:"serial_number"`
		Challenge    string `json:"challenge"`
		HMAC         string `json:"hmac"`
	}{"hmac-sha256", id.SerialNumber, challenge, sum})
	return b
}

func activateURL(otaURL string) string {
	if !strings.HasSuffix(otaURL, "/") {
		otaURL += "/"
	}
	return otaURL + "activate"
}

// activate sends one activate request and returns the HTTP status.
func (d *Device) activate(ctx context.Context, challenge string) (int, error) {
	body := ActivationPayload(d.cfg.Identity, challenge)
	// The HMAC is a proof of the key, so only the size is reported.
	d.emit(Event{Dir: DirSend, Type: "activation", Size: len(body),
		Detail: map[string]any{"lang": d.cfg.Identity.Language}})
	status, data, err := d.post(ctx, activateURL(d.cfg.OTAURL), body)
	if err != nil {
		return 0, err
	}
	d.emit(Event{Dir: DirRecv, Type: "activation", Size: len(data), Detail: map[string]any{"status": status}})
	return status, nil
}

// ErrActivationTimeout is returned when the device was not bound in time.
var ErrActivationTimeout = errors.New("sim: device was not activated in time")

// attemptsPerCheck is the number of activate requests between two OTA queries.
const attemptsPerCheck = 10

// Boot checks in and, while the response asks for activation, polls the
// activation endpoint as the firmware does. It returns the first response
// without a pending activation.
func (d *Device) Boot(ctx context.Context) (*OTAResponse, error) {
	var deadline context.Context
	var lastCode string
	installs := 0
	for {
		use := ctx
		if deadline != nil {
			use = deadline
		}
		r, err := d.checkInRetry(use)
		if err != nil {
			return nil, activationError(ctx, deadline, err)
		}
		if r.Firmware != nil && r.Firmware.Upgrade {
			if d.cfg.Upgrade == UpgradeSkip {
				d.warnf("server offers a firmware upgrade; the firmware would install it and reboot, the simulator skips it",
					map[string]any{"version": r.Firmware.Version})
			} else {
				if installs == maxInstalls {
					return nil, fmt.Errorf("sim: offered an upgrade %d times in one boot", installs+1)
				}
				installs++
				restarted, err := d.install(use, r.Firmware)
				if err != nil {
					return nil, err
				}
				if restarted {
					continue
				}
			}
		}
		if !r.ActivationPending() {
			return r, nil
		}
		if deadline == nil {
			var cancel context.CancelFunc
			deadline, cancel = context.WithTimeout(ctx, d.cfg.Timeouts.Activation)
			defer cancel()
		}
		a := r.Activation
		if a.HasCode && a.Code != lastCode {
			lastCode = a.Code
			d.logf("activation code: %s (%s)", a.Code, strings.ReplaceAll(a.Message, "\n", " "))
			d.emit(Event{Dir: DirLocal, Type: "activation", State: "code",
				Detail: map[string]any{"code": a.Code, "message": a.Message}})
		}
		if !a.HasChallenge {
			d.warnf("activation without a challenge: the firmware never calls activate", nil)
		}
		for range attemptsPerCheck {
			wait := d.cfg.Timeouts.ActivationFailed
			if a.HasChallenge {
				status, err := d.activate(deadline, a.Challenge)
				switch {
				case err != nil:
					d.logf("activate: %v", err)
				case status == http.StatusOK:
					wait = 0
				case status == http.StatusAccepted:
					wait = d.cfg.Timeouts.ActivationPending
				default:
					d.logf("activate: status %d", status)
				}
			}
			if wait == 0 {
				d.logf("activated")
				d.emit(Event{Dir: DirLocal, Type: "activation", State: "done"})
				break
			}
			if err := sleep(deadline, wait); err != nil {
				return nil, activationError(ctx, deadline, err)
			}
		}
		if err := deadline.Err(); err != nil {
			return nil, activationError(ctx, deadline, err)
		}
	}
}

func activationError(parent, deadline context.Context, err error) error {
	if deadline != nil && deadline.Err() != nil && parent.Err() == nil {
		return ErrActivationTimeout
	}
	return err
}
