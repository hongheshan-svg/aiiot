package audio

import (
	"encoding/binary"
	"errors"
	"slices"
)

// ErrOddLength is returned for a PCM byte slice that ends inside a sample.
var ErrOddLength = errors.New("audio: PCM byte length is odd")

// BytesToInt16 converts little-endian 16-bit PCM bytes to samples.
func BytesToInt16(b []byte) ([]int16, error) {
	if len(b)%2 != 0 {
		return nil, ErrOddLength
	}
	return appendSamples(make([]int16, 0, len(b)/2), b), nil
}

// Int16ToBytes converts samples to little-endian 16-bit PCM bytes.
func Int16ToBytes(samples []int16) []byte {
	b := make([]byte, 0, 2*len(samples))
	for _, s := range samples {
		b = binary.LittleEndian.AppendUint16(b, uint16(s))
	}
	return b
}

// appendSamples appends the whole samples in b to dst.
func appendSamples(dst []int16, b []byte) []int16 {
	dst = slices.Grow(dst, len(b)/2)
	for ; len(b) >= 2; b = b[2:] {
		dst = append(dst, int16(binary.LittleEndian.Uint16(b)))
	}
	return dst
}

// SampleAssembler converts a little-endian PCM byte stream to samples when the
// chunk boundaries may fall inside a sample, as with network responses. The
// zero value is ready to use.
type SampleAssembler struct {
	low     byte
	pending bool
}

// Append appends the samples completed by b to dst and returns it, keeping a
// trailing odd byte for the next call.
func (a *SampleAssembler) Append(dst []int16, b []byte) []int16 {
	if a.pending && len(b) > 0 {
		dst = append(dst, int16(uint16(a.low)|uint16(b[0])<<8))
		b, a.pending = b[1:], false
	}
	dst = appendSamples(dst, b)
	if len(b)%2 != 0 {
		a.low, a.pending = b[len(b)-1], true
	}
	return dst
}

// Reset discards a pending odd byte.
func (a *SampleAssembler) Reset() { a.pending = false }
