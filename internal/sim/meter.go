package sim

// Simulated Modbus RTU meters: the other end of the bus behind a DTU.

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/modbus"
)

// Signal gives the registers of a value at the tick'th read of it.
type Signal func(tick int, r *rand.Rand) []uint16

// Meter is a unit on the bus. Its controls may be used while it runs.
type Meter struct {
	Unit byte
	seed uint64

	mu       sync.Mutex
	holding  map[uint16]uint16
	input    map[uint16]uint16
	coils    map[uint16]bool
	discrete map[uint16]bool
	signals  map[signalKey]*signal

	silent       bool
	ignoreWrites bool
	delay        time.Duration
	corrupt      int
	exception    byte
	exceptions   int
	requests     []MeterRequest
}

type signalKey struct {
	input   bool
	address uint16
}

type signal struct {
	next Signal
	tick int
}

// MeterRequest is a request a meter has received.
type MeterRequest struct {
	At       time.Time
	Function byte
	Address  uint16
	Quantity uint16
}

// NewMeter returns a meter with nothing mapped. seed makes its signals
// reproducible.
func NewMeter(unit byte, seed uint64) *Meter {
	return &Meter{Unit: unit, seed: seed, holding: map[uint16]uint16{}, input: map[uint16]uint16{},
		coils: map[uint16]bool{}, discrete: map[uint16]bool{}, signals: map[signalKey]*signal{}}
}

// DefaultMeter is the power meter of the examples in docs/protocol-dtu.md.
// Holding registers: 0 voltage (0.1 V), 1 current (0.01 A), 2-3 energy (uint32,
// Wh, increasing), 4-5 power (float32, W), 10 setpoint (writable). Coil 0 is a
// relay. Input register 0 is a temperature (int16, 0.1 °C).
func DefaultMeter(unit byte, seed uint64) *Meter {
	m := NewMeter(unit, seed)
	m.Vary(false, 0, Uniform(2200, 2400))
	m.Vary(false, 1, Uniform(100, 3000))
	m.Vary(false, 2, func(tick int, _ *rand.Rand) []uint16 {
		v := uint32(100000 + 3*tick)
		return []uint16{uint16(v >> 16), uint16(v)}
	})
	m.Vary(false, 4, func(_ int, r *rand.Rand) []uint16 {
		v := math.Float32bits(float32(1000 + r.IntN(1000)))
		return []uint16{uint16(v >> 16), uint16(v)}
	})
	m.SetHolding(10, 500)
	m.SetCoil(0, false)
	m.Vary(true, 0, Uniform(200, 300))
	return m
}

// Uniform is a register that takes a value from low to high.
func Uniform(low, high uint16) Signal {
	return func(_ int, r *rand.Rand) []uint16 { return []uint16{low + uint16(r.IntN(int(high-low)+1))} }
}

// Vary maps a signal at address of the holding or input registers.
func (m *Meter) Vary(input bool, address uint16, s Signal) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.signals[signalKey{input, address}] = &signal{next: s}
	m.sample(signalKey{input, address})
}

// sample advances a signal and puts its registers into the map.
func (m *Meter) sample(k signalKey) {
	s := m.signals[k]
	r := rand.New(rand.NewPCG(m.seed^uint64(m.Unit)<<48, uint64(k.address)<<32|uint64(s.tick)))
	bank := m.holding
	if k.input {
		bank = m.input
	}
	for i, v := range s.next(s.tick, r) {
		bank[k.address+uint16(i)] = v
	}
	s.tick++
}

// SetHolding maps holding registers from address on. They keep these values: a
// signal that starts at one of them ends.
func (m *Meter) SetHolding(address uint16, values ...uint16) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, v := range values {
		delete(m.signals, signalKey{address: address + uint16(i)})
		m.holding[address+uint16(i)] = v
	}
}

// Holding returns a holding register.
func (m *Meter) Holding(address uint16) uint16 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.holding[address]
}

// SetCoil maps a coil.
func (m *Meter) SetCoil(address uint16, v bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.coils[address] = v
}

// Coil returns a coil.
func (m *Meter) Coil(address uint16) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.coils[address]
}

// SetSilent stops or resumes answering.
func (m *Meter) SetSilent(v bool) { m.set(func() { m.silent = v }) }

// IgnoreWrites acknowledges writes without doing them.
func (m *Meter) IgnoreWrites(v bool) { m.set(func() { m.ignoreWrites = v }) }

// DelayNext holds back the next answer.
func (m *Meter) DelayNext(d time.Duration) { m.set(func() { m.delay = d }) }

// CorruptNext spoils the checksum of the next n answers.
func (m *Meter) CorruptNext(n int) { m.set(func() { m.corrupt = n }) }

// ExceptionNext answers the next n requests with an exception.
func (m *Meter) ExceptionNext(n int, code byte) {
	m.set(func() { m.exceptions, m.exception = n, code })
}

func (m *Meter) set(f func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f()
}

// Requests returns what the meter has received, answered or not.
func (m *Meter) Requests() []MeterRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.requests)
}

// reply answers a request PDU; delay is how long the answer is held back. A nil
// frame means silence.
func (m *Meter) reply(pdu []byte) (frame []byte, delay time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	req := MeterRequest{At: time.Now(), Function: pdu[0], Address: binary.BigEndian.Uint16(pdu[1:])}
	req.Quantity = 1
	if f := modbus.Function(pdu[0]); f != modbus.WriteSingleCoil && f != modbus.WriteSingleRegister {
		req.Quantity = binary.BigEndian.Uint16(pdu[3:])
	}
	m.requests = append(m.requests, req)
	if m.silent {
		return nil, 0
	}
	var answer []byte
	if m.exceptions > 0 {
		m.exceptions--
		answer = []byte{pdu[0] | 0x80, m.exception}
	} else {
		answer = m.execute(pdu, req)
	}
	frame = append([]byte{m.Unit}, answer...)
	frame = binary.LittleEndian.AppendUint16(frame, modbus.CRC(frame))
	if m.corrupt > 0 {
		m.corrupt--
		frame[len(frame)-1] ^= 0x5a
	}
	delay, m.delay = m.delay, 0
	return frame, delay
}

func (m *Meter) execute(pdu []byte, req MeterRequest) []byte {
	illegal := []byte{pdu[0] | 0x80, 2}
	a, n := req.Address, int(req.Quantity)
	switch f := modbus.Function(pdu[0]); f {
	case modbus.ReadCoils, modbus.ReadDiscreteInputs:
		bank := m.coils
		if f == modbus.ReadDiscreteInputs {
			bank = m.discrete
		}
		data := make([]byte, (n+7)/8)
		for i := range n {
			v, ok := bank[a+uint16(i)]
			if !ok {
				return illegal
			}
			if v {
				data[i/8] |= 1 << (i % 8)
			}
		}
		return append([]byte{pdu[0], byte(len(data))}, data...)
	case modbus.ReadHoldingRegisters, modbus.ReadInputRegisters:
		input := f == modbus.ReadInputRegisters
		bank := m.holding
		if input {
			bank = m.input
		}
		for i := range n {
			if k := (signalKey{input, a + uint16(i)}); m.signals[k] != nil {
				m.sample(k)
			}
		}
		out := []byte{pdu[0], byte(2 * n)}
		for i := range n {
			v, ok := bank[a+uint16(i)]
			if !ok {
				return illegal
			}
			out = binary.BigEndian.AppendUint16(out, v)
		}
		return out
	case modbus.WriteSingleCoil, modbus.WriteMultipleCoils:
		for i := range n {
			if _, ok := m.coils[a+uint16(i)]; !ok {
				return illegal
			}
		}
		for i := range n {
			v := binary.BigEndian.Uint16(pdu[3:]) == 0xFF00
			if f == modbus.WriteMultipleCoils {
				v = pdu[6+i/8]&(1<<(i%8)) != 0
			}
			if !m.ignoreWrites {
				m.coils[a+uint16(i)] = v
			}
		}
		return slices.Clone(pdu[:5])
	case modbus.WriteSingleRegister, modbus.WriteMultipleRegisters:
		for i := range n {
			if _, ok := m.holding[a+uint16(i)]; !ok {
				return illegal
			}
		}
		for i := range n {
			at := 3
			if f == modbus.WriteMultipleRegisters {
				at = 6 + 2*i
			}
			if !m.ignoreWrites {
				m.holding[a+uint16(i)] = binary.BigEndian.Uint16(pdu[at:])
			}
		}
		return slices.Clone(pdu[:5])
	}
	return []byte{pdu[0] | 0x80, 1}
}
