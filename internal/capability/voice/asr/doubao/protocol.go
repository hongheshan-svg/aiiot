package doubao

import (
	"encoding/binary"
	"errors"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/internal/volc"
)

// Message types and flags of the recognition binary protocol.
const (
	msgFullRequest  = 0b0001
	msgAudioRequest = 0b0010
	msgFullResponse = 0b1001
	msgError        = 0b1111

	flagSequence = 0b0001 // a sequence number follows the header
	flagLast     = 0b0010 // last packet
	flagEvent    = 0b0100 // an event number follows

	serialNone = 0b0000
	serialJSON = 0b0001
	gzipped    = 0b0001
)

// encodeRequest builds a client frame: a 4-byte header of version 1 without
// compression, the payload size and the payload.
func encodeRequest(msgType, flags, serial byte, payload []byte) []byte {
	b := make([]byte, 0, 8+len(payload))
	b = append(b, 0x11, msgType<<4|flags, serial<<4, 0)
	b = binary.BigEndian.AppendUint32(b, uint32(len(payload)))
	return append(b, payload...)
}

type response struct {
	msgType byte
	last    bool
	code    int // error frames only
	payload []byte
}

var errFrame = errors.New("doubao: malformed frame")

func decodeResponse(b []byte) (response, error) {
	var r response
	if len(b) < 4 || b[0]>>4 != 1 {
		return r, errFrame
	}
	size := int(b[0]&0x0f) * 4
	if size < 4 || len(b) < size {
		return r, errFrame
	}
	r.msgType, r.last = b[1]>>4, b[1]&flagLast != 0
	flags, compression := b[1]&0x0f, b[2]&0x0f
	b = b[size:]

	next := func() (uint32, bool) {
		if len(b) < 4 {
			return 0, false
		}
		v := binary.BigEndian.Uint32(b)
		b = b[4:]
		return v, true
	}
	if r.msgType == msgError {
		code, ok := next()
		if !ok {
			return r, errFrame
		}
		r.code = int(code)
	} else {
		if flags&flagSequence != 0 {
			if _, ok := next(); !ok {
				return r, errFrame
			}
		}
		if flags&flagEvent != 0 {
			if _, ok := next(); !ok {
				return r, errFrame
			}
		}
	}
	n, ok := next()
	if !ok || uint64(n) > uint64(len(b)) {
		return r, errFrame
	}
	r.payload = b[:n]
	if compression == gzipped && n > 0 {
		var err error
		if r.payload, err = volc.Gunzip(r.payload, limits.Message); err != nil {
			return r, errors.Join(errFrame, err)
		}
	}
	return r, nil
}
