package dtu

import (
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/modbus"
	"github.com/hongheshan-svg/aiiot/internal/tap/taptest"
)

const marker = "zqMARKERqz"

func withCRC(b ...byte) []byte {
	crc := modbus.CRC(b)
	return append(b, byte(crc), byte(crc>>8))
}

func TestDescribeFramesAndSecrets(t *testing.T) {
	device := core.DeviceRef{TenantID: uuid.New(), DeviceID: uuid.New()}
	w := taptest.New(t, device.TenantID, device.DeviceID)
	a := &adapter{tap: w.Hub}
	d := &describer{}
	send := func(up bool, b []byte) {
		for _, e := range d.Frame(up, b) {
			w.Device.Emit(e)
		}
	}
	request := withCRC(1, 3, 0, 0x10, 0, 2)
	answer := withCRC(1, 3, 4, 0, 42, 1, 0)
	send(false, request)
	// An answer in pieces, with a keep-alive before it.
	send(true, append([]byte{0xFF, 'H', 'B', '\n'}, answer[:2]...))
	send(true, answer[2:5])
	send(true, answer[5:])
	send(false, request)
	send(true, withCRC(1, 0x83, 2))

	a.showHello(device, hello{Version: 1, Product: "p", Serial: "S1", Nonce: marker + marker, MAC: marker, Firmware: "1.2"})
	send(false, []byte(`{"dtu":1,"ok":true,"time":1,"heartbeat_s":30,"proof":"`+marker+`"}`+"\n"))
	send(false, []byte(`{"dtu":1,"proof":{"x":"`+marker+`"}}`+"\n"))
	send(false, []byte(`{"dtu":1,"proof":"`+marker+"\n"))
	u, err := json.Marshal(core.FirmwareUpgrade{Version: "2", URL: "https://h/firmware/d?sig=" + marker, SHA256: strings.Repeat("a1", 32)})
	require.NoError(t, err)
	send(false, append(append(append([]byte{}, upgradePrefix...), u...), '\n'))
	send(false, append(append([]byte{}, upgradePrefix...), []byte(`{"url":["`+marker+`"],"token":"`+marker+`"}`+"\n")...))
	send(true, append(append([]byte{}, reportPrefix...), []byte(`{"state":"failed","error":"no space","token":"`+marker+`"}`+"\n")...))
	send(true, append(append([]byte{}, reportPrefix...), []byte(`{"state":"`+"\n")...))
	// A module that says its settings: text in the stream.
	send(true, []byte("AT+WSKEY="+marker+"\r\n"))
	send(false, request)
	send(true, []byte("pw=ab"))
	send(false, []byte("pw=ab"))

	full, hidden := w.Sent(t)
	for _, got := range []string{full, hidden} {
		require.NotContains(t, got, marker)
		require.NotContains(t, got, hex.EncodeToString([]byte(marker)))
		// Short pieces of text are not given away as hex either.
		require.NotContains(t, got, hex.EncodeToString([]byte("pw=ab")))
		for _, want := range []string{
			`"hex":"` + hex.EncodeToString(request) + `"`, `"address":16`, `"quantity":2`,
			`"hex":"` + hex.EncodeToString(answer) + `"`, `"registers":[42,256]`, `"name":"keep-alive"`,
			`"meaning":"illegal data address"`, `"fw":"1.2"`, `"url":"https://h/…"`, strings.Repeat("a1", 32),
			`"name":"not a frame"`,
		} {
			require.Contains(t, got, want)
		}
	}
}

// What a DTU says went wrong is its own words, shown as conversation is.
func TestDescribeReportedErrors(t *testing.T) {
	w := taptest.New(t, uuid.New(), uuid.New())
	d := &describer{}
	for _, e := range d.Frame(true, append(append([]byte{}, reportPrefix...), `{"state":"failed","error":"no space"}`+"\n"...)) {
		w.Device.Emit(e)
	}
	full, hidden := w.Sent(t)
	require.Contains(t, full, "no space")
	require.Contains(t, hidden, `"error":"[8 characters]"`)
}
