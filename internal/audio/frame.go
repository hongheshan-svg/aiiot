package audio

import (
	"fmt"
	"slices"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/audio/opus"
)

// DefaultFrameDuration is the frame duration xiaozhi devices use.
const DefaultFrameDuration = 60 * time.Millisecond

// maxPacket is large enough for a 120 ms packet at the highest bitrate.
const maxPacket = 8000

// FrameEncoderConfig configures a FrameEncoder. Only SampleRate is required.
type FrameEncoderConfig struct {
	// SampleRate of the mono input: 8000, 12000, 16000, 24000 or 48000.
	SampleRate int
	// FrameDuration is 2.5, 5, 10, 20, 40, 60, 80, 100 or 120 ms;
	// zero means DefaultFrameDuration.
	FrameDuration time.Duration
	// Application defaults to opus.AppVoIP.
	Application opus.Application
	// Bitrate in bits per second; zero keeps the libopus default.
	Bitrate int
	// Complexity from 1 to 10; zero keeps the libopus default.
	Complexity int
}

// FrameEncoder turns mono PCM arriving in chunks of any size into Opus packets
// of one fixed duration. It is not safe for concurrent use.
type FrameEncoder struct {
	enc      *opus.Encoder
	duration time.Duration
	size     int     // samples per frame
	pending  []int16 // incomplete frame, len < size
	packet   []byte
	closed   bool
}

// NewFrameEncoder creates a FrameEncoder. Call Close when done.
func NewFrameEncoder(cfg FrameEncoderConfig) (*FrameEncoder, error) {
	if cfg.FrameDuration == 0 {
		cfg.FrameDuration = DefaultFrameDuration
	}
	switch cfg.FrameDuration {
	case 2500 * time.Microsecond, 5 * time.Millisecond, 10 * time.Millisecond,
		20 * time.Millisecond, 40 * time.Millisecond, 60 * time.Millisecond,
		80 * time.Millisecond, 100 * time.Millisecond, 120 * time.Millisecond:
	default:
		return nil, fmt.Errorf("audio: %w: duration %s", opus.ErrFrameSize, cfg.FrameDuration)
	}
	if cfg.Application == 0 {
		cfg.Application = opus.AppVoIP
	}
	enc, err := opus.NewEncoder(cfg.SampleRate, 1, cfg.Application)
	if err != nil {
		return nil, err
	}
	if cfg.Bitrate != 0 {
		err = enc.SetBitrate(cfg.Bitrate)
	}
	if err == nil && cfg.Complexity != 0 {
		err = enc.SetComplexity(cfg.Complexity)
	}
	if err != nil {
		_ = enc.Close()
		return nil, err
	}
	size := int(int64(cfg.SampleRate) * int64(cfg.FrameDuration) / int64(time.Second))
	return &FrameEncoder{
		enc:      enc,
		duration: cfg.FrameDuration,
		size:     size,
		pending:  make([]int16, 0, size),
		packet:   make([]byte, maxPacket),
	}, nil
}

// FrameSize returns the number of samples in one frame.
func (f *FrameEncoder) FrameSize() int { return f.size }

// FrameDuration returns the duration of one packet.
func (f *FrameEncoder) FrameDuration() time.Duration { return f.duration }

// Write buffers pcm and returns the packets of all frames it completes, in
// order. The packets belong to the caller and pcm is not retained.
func (f *FrameEncoder) Write(pcm []int16) ([][]byte, error) {
	if f.closed {
		return nil, opus.ErrClosed
	}
	var packets [][]byte
	if len(f.pending) > 0 {
		n := min(f.size-len(f.pending), len(pcm))
		f.pending = append(f.pending, pcm[:n]...)
		pcm = pcm[n:]
		if len(f.pending) < f.size {
			return nil, nil
		}
		p, err := f.encode(f.pending)
		if err != nil {
			return nil, err
		}
		packets = append(packets, p)
		f.pending = f.pending[:0]
	}
	for ; len(pcm) >= f.size; pcm = pcm[f.size:] {
		p, err := f.encode(pcm[:f.size])
		if err != nil {
			return packets, err
		}
		packets = append(packets, p)
	}
	f.pending = append(f.pending, pcm...)
	return packets, nil
}

// Flush ends an utterance: a partial frame is padded with silence and encoded.
// It returns no packets when nothing is buffered. The encoder stays usable.
func (f *FrameEncoder) Flush() ([][]byte, error) {
	if f.closed {
		return nil, opus.ErrClosed
	}
	if len(f.pending) == 0 {
		return nil, nil
	}
	n := len(f.pending)
	f.pending = f.pending[:f.size]
	clear(f.pending[n:])
	p, err := f.encode(f.pending)
	f.pending = f.pending[:0]
	if err != nil {
		return nil, err
	}
	return [][]byte{p}, nil
}

// Reset drops buffered audio and codec state, as when playback is aborted.
func (f *FrameEncoder) Reset() error {
	if f.closed {
		return opus.ErrClosed
	}
	f.pending = f.pending[:0]
	return f.enc.Reset()
}

// Close releases the codec, discarding buffered audio. It is safe to call more
// than once.
func (f *FrameEncoder) Close() error {
	f.closed = true
	f.pending = f.pending[:0]
	return f.enc.Close()
}

func (f *FrameEncoder) encode(frame []int16) ([]byte, error) {
	n, err := f.enc.Encode(frame, f.packet)
	if err != nil {
		return nil, err
	}
	return slices.Clone(f.packet[:n]), nil
}
