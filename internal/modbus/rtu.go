package modbus

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Errors of a response that cannot be used.
var (
	// ErrCRC: the checksum does not fit.
	ErrCRC = errors.New("modbus: checksum error")
	// ErrBadResponse: another unit, function or length than asked for.
	ErrBadResponse = errors.New("modbus: unexpected response")
)

// Framing puts a PDU on the wire and finds the response in what comes back. RTU
// is one; MBAP of Modbus TCP would be another.
type Framing interface {
	// Encode returns the frame of a request.
	Encode(unit uint8, pdu []byte) []byte
	// Decode looks for the response to req at the start of b. It returns the PDU
	// and the length of the frame, or n == 0 and no error while b is too short to
	// tell. An error means that no response can come from these bytes.
	Decode(b []byte, unit uint8, req Request) (pdu []byte, n int, err error)
}

// RTU is the framing of serial lines: unit, PDU, CRC-16.
type RTU struct{}

// CRC returns the CRC-16 of Modbus RTU. On the wire the low byte comes first.
func CRC(b []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, c := range b {
		crc ^= uint16(c)
		for range 8 {
			if crc&1 != 0 {
				crc = crc>>1 ^ 0xA001
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}

// Encode implements Framing.
func (RTU) Encode(unit uint8, pdu []byte) []byte {
	b := append([]byte{unit}, pdu...)
	return binary.LittleEndian.AppendUint16(b, CRC(b))
}

// Decode implements Framing: the function code and, for reads, the length field
// say where the frame ends.
func (RTU) Decode(b []byte, unit uint8, req Request) ([]byte, int, error) {
	if len(b) < 1 {
		return nil, 0, nil
	}
	if b[0] != unit {
		return nil, 0, fmt.Errorf("%w: from unit %d, asked unit %d", ErrBadResponse, b[0], unit)
	}
	if len(b) < 2 {
		return nil, 0, nil
	}
	n := 0
	switch {
	case b[1] == byte(req.Function)|0x80:
		n = 5
	case b[1] != byte(req.Function):
		return nil, 0, fmt.Errorf("%w: function %d, asked %d", ErrBadResponse, b[1], req.Function)
	case !req.Function.IsRead():
		n = 8
	default:
		if len(b) < 3 {
			return nil, 0, nil
		}
		// A length other than the one asked for is not believed: it could make
		// the reader wait for bytes that never come.
		if int(b[2]) != req.dataBytes() {
			return nil, 0, fmt.Errorf("%w: announces %d bytes, expected %d", ErrBadResponse, b[2], req.dataBytes())
		}
		n = 3 + int(b[2]) + 2
	}
	if len(b) < n {
		return nil, 0, nil
	}
	if CRC(b[:n-2]) != binary.LittleEndian.Uint16(b[n-2:n]) {
		return nil, 0, ErrCRC
	}
	return b[1 : n-2], n, nil
}
