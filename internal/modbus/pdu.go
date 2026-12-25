package modbus

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Function is a Modbus function code.
type Function uint8

// The functions.
const (
	ReadCoils              Function = 1
	ReadDiscreteInputs     Function = 2
	ReadHoldingRegisters   Function = 3
	ReadInputRegisters     Function = 4
	WriteSingleCoil        Function = 5
	WriteSingleRegister    Function = 6
	WriteMultipleCoils     Function = 15
	WriteMultipleRegisters Function = 16
)

// The most a request may carry, from the protocol specification.
const (
	MaxReadBits       = 2000
	MaxReadRegisters  = 125
	MaxWriteBits      = 1968
	MaxWriteRegisters = 123
)

// IsRead reports whether f reads.
func (f Function) IsRead() bool { return f >= ReadCoils && f <= ReadInputRegisters }

// Bits reports whether f works on single bits rather than registers.
func (f Function) Bits() bool {
	return f == ReadCoils || f == ReadDiscreteInputs || f == WriteSingleCoil || f == WriteMultipleCoils
}

// Request is one request to a unit. Address is the zero-based protocol address,
// not the 4xxxx form of some manuals.
type Request struct {
	Function Function
	Address  uint16
	// Quantity is how many bits or registers a read asks for. A write takes it
	// from Bits or Registers.
	Quantity uint16
	// Bits are the values of functions 5 (one) and 15.
	Bits []bool
	// Registers are the values of functions 6 (one) and 16.
	Registers []uint16
}

// Response is what a read returned. A write returns nothing.
type Response struct {
	Bits      []bool
	Registers []uint16
}

// ExceptionError is a unit's refusal of a request.
type ExceptionError struct {
	Function Function
	Code     uint8
}

func (e *ExceptionError) Error() string {
	return fmt.Sprintf("modbus: function %d: exception %d (%s)", e.Function, e.Code, ExceptionName(e.Code))
}

// ExceptionName names an exception code of the specification, or says "unknown".
func ExceptionName(code uint8) string {
	switch code {
	case 1:
		return "illegal function"
	case 2:
		return "illegal data address"
	case 3:
		return "illegal data value"
	case 4:
		return "server device failure"
	case 5:
		return "acknowledge"
	case 6:
		return "server device busy"
	case 8:
		return "memory parity error"
	case 10:
		return "gateway path unavailable"
	case 11:
		return "gateway target device failed to respond"
	}
	return "unknown"
}

// ErrRequest reports a request the protocol cannot carry.
var ErrRequest = errors.New("modbus: invalid request")

// quantity is the number of bits or registers the request covers.
func (r Request) quantity() int {
	switch r.Function {
	case WriteSingleCoil, WriteMultipleCoils:
		return len(r.Bits)
	case WriteSingleRegister, WriteMultipleRegisters:
		return len(r.Registers)
	}
	return int(r.Quantity)
}

// PDU encodes the request without unit and checksum.
func (r Request) PDU() ([]byte, error) {
	n := r.quantity()
	limit := map[Function]int{
		ReadCoils: MaxReadBits, ReadDiscreteInputs: MaxReadBits,
		ReadHoldingRegisters: MaxReadRegisters, ReadInputRegisters: MaxReadRegisters,
		WriteSingleCoil: 1, WriteSingleRegister: 1,
		WriteMultipleCoils: MaxWriteBits, WriteMultipleRegisters: MaxWriteRegisters,
	}[r.Function]
	switch {
	case limit == 0:
		return nil, fmt.Errorf("%w: unknown function %d", ErrRequest, r.Function)
	case n < 1 || n > limit:
		return nil, fmt.Errorf("%w: function %d cannot carry %d items", ErrRequest, r.Function, n)
	case int(r.Address)+n > 0x10000:
		return nil, fmt.Errorf("%w: address %d with %d items is past the end", ErrRequest, r.Address, n)
	}
	b := binary.BigEndian.AppendUint16([]byte{byte(r.Function)}, r.Address)
	switch r.Function {
	case WriteSingleCoil:
		v := uint16(0)
		if r.Bits[0] {
			v = 0xFF00
		}
		return binary.BigEndian.AppendUint16(b, v), nil
	case WriteSingleRegister:
		return binary.BigEndian.AppendUint16(b, r.Registers[0]), nil
	}
	b = binary.BigEndian.AppendUint16(b, uint16(n))
	switch r.Function {
	case WriteMultipleCoils:
		data := packBits(r.Bits)
		b = append(append(b, byte(len(data))), data...)
	case WriteMultipleRegisters:
		b = append(b, byte(2*n))
		for _, v := range r.Registers {
			b = binary.BigEndian.AppendUint16(b, v)
		}
	}
	return b, nil
}

// dataBytes is the byte count a read response must announce.
func (r Request) dataBytes() int {
	if r.Function.Bits() {
		return (int(r.Quantity) + 7) / 8
	}
	return 2 * int(r.Quantity)
}

// Parse decodes the PDU that answers the request. A refusal is an
// *ExceptionError.
func (r Request) Parse(pdu []byte) (Response, error) {
	var out Response
	if len(pdu) >= 2 && pdu[0] == byte(r.Function)|0x80 {
		return out, &ExceptionError{Function: r.Function, Code: pdu[1]}
	}
	if len(pdu) < 2 || pdu[0] != byte(r.Function) {
		return out, fmt.Errorf("%w: the response is not for function %d", ErrBadResponse, r.Function)
	}
	if !r.Function.IsRead() {
		// Functions 5 and 6 echo the request; 15 and 16 echo address and quantity.
		want, err := r.PDU()
		if err != nil {
			return out, err
		}
		if len(pdu) != 5 || string(pdu) != string(want[:5]) {
			return out, fmt.Errorf("%w: the write was not echoed", ErrBadResponse)
		}
		return out, nil
	}
	data := pdu[2:]
	if int(pdu[1]) != r.dataBytes() || len(data) != r.dataBytes() {
		return out, fmt.Errorf("%w: %d bytes of data, expected %d", ErrBadResponse, len(data), r.dataBytes())
	}
	if r.Function.Bits() {
		out.Bits = make([]bool, r.Quantity)
		for i := range out.Bits {
			out.Bits[i] = data[i/8]&(1<<(i%8)) != 0
		}
		return out, nil
	}
	out.Registers = make([]uint16, r.Quantity)
	for i := range out.Registers {
		out.Registers[i] = binary.BigEndian.Uint16(data[2*i:])
	}
	return out, nil
}

func packBits(bits []bool) []byte {
	out := make([]byte, (len(bits)+7)/8)
	for i, v := range bits {
		if v {
			out[i/8] |= 1 << (i % 8)
		}
	}
	return out
}
