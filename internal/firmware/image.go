package firmware

// The header of an application image of an ESP32 chip: esp_image_header_t,
// the header of the first segment and esp_app_desc_t, which the stock firmware
// reads in main/ota.cc.

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// The kinds of image.
const (
	// KindESP is an application image of an ESP32 chip, whose header is read.
	KindESP = "esp"
	// KindBinary is any other file, which the platform does not look into.
	KindBinary = "binary"
)

const (
	imageMagic   = 0xE9
	appDescMagic = 0xABCD5432
	appDescAt    = 24 + 8 // image header, segment header
	// espHeaderSize is what readImage needs.
	espHeaderSize = appDescAt + 256
)

var chips = map[uint16]string{
	0: "esp32", 2: "esp32s2", 5: "esp32c3", 9: "esp32s3", 12: "esp32c2", 13: "esp32c6", 16: "esp32h2",
	18: "esp32p4", 20: "esp32c61", 23: "esp32c5",
}

type image struct{ chip, project, version string }

func readImage(head []byte) (image, error) {
	bad := func(why string) (image, error) {
		return image{}, invalid("file", Format, "not an ESP application image: "+why)
	}
	if len(head) < espHeaderSize {
		return bad("too short")
	}
	if head[0] != imageMagic {
		return bad("wrong magic byte")
	}
	desc := head[appDescAt:]
	if binary.LittleEndian.Uint32(desc) != appDescMagic {
		return bad("no application descriptor")
	}
	text := func(at int) string {
		s, _, _ := strings.Cut(string(desc[at:at+32]), "\x00")
		return strings.ToValidUTF8(s, "?")
	}
	id := binary.LittleEndian.Uint16(head[12:])
	chip, known := chips[id]
	if !known {
		chip = fmt.Sprintf("chip%d", id)
	}
	return image{chip: chip, version: text(16), project: text(48)}, nil
}
