package audio

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/audio/opus"
)

func newFrameEncoder(t *testing.T, cfg FrameEncoderConfig) *FrameEncoder {
	t.Helper()
	f, err := NewFrameEncoder(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, f.Close()) })
	return f
}

func encodeChunked(t *testing.T, pcm []int16, chunks []int) [][]byte {
	t.Helper()
	f := newFrameEncoder(t, FrameEncoderConfig{SampleRate: 24000, Bitrate: 32000, Complexity: 5})
	var out [][]byte
	for i := 0; len(pcm) > 0; i++ {
		n := min(chunks[i%len(chunks)], len(pcm))
		packets, err := f.Write(pcm[:n])
		require.NoError(t, err)
		out = append(out, packets...)
		pcm = pcm[n:]
	}
	tail, err := f.Flush()
	require.NoError(t, err)
	return append(out, tail...)
}

func TestFrameEncoderChunking(t *testing.T) {
	pcm := sine(24000, 24000+137, 440, 8000)
	want := encodeChunked(t, pcm, []int{len(pcm)})
	require.Len(t, want, 17) // 16 full frames of 60 ms and a padded one
	for _, chunks := range [][]int{{1}, {7}, {1439}, {1440}, {1441}, {0, 3, 4999, 11}} {
		require.Equal(t, want, encodeChunked(t, pcm, chunks), "chunks %v", chunks)
	}
}

func TestFrameEncoderFlush(t *testing.T) {
	f := newFrameEncoder(t, FrameEncoderConfig{SampleRate: 16000})
	require.Equal(t, 960, f.FrameSize())
	require.Equal(t, 60*time.Millisecond, f.FrameDuration())

	packets, err := f.Flush()
	require.NoError(t, err)
	require.Empty(t, packets)

	packets, err = f.Write(make([]int16, 960))
	require.NoError(t, err)
	require.Len(t, packets, 1)
	packets, err = f.Flush()
	require.NoError(t, err)
	require.Empty(t, packets)

	// The padding is silence: it matches explicit zeros on a fresh encoder.
	pcm := sine(16000, 100, 440, 8000)
	require.NoError(t, f.Reset())
	_, err = f.Write(pcm)
	require.NoError(t, err)
	padded, err := f.Flush()
	require.NoError(t, err)
	require.Len(t, padded, 1)

	require.NoError(t, f.Reset())
	explicit, err := f.Write(append(pcm, make([]int16, 860)...))
	require.NoError(t, err)
	require.Equal(t, explicit, padded)

	// Reset drops a partial frame.
	_, err = f.Write(pcm)
	require.NoError(t, err)
	require.NoError(t, f.Reset())
	packets, err = f.Flush()
	require.NoError(t, err)
	require.Empty(t, packets)
}

func TestFrameEncoderDurations(t *testing.T) {
	for _, d := range []time.Duration{
		2500 * time.Microsecond, 5 * time.Millisecond, 10 * time.Millisecond,
		20 * time.Millisecond, 40 * time.Millisecond, 60 * time.Millisecond,
		80 * time.Millisecond, 100 * time.Millisecond, 120 * time.Millisecond,
	} {
		f := newFrameEncoder(t, FrameEncoderConfig{SampleRate: 16000, FrameDuration: d})
		packets, err := f.Write(sine(16000, 19200, 440, 8000)) // 1.2 s
		require.NoError(t, err)
		tail, err := f.Flush()
		require.NoError(t, err)
		packets = append(packets, tail...)
		require.Len(t, packets, int((1200*time.Millisecond+d-1)/d), "duration %s", d)

		dec, err := opus.NewDecoder(16000, 1)
		require.NoError(t, err)
		n, err := dec.Decode(packets[0], make([]int16, 1920))
		require.NoError(t, err)
		require.Equal(t, f.FrameSize(), n)
		require.NoError(t, dec.Close())
	}
}

func TestFrameEncoderErrors(t *testing.T) {
	_, err := NewFrameEncoder(FrameEncoderConfig{SampleRate: 16000, FrameDuration: 30 * time.Millisecond})
	require.ErrorIs(t, err, opus.ErrFrameSize)
	_, err = NewFrameEncoder(FrameEncoderConfig{SampleRate: 22050})
	require.ErrorIs(t, err, opus.ErrBadArg)
	_, err = NewFrameEncoder(FrameEncoderConfig{SampleRate: 16000, Complexity: 42})
	require.ErrorIs(t, err, opus.ErrBadArg)

	f := newFrameEncoder(t, FrameEncoderConfig{SampleRate: 16000})
	_, err = f.Write(make([]int16, 10))
	require.NoError(t, err)
	require.NoError(t, f.Close())
	_, err = f.Write(make([]int16, 10))
	require.ErrorIs(t, err, opus.ErrClosed)
	_, err = f.Flush()
	require.ErrorIs(t, err, opus.ErrClosed)
	require.ErrorIs(t, f.Reset(), opus.ErrClosed)
}
