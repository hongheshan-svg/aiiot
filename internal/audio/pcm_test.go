package audio

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func sine(rate, n int, freq, amp float64) []int16 {
	out := make([]int16, n)
	for i := range out {
		out[i] = int16(math.Round(amp * math.Sin(2*math.Pi*freq*float64(i)/float64(rate))))
	}
	return out
}

func TestByteConversion(t *testing.T) {
	samples := []int16{0, 1, -1, 258, math.MaxInt16, math.MinInt16}
	b := Int16ToBytes(samples)
	require.Equal(t, []byte{0, 0, 1, 0, 0xff, 0xff, 2, 1, 0xff, 0x7f, 0, 0x80}, b)

	got, err := BytesToInt16(b)
	require.NoError(t, err)
	require.Equal(t, samples, got)

	_, err = BytesToInt16(b[:3])
	require.ErrorIs(t, err, ErrOddLength)
}

func TestSampleAssembler(t *testing.T) {
	samples := sine(16000, 101, 440, 30000)
	b := Int16ToBytes(samples)
	for _, chunk := range []int{1, 2, 3, 7, len(b)} {
		var a SampleAssembler
		var got []int16
		for i := 0; i < len(b); i += chunk {
			got = a.Append(got, b[i:min(i+chunk, len(b))])
			got = a.Append(got, nil)
		}
		require.Equal(t, samples, got, "chunk %d", chunk)
	}
	var a SampleAssembler
	require.Empty(t, a.Append(nil, []byte{9}))
	a.Reset()
	require.Equal(t, []int16{1}, a.Append(nil, []byte{1, 0}))
}

func TestLevel(t *testing.T) {
	require.Zero(t, RMS(nil))
	require.Equal(t, MinDBFS, DBFS(make([]int16, 100)))
	require.InDelta(t, 16384/math.Sqrt2/32768, RMS(sine(16000, 16000, 100, 16384)), 1e-4)
	require.InDelta(t, -9.03, DBFS(sine(16000, 16000, 100, 16384)), 0.01)
	require.InDelta(t, 1, RMS([]int16{math.MinInt16}), 1e-9)
}
