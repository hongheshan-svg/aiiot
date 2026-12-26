package xiaozhi

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/tap"
	"github.com/hongheshan-svg/aiiot/internal/tap/taptest"
)

const marker = "zqMARKERqz"

// plants are what may stand where a secret belongs.
var plants = []string{
	`"` + marker + `"`,
	`{"k":"` + marker + `","inner":"` + marker + `","password":"` + marker + `"}`,
	`["` + marker + `",{"token":"` + marker + `"}]`,
	`"Bearer ` + marker + `"`,
}

// Each message has "§" where a secret goes.
var messagesWithSecrets = []string{
	`{"type":"hello","transport":"udp","udp":{"server":"h","port":1,"key":§,"nonce":§}}`,
	`{"type":"hello","mqtt":§}`,
	`{"type":"hello","udp":§}`,
	`{"type":"hello","audio_params":§,"features":§,"token":§}`,
	`{"type":"listen","state":"start","mode":"auto","authorization":§}`,
	`{"type":"abort","reason":"x","key":§}`,
	`{"type":"goodbye","secret":§}`,
	`{"type":"stt","text":"hi","token":§}`,
	`{"type":"tts","state":"start","secret":§}`,
	`{"type":"llm","emotion":"happy","api_key":§}`,
	`{"type":"system","command":"reboot","password":§}`,
	`{"type":"alert","status":"x","wifi":{"password":§}}`,
	`{"type":"custom","payload":§}`,
	`{"type":"custom","payload":{"deep":{"deeper":{"password":§}}}}`,
	`{"type":"made_up","password":§}`,
	`{"type":§}`,
	`{"type":"mcp","payload":§}`,
	`{"type":"mcp","payload":{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"capabilities":{"vision":{"url":"https://h/e?sig=` + marker + `","token":§}}}}}`,
	`{"type":"mcp","payload":{"jsonrpc":"2.0","id":1,"method":"initialize","params":§}}`,
	`{"type":"mcp","payload":{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"self.wifi.set","arguments":{"password":§,"undeclared":§,"nested":{"token":§}}}}}`,
	`{"type":"mcp","payload":{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"other","arguments":§}}}`,
	`{"type":"mcp","payload":{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"{\"password\":\"` + marker + `\",\"net\":{\"wifi_key\":\"` + marker + `\"}}"}]}}}`,
	`{"type":"mcp","payload":{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"password: ` + marker + ` and https://u:p@h/f?t=` + marker + `"}]}}}`,
	`{"type":"mcp","payload":{"jsonrpc":"2.0","id":1,"result":{"token":§,"content":[{"type":"text","secret":§}]}}}`,
	`{"type":"mcp","payload":{"jsonrpc":"2.0","id":1,"result":§}}`,
	`{"type":"mcp","payload":{"jsonrpc":"2.0","id":1,"error":{"code":1,"message":"token=` + marker + `","data":§}}}`,
	`{"type":"notify","audio_url":"https://h/a.ogg?sig=` + marker + `","subtitles":§}`,
	`{"type":"notify","audio_url":§}`,
}

func TestNoSecretLeavesTheGateway(t *testing.T) {
	w := taptest.New(t, uuid.New(), uuid.New())
	d := &describer{}
	// A tool that declares what it takes, secrets included.
	d.tools.Declare("self.wifi.set", []byte(`{"type":"object","properties":{"password":{"type":"string"},
		"nested":{"type":"object","properties":{"token":{"type":"string"}}}}}`))
	send := func(text string) {
		for _, e := range d.Frame(true, []byte(text)) {
			w.Device.Emit(e)
		}
	}
	check := func() {
		full, hidden := w.Sent(t)
		for _, got := range []string{full, hidden} {
			if i := strings.Index(got, marker); i >= 0 {
				t.Fatalf("a secret left the gateway: …%s…", got[max(0, i-300):min(len(got), i+50)])
			}
		}
	}
	for _, m := range messagesWithSecrets {
		for _, p := range plants {
			text := strings.ReplaceAll(m, "§", p)
			// A message type or the name of a tool is not a secret field.
			if m == `{"type":§}` && p != plants[1] {
				continue
			}
			send(text)
			send(text[:len(text)-1]) // malformed
			send(text + "}")
		}
		check()
	}
	send("not json " + marker)
	send(`"` + marker + `"`)
	send(`[{"password":"` + marker + `"}]`)
	check()

	// Over HTTP.
	a := &adapter{tap: w.Hub}
	x := exchange{at: time.Now(), header: http.Header{"Authorization": {"Bearer " + marker},
		"X-Secret": {marker}, "Cookie": {marker}}}
	for _, p := range plants {
		x.body = []byte(strings.ReplaceAll(`{"version":2,"application":{"version":"1","token":§},
			"board":{"type":"b","ssid":§,"password":§},"psk":§}`, "§", p))
		a.show(w.Tenant, w.ID, tap.KindCheckIn, "check-in", x, checkInBody, 200, otaResponse{
			Firmware:   firmware{Version: "2", URL: "https://h/firmware/x?sig=" + marker},
			WebSocket:  &socketSettings{URL: "wss://h/v1/?token=" + marker, Token: marker},
			Activation: &activationBody{Code: marker, Message: "enter " + marker, Challenge: marker},
		})
		x.body = x.body[:len(x.body)-2]
		a.show(w.Tenant, w.ID, tap.KindCheckIn, "check-in", x, checkInBody, 400, map[string]string{"message": "malformed body"})
		x.body = []byte(strings.ReplaceAll(`{"algorithm":"hmac-sha256","serial_number":"S","challenge":§,"hmac":§}`, "§", p))
		a.show(w.Tenant, w.ID, tap.KindActivation, "activate", x, activateBody, 202, struct{}{})
		check()
	}
}

// What was said is hidden unless the watcher may read it, and what helps to
// bring a device up is shown.
func TestDescribe(t *testing.T) {
	w := taptest.New(t, uuid.New(), uuid.New())
	d := &describer{}
	for _, m := range []string{
		`{"type":"hello","version":3,"features":{"mcp":true},"transport":"websocket","audio_params":{"format":"opus","sample_rate":16000,"channels":1,"frame_duration":60}}`,
		`{"session_id":"11111111-2222-4333-8444-555555555555","type":"listen","state":"detect","text":"wake up robot"}`,
		`{"type":"mcp","payload":{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"self.contacts.call","description":"call someone","inputSchema":{"type":"object","properties":{"who":{"type":"string"},"times":{"type":"integer"}}}}]}}}`,
		`{"type":"mcp","payload":{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"self.contacts.call","arguments":{"who":"Grandma Zhang","times":2,"extra":"abc"}}}}`,
	} {
		for _, e := range d.Frame(true, []byte(m)) {
			w.Device.Emit(e)
		}
	}
	full, hidden := w.Sent(t)
	for _, want := range []string{`"kind":"hello"`, `"sample_rate":16000`, `"name":"listen.detect"`,
		"11111111-2222-4333-8444-555555555555", `"name":"tools/call self.contacts.call"`, `"times":2`,
		"call someone"} {
		require.Contains(t, hidden, want)
		require.Contains(t, full, want)
	}
	require.Contains(t, full, "wake up robot")
	require.Contains(t, full, "Grandma Zhang")
	require.NotContains(t, hidden, "robot")
	require.NotContains(t, hidden, "Grandma")
	require.Contains(t, hidden, "[13 characters]")
	require.Contains(t, full, `"extra":"<string, 3>"`)
	require.Contains(t, hidden, `"<field 1>":"<string, 3>"`)
}

// What a model or a device words freely is shown to who may read
// conversations only, names and words of its own in place of the protocol's
// included.
func TestWordsOfTheirOwnAreHidden(t *testing.T) {
	w := taptest.New(t, uuid.New(), uuid.New())
	d := &describer{}
	for i, m := range []string{
		`{"type":"llm","emotion":"§","text":"x"}`,
		`{"type":"alert","status":"§","message":"x","emotion":"§"}`,
		`{"type":"listen","state":"§","mode":"§"}`,
		`{"type":"tts","state":"§"}`,
		`{"type":"abort","reason":"§"}`,
		`{"type":"hello","transport":"§","version":"a §"}`,
		`{"type":"system","command":"§"}`,
		`{"type":"§","session_id":"a §"}`,
		`{"type":"stt","§":1}`,
		`{"type":"mcp","payload":{"jsonrpc":"2.0","id":1,"error":{"code":1,"message":"§","data":{"§":1}}}}`,
		`{"type":"mcp","payload":{"jsonrpc":"2.0","method":"§"}}`,
		`{"type":"mcp","payload":{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"t","arguments":{"§":{"§":1}}}}}`,
		`{"type":"mcp","payload":{"jsonrpc":"2.0","id":1,"result":{"§":1,"content":[{"type":"§","text":"{\"§\":1}"}]}}}`,
	} {
		for _, e := range d.Frame(true, []byte(strings.ReplaceAll(m, "§", marker))) {
			w.Device.Emit(e)
		}
		_, hidden := w.Sent(t)
		require.NotContains(t, hidden, marker, "message %d", i)
	}
}

// The client id and the MAC address get an active toy its token.
func TestClientIDIsNeverShown(t *testing.T) {
	const client = "6b9d2f41-0c3a-4f58-9b7e-2a1d8c5e3f60"
	w := taptest.New(t, uuid.New(), uuid.New())
	a := &adapter{tap: w.Hub}
	x := exchange{at: time.Now(), header: http.Header{"Client-Id": {client}, "Device-Id": {"aa:bb:cc:dd:ee:ff"}},
		body: []byte(`{"uuid":"` + client + `","board":{"type":"` + client + `"},"x":"` + client + `"}`)}
	a.show(w.Tenant, w.ID, tap.KindCheckIn, "check-in", x, checkInBody, 200, otaResponse{})
	full, hidden := w.Sent(t)
	for _, got := range []string{full, hidden} {
		require.Contains(t, got, "aa:bb:cc:dd:ee:ff")
		require.NotContains(t, strings.ToLower(got), client)
	}
	d := &describer{}
	for _, e := range d.Frame(true, []byte(`{"type":"mcp","payload":{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"{\"board\":{\"uuid\":\"`+client+`\"}}"}]}}}`)) {
		w.Device.Emit(e)
	}
	full, _ = w.Sent(t)
	require.NotContains(t, full, client)
}

// A word of its own in place of one of the protocol's is not shown.
func TestHelloWordsOfTheirOwnAreHidden(t *testing.T) {
	w := taptest.New(t, uuid.New(), uuid.New())
	d := &describer{}
	m := `{"type":"hello","features":{"mcp":"a §","aec":"a §","glyph_push":"a §","udp_probe":"a §","mcp_20260728":"a §"},` +
		`"audio_params":{"format":"a §"},"text_font":{"bundle":"a §","charset":"a §","size":"a §","bpp":"a §"}}`
	for _, e := range d.Frame(true, []byte(strings.ReplaceAll(m, "§", marker))) {
		w.Device.Emit(e)
	}
	full, hidden := w.Sent(t)
	require.NotContains(t, full, marker)
	require.NotContains(t, hidden, marker)
}
