package opus

/*
#include <opus.h>

// opus_encoder_ctl is variadic, which cgo cannot call directly.
static int aiiot_encoder_set(OpusEncoder *st, int request, opus_int32 value) {
	return opus_encoder_ctl(st, request, value);
}

static int aiiot_encoder_reset(OpusEncoder *st) {
	return opus_encoder_ctl(st, OPUS_RESET_STATE);
}
*/
import "C"

import (
	"fmt"
	"runtime"
)

// Application selects what the encoder is tuned for.
type Application int

// Encoder applications.
const (
	// AppVoIP favours speech intelligibility.
	AppVoIP Application = C.OPUS_APPLICATION_VOIP
	// AppAudio favours fidelity for music and mixed content.
	AppAudio Application = C.OPUS_APPLICATION_AUDIO
	// AppLowDelay disables the speech modes to minimise delay.
	AppLowDelay Application = C.OPUS_APPLICATION_RESTRICTED_LOWDELAY
)

// Signal hints at the kind of input being encoded.
type Signal int

// Signal hints.
const (
	SignalAuto  Signal = C.OPUS_AUTO
	SignalVoice Signal = C.OPUS_SIGNAL_VOICE
	SignalMusic Signal = C.OPUS_SIGNAL_MUSIC
)

// Special values accepted by SetBitrate.
const (
	BitrateAuto = C.OPUS_AUTO
	BitrateMax  = C.OPUS_BITRATE_MAX
)

// Encoder encodes int16 PCM into Opus packets. It is not safe for concurrent
// use. Call Close when done.
type Encoder struct {
	st         *C.OpusEncoder
	cleanup    runtime.Cleanup
	sampleRate int
	channels   int
}

// NewEncoder creates an encoder. The sample rate must be 8000, 12000, 16000,
// 24000 or 48000 Hz and channels 1 or 2.
func NewEncoder(sampleRate, channels int, app Application) (*Encoder, error) {
	if err := checkFormat(sampleRate, channels); err != nil {
		return nil, err
	}
	var code C.int
	st := C.opus_encoder_create(C.opus_int32(sampleRate), C.int(channels), C.int(app), &code)
	if code != C.OPUS_OK {
		return nil, Error(code)
	}
	e := &Encoder{st: st, sampleRate: sampleRate, channels: channels}
	// Safety net for encoders dropped without Close.
	e.cleanup = runtime.AddCleanup(e, func(st *C.OpusEncoder) { C.opus_encoder_destroy(st) }, st)
	return e, nil
}

// validFrameSize reports whether n samples per channel last 2.5, 5, 10, 20,
// 40, 60, 80, 100 or 120 ms.
func (e *Encoder) validFrameSize(n int) bool {
	unit := e.sampleRate / 400 // 2.5 ms
	if n%unit != 0 {
		return false
	}
	switch n / unit {
	case 1, 2, 4, 8, 16, 24, 32, 40, 48:
		return true
	}
	return false
}

// Encode encodes exactly one frame of pcm into out and returns the packet
// length. 4000 bytes of out per 20 ms of audio is always more than enough.
// A packet of 2 bytes or less means DTX: it need not be transmitted.
func (e *Encoder) Encode(pcm []int16, out []byte) (int, error) {
	if e.st == nil {
		return 0, ErrClosed
	}
	frame, err := frameSizeOf(len(pcm), e.channels)
	if err != nil {
		return 0, err
	}
	if !e.validFrameSize(frame) {
		return 0, fmt.Errorf("%w: %d samples per channel at %d Hz", ErrFrameSize, frame, e.sampleRate)
	}
	if len(out) == 0 {
		return 0, ErrBufferTooSmall
	}
	n := C.opus_encode(e.st,
		(*C.opus_int16)(&pcm[0]), C.int(frame),
		(*C.uchar)(&out[0]), C.opus_int32(min(len(out), 1<<20)))
	runtime.KeepAlive(e)
	if n < 0 {
		return 0, Error(n)
	}
	return int(n), nil
}

func (e *Encoder) set(request C.int, value int) error {
	if e.st == nil {
		return ErrClosed
	}
	code := C.aiiot_encoder_set(e.st, request, C.opus_int32(value))
	runtime.KeepAlive(e)
	if code != C.OPUS_OK {
		return Error(code)
	}
	return nil
}

func (e *Encoder) setBool(request C.int, on bool) error {
	v := 0
	if on {
		v = 1
	}
	return e.set(request, v)
}

// SetBitrate sets the target bitrate in bits per second, BitrateAuto or
// BitrateMax.
func (e *Encoder) SetBitrate(bps int) error { return e.set(C.OPUS_SET_BITRATE_REQUEST, bps) }

// SetComplexity trades CPU for quality, from 0 (cheapest) to 10.
func (e *Encoder) SetComplexity(c int) error { return e.set(C.OPUS_SET_COMPLEXITY_REQUEST, c) }

// SetSignal hints at the kind of input.
func (e *Encoder) SetSignal(s Signal) error { return e.set(C.OPUS_SET_SIGNAL_REQUEST, int(s)) }

// SetVBR switches variable bitrate, which is on by default.
func (e *Encoder) SetVBR(on bool) error { return e.setBool(C.OPUS_SET_VBR_REQUEST, on) }

// SetInBandFEC embeds redundancy for the previous frame, recoverable with
// Decoder.DecodeFEC. It only takes effect together with SetPacketLossPerc.
func (e *Encoder) SetInBandFEC(on bool) error { return e.setBool(C.OPUS_SET_INBAND_FEC_REQUEST, on) }

// SetPacketLossPerc tells the encoder the expected packet loss, 0 to 100.
func (e *Encoder) SetPacketLossPerc(p int) error {
	return e.set(C.OPUS_SET_PACKET_LOSS_PERC_REQUEST, p)
}

// SetDTX enables discontinuous transmission during silence.
func (e *Encoder) SetDTX(on bool) error { return e.setBool(C.OPUS_SET_DTX_REQUEST, on) }

// Reset returns the codec to its initial state, keeping the settings. Use it
// between unrelated streams.
func (e *Encoder) Reset() error {
	if e.st == nil {
		return ErrClosed
	}
	code := C.aiiot_encoder_reset(e.st)
	runtime.KeepAlive(e)
	if code != C.OPUS_OK {
		return Error(code)
	}
	return nil
}

// Close releases the codec. It is safe to call more than once.
func (e *Encoder) Close() error {
	if e.st == nil {
		return nil
	}
	e.cleanup.Stop()
	C.opus_encoder_destroy(e.st)
	e.st = nil
	return nil
}
