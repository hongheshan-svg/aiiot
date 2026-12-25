package modbus

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
)

// Type is how a value lies in registers or bits.
type Type string

// The types. A bool is a coil, a discrete input or one bit of a register.
const (
	Bool    Type = "bool"
	Int16   Type = "int16"
	Uint16  Type = "uint16"
	Int32   Type = "int32"
	Uint32  Type = "uint32"
	Int64   Type = "int64"
	Uint64  Type = "uint64"
	Float32 Type = "float32"
	Float64 Type = "float64"
)

// Words is how many registers a value of the type takes; 0 for an unknown type.
func (t Type) Words() int {
	switch t {
	case Bool, Int16, Uint16:
		return 1
	case Int32, Uint32, Float32:
		return 2
	case Int64, Uint64, Float64:
		return 4
	}
	return 0
}

// Order is the order of bytes in a register or of registers in a value.
type Order string

// The orders. Big is the order of the specification: the most significant first.
const (
	Big    Order = "big"
	Little Order = "little"
)

// ErrValue reports a value that cannot be decoded or encoded.
var ErrValue = errors.New("modbus: value")

// Format says how to turn registers into a value: value = raw*Scale + Offset.
type Format struct {
	Type Type
	// ByteOrder and WordOrder are independent; empty means Big.
	ByteOrder Order
	WordOrder Order
	// Scale 0 means 1.
	Scale  float64
	Offset float64
	// Bit is the bit of a register that a Bool is, 0 the least significant.
	Bit int
}

func (f Format) scale() float64 {
	if f.Scale == 0 {
		return 1
	}
	return f.Scale
}

func (f Format) scaled() bool { return f.scale() != 1 || f.Offset != 0 }

// order applies the byte and word order; it is its own inverse.
func (f Format) order(regs []uint16) []uint16 {
	out := slices.Clone(regs)
	if f.ByteOrder == Little {
		for i, r := range out {
			out[i] = r<<8 | r>>8
		}
	}
	if f.WordOrder == Little {
		slices.Reverse(out)
	}
	return out
}

func (f Format) raw(regs []uint16) uint64 {
	var v uint64
	for _, r := range f.order(regs) {
		v = v<<16 | uint64(r)
	}
	return v
}

func (f Format) registers(v uint64) []uint16 {
	out := make([]uint16, f.Type.Words())
	for i := len(out) - 1; i >= 0; i-- {
		out[i] = uint16(v)
		v >>= 16
	}
	return f.order(out)
}

// number renders a computed value with the 15 digits a float64 holds, so that
// 2301 * 0.1 reads 230.1.
func number(v float64) (json.RawMessage, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, fmt.Errorf("%w: not a number", ErrValue)
	}
	v, err := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 15, 64), 64)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrValue, err)
	}
	return json.Marshal(v)
}

// Decode returns the value in regs, as JSON. Integers without scale and offset
// are exact.
func (f Format) Decode(regs []uint16) (json.RawMessage, error) {
	if n := f.Type.Words(); n == 0 || len(regs) != n {
		return nil, fmt.Errorf("%w: %d registers for %q", ErrValue, len(regs), f.Type)
	}
	raw := f.raw(regs)
	var v float64
	switch f.Type {
	case Bool:
		return json.Marshal(raw>>f.Bit&1 != 0)
	case Int16, Int32, Int64:
		shift := 64 - 16*f.Type.Words()
		i := int64(raw<<shift) >> shift
		if !f.scaled() {
			return strconv.AppendInt(nil, i, 10), nil
		}
		v = float64(i)
	case Uint16, Uint32, Uint64:
		if !f.scaled() {
			return strconv.AppendUint(nil, raw, 10), nil
		}
		v = float64(raw)
	case Float32:
		x := math.Float32frombits(uint32(raw))
		// The shortest form of the float32, not of its float64 expansion.
		s := strconv.FormatFloat(float64(x), 'g', -1, 32)
		var err error
		if v, err = strconv.ParseFloat(s, 64); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrValue, err)
		}
		if !f.scaled() {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("%w: not a number", ErrValue)
			}
			return json.Marshal(v)
		}
	case Float64:
		v = math.Float64frombits(raw)
		if !f.scaled() {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("%w: not a number", ErrValue)
			}
			return json.Marshal(v)
		}
	}
	return number(v*f.scale() + f.Offset)
}

// SetBit returns reg with the bit of a Bool set to v.
func (f Format) SetBit(reg uint16, v bool) uint16 {
	r := f.order([]uint16{reg})[0]
	r &^= 1 << f.Bit
	if v {
		r |= 1 << f.Bit
	}
	return f.order([]uint16{r})[0]
}

// ParseBool reads true, false, 1 or 0.
func ParseBool(v json.RawMessage) (bool, error) {
	switch string(bytes.TrimSpace(v)) {
	case "true", "1":
		return true, nil
	case "false", "0":
		return false, nil
	}
	return false, fmt.Errorf("%w: %s is not true or false", ErrValue, v)
}

// ParseNumber reads a JSON number.
func ParseNumber(v json.RawMessage) (float64, error) {
	var n float64
	t := bytes.TrimSpace(v)
	if len(t) == 0 || t[0] == 'n' || json.Unmarshal(t, &n) != nil {
		return 0, fmt.Errorf("%w: %s is not a number", ErrValue, v)
	}
	return n, nil
}

// Encode is the inverse of Decode for all types but Bool: it returns the
// registers that hold value. It refuses a value that the type cannot hold, or,
// for an integer type, that is no multiple of the scale from the offset.
func (f Format) Encode(value json.RawMessage) ([]uint16, error) {
	n, err := ParseNumber(value)
	if err != nil {
		return nil, err
	}
	words := f.Type.Words()
	if words == 0 || f.Type == Bool {
		return nil, fmt.Errorf("%w: %q is not written as a number", ErrValue, f.Type)
	}
	outside := fmt.Errorf("%w: %s is out of the range of %s", ErrValue, value, f.Type)
	raw := (n - f.Offset) / f.scale()
	switch f.Type {
	case Float32:
		if math.Abs(raw) > math.MaxFloat32 {
			return nil, outside
		}
		return f.registers(uint64(math.Float32bits(float32(raw)))), nil
	case Float64:
		if math.IsInf(raw, 0) {
			return nil, outside
		}
		return f.registers(math.Float64bits(raw)), nil
	}
	signed := f.Type == Int16 || f.Type == Int32 || f.Type == Int64
	bits := 16 * words
	// Without scale and offset the digits are read directly: 64 bits are more
	// than a float64 holds.
	if !f.scaled() {
		s := string(bytes.TrimSpace(value))
		if signed {
			if i, err := strconv.ParseInt(s, 10, bits); err == nil {
				return f.registers(uint64(i)), nil
			} else if errors.Is(err, strconv.ErrRange) {
				return nil, outside
			}
		} else if u, err := strconv.ParseUint(s, 10, bits); err == nil {
			return f.registers(u), nil
		} else if errors.Is(err, strconv.ErrRange) {
			return nil, outside
		}
	}
	whole := math.Round(raw)
	if math.Abs(raw-whole) > 1e-9*max(1, math.Abs(raw)) {
		return nil, fmt.Errorf("%w: %s is not representable with scale %v and offset %v", ErrValue, value, f.scale(), f.Offset)
	}
	if signed {
		limit := math.Ldexp(1, bits-1)
		if whole < -limit || whole >= limit {
			return nil, outside
		}
		return f.registers(uint64(int64(whole))), nil
	}
	if whole < 0 || whole >= math.Ldexp(1, bits) {
		return nil, outside
	}
	return f.registers(uint64(whole)), nil
}
