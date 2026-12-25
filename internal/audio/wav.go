package audio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// ErrInvalidWAV is wrapped by errors for malformed, truncated or unsupported
// WAV input.
var ErrInvalidWAV = errors.New("audio: invalid WAV")

// maxWAVData bounds the audio read from one file.
const maxWAVData = 256 << 20

const (
	wavFormatPCM        = 1
	wavFormatExtensible = 0xFFFE
	wavUnknownSize      = 0xFFFFFFFF
)

// WAV is the content of a 16-bit PCM WAV file.
type WAV struct {
	SampleRate int
	Channels   int     // 1 or 2
	Samples    []int16 // interleaved
}

// Mono returns the audio down-mixed to one channel.
func (w *WAV) Mono() []int16 { return Downmix(w.Samples, w.Channels) }

// Downmix averages the channels of interleaved audio into one. Mono input is
// returned as is; a trailing incomplete sample group is dropped.
func Downmix(samples []int16, channels int) []int16 {
	if channels <= 1 {
		return samples
	}
	out := make([]int16, len(samples)/channels)
	for i := range out {
		sum := 0
		for _, s := range samples[i*channels : (i+1)*channels] {
			sum += int(s)
		}
		out[i] = int16(sum / channels)
	}
	return out
}

func invalidWAV(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidWAV, fmt.Sprintf(format, args...))
}

func readFull(r io.Reader, b []byte, what string) error {
	if _, err := io.ReadFull(r, b); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return invalidWAV("truncated %s", what)
		}
		return fmt.Errorf("audio: read WAV %s: %w", what, err)
	}
	return nil
}

// ReadWAV reads a mono or stereo 16-bit PCM WAV stream up to the end of its
// data chunk, skipping other chunks. A data chunk of size 0xFFFFFFFF, written
// by encoders that stream their output, extends to the end of the input.
func ReadWAV(r io.Reader) (*WAV, error) {
	var header [12]byte
	if err := readFull(r, header[:], "header"); err != nil {
		return nil, err
	}
	if string(header[:4]) != "RIFF" || string(header[8:]) != "WAVE" {
		return nil, invalidWAV("not a RIFF/WAVE file")
	}
	var w *WAV
	for {
		var chunk [8]byte
		if err := readFull(r, chunk[:], "chunk header (no data chunk found)"); err != nil {
			return nil, err
		}
		id, size := string(chunk[:4]), binary.LittleEndian.Uint32(chunk[4:])
		switch id {
		case "data":
			if w == nil {
				return nil, invalidWAV("data chunk before fmt chunk")
			}
			return w, w.readData(r, size)
		case "fmt ":
			var err error
			if w, err = readFormat(r, size); err != nil {
				return nil, err
			}
		default:
			// Chunks are padded to an even length.
			n := int64(size) + int64(size&1)
			if _, err := io.CopyN(io.Discard, r, n); err != nil {
				if errors.Is(err, io.EOF) {
					return nil, invalidWAV("truncated %q chunk", id)
				}
				return nil, fmt.Errorf("audio: read WAV: %w", err)
			}
		}
	}
}

func readFormat(r io.Reader, size uint32) (*WAV, error) {
	if size < 16 || size > 1024 {
		return nil, invalidWAV("fmt chunk of %d bytes", size)
	}
	b := make([]byte, size+size&1)
	if err := readFull(r, b, "fmt chunk"); err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	format := le.Uint16(b)
	channels := int(le.Uint16(b[2:]))
	rate := le.Uint32(b[4:])
	align := int(le.Uint16(b[12:]))
	bits := le.Uint16(b[14:])
	// The extensible format carries the real format tag in its GUID.
	if format == wavFormatExtensible && size >= 40 {
		format = le.Uint16(b[24:])
	}
	switch {
	case format != wavFormatPCM || bits != 16:
		return nil, invalidWAV("only 16-bit PCM is supported (format %d, %d bits)", format, bits)
	case channels != 1 && channels != 2:
		return nil, invalidWAV("%d channels", channels)
	case rate == 0 || rate > 768000:
		return nil, invalidWAV("sample rate %d", rate)
	case align != 2*channels:
		return nil, invalidWAV("block align %d for %d channel(s)", align, channels)
	}
	return &WAV{SampleRate: int(rate), Channels: channels}, nil
}

func (w *WAV) readData(r io.Reader, size uint32) error {
	limit := int64(size)
	if size == wavUnknownSize {
		limit = maxWAVData + 1
	} else if limit > maxWAVData {
		return invalidWAV("data chunk of %d bytes is too large", size)
	}
	// ReadAll grows as data arrives, so a lying header cannot force a huge
	// allocation.
	data, err := io.ReadAll(io.LimitReader(r, limit))
	if err != nil {
		return fmt.Errorf("audio: read WAV data: %w", err)
	}
	switch {
	case len(data) > maxWAVData:
		return invalidWAV("data exceeds %d bytes", maxWAVData)
	case size != wavUnknownSize && len(data) != int(size):
		return invalidWAV("truncated data chunk: %d of %d bytes", len(data), size)
	case len(data)%(2*w.Channels) != 0:
		return invalidWAV("data ends inside a sample")
	}
	w.Samples = appendSamples(make([]int16, 0, len(data)/2), data)
	return nil
}

// WriteWAV writes w as a 16-bit PCM WAV file.
func WriteWAV(out io.Writer, w *WAV) error {
	switch {
	case w.Channels != 1 && w.Channels != 2:
		return invalidWAV("%d channels", w.Channels)
	case w.SampleRate <= 0 || w.SampleRate > 768000:
		return invalidWAV("sample rate %d", w.SampleRate)
	case len(w.Samples)%w.Channels != 0:
		return invalidWAV("%d samples for %d channels", len(w.Samples), w.Channels)
	case len(w.Samples) > maxWAVData/2:
		return invalidWAV("too many samples")
	}
	le := binary.LittleEndian
	size := uint32(2 * len(w.Samples))
	b := make([]byte, 0, 44+size)
	b = append(b, "RIFF"...)
	b = le.AppendUint32(b, 36+size)
	b = append(b, "WAVEfmt "...)
	b = le.AppendUint32(b, 16)
	b = le.AppendUint16(b, wavFormatPCM)
	b = le.AppendUint16(b, uint16(w.Channels))
	b = le.AppendUint32(b, uint32(w.SampleRate))
	b = le.AppendUint32(b, uint32(w.SampleRate*w.Channels*2))
	b = le.AppendUint16(b, uint16(w.Channels*2))
	b = le.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = le.AppendUint32(b, size)
	for _, s := range w.Samples {
		b = le.AppendUint16(b, uint16(s))
	}
	if _, err := out.Write(b); err != nil {
		return fmt.Errorf("audio: write WAV: %w", err)
	}
	return nil
}
