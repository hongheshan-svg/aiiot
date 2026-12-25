package audio

import (
	"bytes"
	"encoding/binary"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"
)

func chunk(id string, body []byte) []byte {
	b := binary.LittleEndian.AppendUint32([]byte(id), uint32(len(body)))
	b = append(b, body...)
	if len(body)%2 != 0 {
		b = append(b, 0)
	}
	return b
}

func riff(chunks ...[]byte) []byte {
	body := append([]byte("WAVE"), bytes.Join(chunks, nil)...)
	return chunk("RIFF", body)
}

func fmtBody(format, channels, rate, bits int) []byte {
	le := binary.LittleEndian
	b := le.AppendUint16(nil, uint16(format))
	b = le.AppendUint16(b, uint16(channels))
	b = le.AppendUint32(b, uint32(rate))
	b = le.AppendUint32(b, uint32(rate*channels*bits/8))
	b = le.AppendUint16(b, uint16(channels*bits/8))
	return le.AppendUint16(b, uint16(bits))
}

func TestWAVRoundTrip(t *testing.T) {
	for _, channels := range []int{1, 2} {
		want := &WAV{SampleRate: 16000, Channels: channels, Samples: sine(16000, 320*channels, 440, 30000)}
		var buf bytes.Buffer
		require.NoError(t, WriteWAV(&buf, want))
		require.Equal(t, 44+2*len(want.Samples), buf.Len())
		got, err := ReadWAV(iotest.OneByteReader(&buf))
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
}

func TestDownmix(t *testing.T) {
	w := &WAV{SampleRate: 8000, Channels: 2, Samples: []int16{100, 300, -32768, -32768, 32767, 32767}}
	require.Equal(t, []int16{200, -32768, 32767}, w.Mono())
	require.Equal(t, []int16{1, 2}, Downmix([]int16{1, 2}, 1))
}

func TestWAVExtraChunks(t *testing.T) {
	ext := fmtBody(wavFormatExtensible, 1, 24000, 16)
	ext = append(ext, 22, 0, 16, 0, 4, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0x10, 0, 0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71)
	for _, format := range [][]byte{
		fmtBody(1, 1, 24000, 16),
		append(fmtBody(1, 1, 24000, 16), 0, 0), // 18-byte fmt
		ext,
	} {
		file := riff(
			chunk("JUNK", []byte{1, 2, 3}), // odd length, padded
			chunk("fmt ", format),
			chunk("LIST", []byte("INFOISFT....")),
			chunk("data", []byte{1, 0, 2, 0}),
			chunk("id3 ", []byte("trailing")),
		)
		got, err := ReadWAV(bytes.NewReader(file))
		require.NoError(t, err)
		require.Equal(t, &WAV{SampleRate: 24000, Channels: 1, Samples: []int16{1, 2}}, got)
	}
}

func TestWAVStreamedSize(t *testing.T) {
	file := riff(chunk("fmt ", fmtBody(1, 1, 16000, 16)), []byte("data\xff\xff\xff\xff\x05\x00\x06\x00"))
	got, err := ReadWAV(bytes.NewReader(file))
	require.NoError(t, err)
	require.Equal(t, []int16{5, 6}, got.Samples)
}

func TestWAVInvalid(t *testing.T) {
	format := chunk("fmt ", fmtBody(1, 1, 16000, 16))
	data := chunk("data", []byte{1, 0, 2, 0})
	valid := riff(format, data)

	cases := map[string][]byte{
		"not riff":         []byte("OggS this is not a wav file"),
		"not wave":         chunk("RIFF", []byte("AVI ....")),
		"no data":          riff(format),
		"data first":       riff(data, format),
		"short fmt":        riff(chunk("fmt ", []byte{1, 0}), data),
		"huge fmt":         riff([]byte("fmt \xff\xff\xff\x7f")),
		"float":            riff(chunk("fmt ", fmtBody(3, 1, 16000, 32)), data),
		"8 bit":            riff(chunk("fmt ", fmtBody(1, 1, 16000, 8)), data),
		"6 channels":       riff(chunk("fmt ", fmtBody(1, 6, 16000, 16)), data),
		"zero rate":        riff(chunk("fmt ", fmtBody(1, 1, 0, 16)), data),
		"half sample":      riff(format, chunk("data", []byte{1, 0, 2})),
		"huge data":        riff(format, []byte("data\xfe\xff\xff\xff\x00\x00")),
		"short data":       riff(format, []byte("data\x08\x00\x00\x00\x01\x00")),
		"huge other chunk": riff([]byte("JUNK\xff\xff\xff\xff")),
	}
	for name, file := range cases {
		_, err := ReadWAV(bytes.NewReader(file))
		require.ErrorIs(t, err, ErrInvalidWAV, name)
	}
	// Every truncation of a valid file fails cleanly.
	for n := range len(valid) {
		_, err := ReadWAV(bytes.NewReader(valid[:n]))
		require.ErrorIs(t, err, ErrInvalidWAV, "truncated to %d bytes", n)
	}
	// I/O errors are reported as such.
	_, err := ReadWAV(iotest.ErrReader(iotest.ErrTimeout))
	require.ErrorIs(t, err, iotest.ErrTimeout)

	for _, w := range []*WAV{
		{SampleRate: 16000, Channels: 3},
		{SampleRate: 0, Channels: 1},
		{SampleRate: 16000, Channels: 2, Samples: []int16{1}},
	} {
		require.ErrorIs(t, WriteWAV(&bytes.Buffer{}, w), ErrInvalidWAV)
	}
}

func FuzzReadWAV(f *testing.F) {
	f.Add(riff(chunk("fmt ", fmtBody(1, 2, 16000, 16)), chunk("data", []byte{1, 0, 2, 0})))
	f.Fuzz(func(t *testing.T, b []byte) {
		w, err := ReadWAV(bytes.NewReader(b))
		if err == nil {
			require.NoError(t, WriteWAV(&bytes.Buffer{}, w))
		}
	})
}
