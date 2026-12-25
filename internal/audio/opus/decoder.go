package opus

/*
#include <opus.h>

// opus_decoder_ctl is variadic, which cgo cannot call directly.
static int aiiot_decoder_reset(OpusDecoder *st) {
	return opus_decoder_ctl(st, OPUS_RESET_STATE);
}
*/
import "C"

import (
	"fmt"
	"runtime"
)

// Decoder decodes Opus packets into int16 PCM. It is not safe for concurrent
// use. Call Close when done.
type Decoder struct {
	st         *C.OpusDecoder
	cleanup    runtime.Cleanup
	sampleRate int
	channels   int
}

// NewDecoder creates a decoder producing PCM at the given rate and channel
// count, whatever the encoder used.
func NewDecoder(sampleRate, channels int) (*Decoder, error) {
	if err := checkFormat(sampleRate, channels); err != nil {
		return nil, err
	}
	var code C.int
	st := C.opus_decoder_create(C.opus_int32(sampleRate), C.int(channels), &code)
	if code != C.OPUS_OK {
		return nil, Error(code)
	}
	d := &Decoder{st: st, sampleRate: sampleRate, channels: channels}
	// Safety net for decoders dropped without Close.
	d.cleanup = runtime.AddCleanup(d, func(st *C.OpusDecoder) { C.opus_decoder_destroy(st) }, st)
	return d, nil
}

// Decode decodes one packet into pcm and returns the number of samples per
// channel written. Size pcm for 120 ms to accept any packet; a buffer too
// small for the packet yields ErrBufferTooSmall.
//
// An empty packet means the packet was lost: the decoder conceals the gap by
// filling all of pcm, whose length must then be the duration of the missing
// audio (a multiple of 2.5 ms, at most 120 ms).
func (d *Decoder) Decode(packet []byte, pcm []int16) (int, error) {
	return d.decode(packet, pcm, false)
}

// DecodeFEC recovers the frame lost just before packet from the redundancy
// inside packet, falling back to concealment when it carries none. The length
// of pcm must be the duration of the lost frame. Call Decode with the same
// packet afterwards.
func (d *Decoder) DecodeFEC(packet []byte, pcm []int16) (int, error) {
	return d.decode(packet, pcm, true)
}

func (d *Decoder) decode(packet []byte, pcm []int16, fec bool) (int, error) {
	if d.st == nil {
		return 0, ErrClosed
	}
	frame, err := frameSizeOf(len(pcm), d.channels)
	if err != nil {
		return 0, err
	}
	maxFrame := d.sampleRate * 3 / 25 // 120 ms
	var data *C.uchar
	var flag C.int
	if len(packet) > 0 {
		data = (*C.uchar)(&packet[0])
	}
	if fec {
		flag = 1
	}
	if len(packet) == 0 || fec {
		if frame%(d.sampleRate/400) != 0 || frame > maxFrame {
			return 0, fmt.Errorf("%w: cannot conceal %d samples per channel at %d Hz", ErrFrameSize, frame, d.sampleRate)
		}
	}
	n := C.opus_decode(d.st, data, C.opus_int32(len(packet)),
		(*C.opus_int16)(&pcm[0]), C.int(min(frame, maxFrame)), flag)
	runtime.KeepAlive(d)
	if n < 0 {
		return 0, Error(n)
	}
	return int(n), nil
}

// Reset returns the codec to its initial state.
func (d *Decoder) Reset() error {
	if d.st == nil {
		return ErrClosed
	}
	code := C.aiiot_decoder_reset(d.st)
	runtime.KeepAlive(d)
	if code != C.OPUS_OK {
		return Error(code)
	}
	return nil
}

// Close releases the codec. It is safe to call more than once.
func (d *Decoder) Close() error {
	if d.st == nil {
		return nil
	}
	d.cleanup.Stop()
	C.opus_decoder_destroy(d.st)
	d.st = nil
	return nil
}
