// Package opus is a thin cgo binding to libopus covering what the platform
// needs: encoding and decoding single packets of int16 PCM.
//
// An Encoder or a Decoder holds codec state and is not safe for concurrent use;
// give every audio stream its own instance. Different instances may be used
// from different goroutines at the same time.
//
// Interleaved layout is used for stereo. "Frame size" always means samples per
// channel.
package opus

/*
#cgo pkg-config: opus
#include <opus.h>
*/
import "C"

import (
	"errors"
	"fmt"
)

// Error is an error code returned by libopus.
type Error int

// Error codes defined by libopus.
const (
	ErrBadArg         Error = C.OPUS_BAD_ARG
	ErrBufferTooSmall Error = C.OPUS_BUFFER_TOO_SMALL
	ErrInternal       Error = C.OPUS_INTERNAL_ERROR
	ErrInvalidPacket  Error = C.OPUS_INVALID_PACKET
	ErrUnimplemented  Error = C.OPUS_UNIMPLEMENTED
	ErrInvalidState   Error = C.OPUS_INVALID_STATE
	ErrAllocFail      Error = C.OPUS_ALLOC_FAIL
)

// Error implements the error interface.
func (e Error) Error() string {
	return fmt.Sprintf("opus: %s (code %d)", C.GoString(C.opus_strerror(C.int(e))), int(e))
}

var (
	// ErrClosed is returned when a closed codec is used.
	ErrClosed = errors.New("opus: codec is closed")
	// ErrFrameSize is returned when a PCM buffer does not hold a frame of a
	// duration that Opus accepts.
	ErrFrameSize = errors.New("opus: invalid frame size")
)

// Version returns the version string of the linked libopus.
func Version() string {
	return C.GoString(C.opus_get_version_string())
}

func checkFormat(sampleRate, channels int) error {
	switch sampleRate {
	case 8000, 12000, 16000, 24000, 48000:
	default:
		return fmt.Errorf("opus: unsupported sample rate %d: %w", sampleRate, ErrBadArg)
	}
	if channels != 1 && channels != 2 {
		return fmt.Errorf("opus: unsupported channel count %d: %w", channels, ErrBadArg)
	}
	return nil
}

// frameSizeOf returns the number of samples per channel in an interleaved
// buffer of n samples.
func frameSizeOf(n, channels int) (int, error) {
	if n == 0 || n%channels != 0 {
		return 0, fmt.Errorf("%w: %d samples for %d channel(s)", ErrFrameSize, n, channels)
	}
	return n / channels, nil
}
