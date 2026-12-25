package doubao

import (
	"encoding/binary"
	"errors"

	"github.com/hongheshan-svg/aiiot/internal/capability/voice/internal/volc"
)

// Message types and flags of the synthesis binary protocol.
const (
	msgFullRequest   = 0b0001
	msgFullResponse  = 0b1001
	msgAudioResponse = 0b1011
	msgError         = 0b1111

	flagEvent  = 0b0100
	serialJSON = 0b0001
	gzipped    = 0b0001
)

// Event numbers.
const (
	evStartConnection    = 1
	evFinishConnection   = 2
	evConnectionStarted  = 50
	evConnectionFailed   = 51
	evConnectionFinished = 52
	evStartSession       = 100
	evCancelSession      = 101
	evFinishSession      = 102
	evSessionStarted     = 150
	evSessionCanceled    = 151
	evSessionFinished    = 152
	evSessionFailed      = 153
	evTaskRequest        = 200
	evTTSResponse        = 352
)

// encodeRequest builds a client frame: header, event, the session id for
// session events, the payload size and the JSON payload.
func encodeRequest(event int, sessionID string, payload []byte) []byte {
	b := []byte{0x11, msgFullRequest<<4 | flagEvent, serialJSON << 4, 0}
	b = binary.BigEndian.AppendUint32(b, uint32(event))
	if event != evStartConnection && event != evFinishConnection {
		b = binary.BigEndian.AppendUint32(b, uint32(len(sessionID)))
		b = append(b, sessionID...)
	}
	b = binary.BigEndian.AppendUint32(b, uint32(len(payload)))
	return append(b, payload...)
}

type response struct {
	msgType byte
	event   int
	id      string // session or connection id
	code    int    // error frames only
	payload []byte
}

var errFrame = errors.New("doubao: malformed frame")

// sized splits a length-prefixed field off b.
func sized(b []byte) (field, rest []byte, ok bool) {
	if len(b) < 4 {
		return nil, nil, false
	}
	n := binary.BigEndian.Uint32(b)
	if uint64(n) > uint64(len(b)-4) {
		return nil, nil, false
	}
	return b[4 : 4+n], b[4+n:], true
}

func decodeResponse(b []byte) (response, error) {
	var r response
	if len(b) < 4 || b[0]>>4 != 1 {
		return r, errFrame
	}
	size := int(b[0]&0x0f) * 4
	if size < 4 || len(b) < size {
		return r, errFrame
	}
	r.msgType = b[1] >> 4
	flags, compression := b[1]&0x0f, b[2]&0x0f
	b = b[size:]

	if r.msgType == msgError {
		if len(b) < 4 {
			return r, errFrame
		}
		r.code, b = int(binary.BigEndian.Uint32(b)), b[4:]
		// The layout table omits the size that the vendor's sample reads.
		if p, rest, ok := sized(b); ok && len(rest) == 0 {
			b = p
		}
		r.payload = b
	} else {
		if flags != flagEvent || len(b) < 4 {
			return r, errFrame
		}
		r.event, b = int(binary.BigEndian.Uint32(b)), b[4:]
		id, rest, ok := sized(b)
		if !ok {
			return r, errFrame
		}
		p, tail, ok := sized(rest)
		switch {
		case ok && len(tail) == 0:
			r.id, r.payload = string(id), p
		case r.event == evConnectionFailed && len(rest) == 0:
			r.payload = id // no connection id, only the reason
		default:
			return r, errFrame
		}
	}
	if compression == gzipped && len(r.payload) > 0 {
		var err error
		if r.payload, err = volc.Gunzip(r.payload, maxMessage); err != nil {
			return r, errors.Join(errFrame, err)
		}
	}
	return r, nil
}
