package dtu

// The opening exchange and the keep-alive, specified in docs/protocol-dtu.md.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
)

const (
	wireVersion = 1
	// maxLine bounds an opening line, its newline included.
	maxLine = 512
	// maxChunk bounds one read of the transparent stream. The largest Modbus RTU
	// frame is 256 bytes.
	maxChunk = 512

	helloLabel  = "aiiot-dtu-hello-v1"
	acceptLabel = "aiiot-dtu-accept-v1"

	minNonce, maxNonce = 16, 64
)

// The keep-alive starts with 0xFF, which is no unit address: Modbus reserves 248
// to 255, so it cannot be the start of a response.
var heartbeat = []byte{0xFF, 'H', 'B', '\n'}

// Reasons of a refusal, as the DTU reads them.
const (
	refusedBadRequest   = "bad_request"
	refusedUnauthorized = "unauthorized"
	refusedClock        = "clock"
	refusedReplay       = "replay"
	refusedForbidden    = "forbidden"
	refusedUnavailable  = "unavailable"
	refusedError        = "error"
)

type hello struct {
	Version int    `json:"dtu"`
	Product string `json:"product"`
	Serial  string `json:"serial"`
	Time    int64  `json:"ts"`
	Nonce   string `json:"nonce"`
	MAC     string `json:"mac"`
	// What a DTU with firmware of its own says about it; see upgrade.go. The
	// MAC does not cover these.
	Upgrade    int               `json:"upgrade,omitempty"`
	Firmware   string            `json:"fw,omitempty"`
	Board      string            `json:"board,omitempty"`
	Components map[string]string `json:"components,omitempty"`
}

// challenge is what the MAC of the opening covers. Neither a product key nor a
// serial number holds a newline, so the fields cannot run into each other.
func (h hello) challenge() string {
	return helloLabel + "\n" + h.Product + "\n" + h.Serial + "\n" + strconv.FormatInt(h.Time, 10) + "\n" + h.Nonce
}

func parseHello(line []byte) (hello, error) {
	var h hello
	if err := json.Unmarshal(line, &h); err != nil {
		return hello{}, errors.New("dtu: the opening line is not JSON")
	}
	switch {
	case h.Version != wireVersion:
		return hello{}, errors.New("dtu: unknown version")
	case h.Product == "" || len(h.Product) > 128 || !printable(h.Product):
		return hello{}, errors.New("dtu: product")
	case h.Serial == "" || len(h.Serial) > 32 || !printable(h.Serial):
		return hello{}, errors.New("dtu: serial")
	case len(h.Nonce) < minNonce || len(h.Nonce) > maxNonce || !printable(h.Nonce):
		return hello{}, errors.New("dtu: nonce")
	case len(h.MAC) != 2*sha256.Size:
		return hello{}, errors.New("dtu: mac")
	case !h.validFirmware():
		return hello{}, errors.New("dtu: firmware")
	}
	return h, nil
}

func printable(s string) bool {
	for i := range len(s) {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// The fields travel to Authenticate as headers of the handshake, which keeps
// them out of the logs.
func (h hello) header() http.Header {
	out := http.Header{}
	out.Set("Dtu-Product", h.Product)
	out.Set("Dtu-Serial", h.Serial)
	out.Set("Dtu-Timestamp", strconv.FormatInt(h.Time, 10))
	out.Set("Dtu-Nonce", h.Nonce)
	out.Set("Dtu-Mac", h.MAC)
	out.Set("Dtu-Upgrade", strconv.Itoa(h.Upgrade))
	out.Set("Dtu-Firmware", h.Firmware)
	out.Set("Dtu-Board", h.Board)
	if len(h.Components) > 0 {
		b, err := json.Marshal(h.Components)
		if err == nil {
			out.Set("Dtu-Components", string(b))
		}
	}
	return out
}

func helloFromHeader(header http.Header) hello {
	ts, _ := strconv.ParseInt(header.Get("Dtu-Timestamp"), 10, 64)
	upgrade, _ := strconv.Atoi(header.Get("Dtu-Upgrade"))
	var components map[string]string
	_ = json.Unmarshal([]byte(header.Get("Dtu-Components")), &components) // absent: none
	return hello{
		Upgrade: upgrade, Firmware: header.Get("Dtu-Firmware"), Board: header.Get("Dtu-Board"), Components: components,
		Version: wireVersion, Product: header.Get("Dtu-Product"), Serial: header.Get("Dtu-Serial"),
		Time: ts, Nonce: header.Get("Dtu-Nonce"), MAC: header.Get("Dtu-Mac"),
	}
}

type answer struct {
	Version    int    `json:"dtu"`
	OK         bool   `json:"ok"`
	Error      string `json:"error,omitempty"`
	Time       int64  `json:"time"`
	HeartbeatS int    `json:"heartbeat_s,omitempty"`
	Proof      string `json:"proof,omitempty"`
}

func (a answer) line() []byte {
	b, err := json.Marshal(a)
	if err != nil {
		panic(err) // strings and numbers only
	}
	return append(b, '\n')
}

// acceptProof shows the DTU that the platform holds its key too.
func acceptProof(key []byte, nonce string, at int64) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(acceptLabel + "\n" + nonce + "\n" + strconv.FormatInt(at, 10)))
	return hex.EncodeToString(m.Sum(nil))
}

// interjection recognises the keep-alive where a Modbus frame could begin. It is
// modbus.Options.Interjection.
func interjection(b []byte) (int, bool) {
	switch b[0] {
	case 0x00:
		return 1, false // the broadcast address: line noise, never a response
	case 0xFF:
	default:
		return 0, false
	}
	for i, c := range heartbeat {
		if i == len(b) {
			return 0, true
		}
		if b[i] != c {
			return 1, false // noise, common when an RS-485 driver switches
		}
	}
	return len(heartbeat), false
}
