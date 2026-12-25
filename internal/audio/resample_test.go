package audio

import (
	"fmt"
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

var rates = []int{8000, 16000, 24000, 48000}

// fitSine least-squares fits a sinusoid of the given frequency and returns its
// amplitude, phase and the signal-to-residual ratio in dB.
func fitSine(x []int16, offset, rate int, freq float64) (amp, phase, snr float64) {
	var ss, sc, cc, xs, xc float64
	for i, v := range x {
		s, c := math.Sincos(2 * math.Pi * freq * float64(i+offset) / float64(rate))
		ss, sc, cc = ss+s*s, sc+s*c, cc+c*c
		xs, xc = xs+float64(v)*s, xc+float64(v)*c
	}
	det := ss*cc - sc*sc
	a, b := (xs*cc-xc*sc)/det, (xc*ss-xs*sc)/det
	var signal, noise float64
	for i, v := range x {
		s, c := math.Sincos(2 * math.Pi * freq * float64(i+offset) / float64(rate))
		fit := a*s + b*c
		signal, noise = signal+fit*fit, noise+(float64(v)-fit)*(float64(v)-fit)
	}
	return math.Hypot(a, b), math.Atan2(b, a), 10 * math.Log10(signal/noise)
}

func TestResampleSine(t *testing.T) {
	const amp = 16000
	for _, in := range rates {
		for _, out := range rates {
			t.Run(fmt.Sprintf("%d-%d", in, out), func(t *testing.T) {
				nyquist := float64(min(in, out)) / 2
				for _, freq := range []float64{100, 440, 1000, 0.75 * nyquist, 0.89 * nyquist} {
					got, err := Resample(sine(in, in/2, freq, amp), in, out)
					require.NoError(t, err)
					require.Len(t, got, out/2)
					edge := out / 50
					a, phase, snr := fitSine(got[edge:len(got)-edge], edge, out, freq)
					require.InEpsilon(t, amp, a, 0.001, "%.0f Hz amplitude", freq)
					require.InDelta(t, 0, phase, 0.001, "%.0f Hz alignment", freq)
					require.Greater(t, snr, 75.0, "%.0f Hz SNR", freq)
				}
			})
		}
	}
}

// Tones above the output Nyquist frequency must vanish instead of folding back.
func TestResampleRejectsAliases(t *testing.T) {
	for _, in := range rates {
		for _, out := range rates {
			if out >= in {
				continue
			}
			nyquist := float64(out) / 2
			for _, freq := range []float64{1.01 * nyquist, 1.3 * nyquist, 0.98 * float64(in) / 2} {
				got, err := Resample(sine(in, in/2, freq, 30000), in, out)
				require.NoError(t, err)
				edge := out / 50
				require.Less(t, DBFS(got[edge:len(got)-edge]), -75.0, "%d->%d at %.0f Hz", in, out, freq)
			}
		}
	}
}

func TestResampleChunked(t *testing.T) {
	for _, in := range rates {
		for _, out := range rates {
			signal := sine(in, in/4+13, 700, 20000)
			want, err := Resample(signal, in, out)
			require.NoError(t, err)
			r, err := NewResampler(in, out)
			require.NoError(t, err)
			for _, chunks := range [][]int{{1}, {160}, {1, 997, 0, 5, 2048}} {
				var got []int16
				rest := signal
				for i := 0; len(rest) > 0; i++ {
					n := min(chunks[i%len(chunks)], len(rest))
					got = append(got, r.Resample(rest[:n])...)
					rest = rest[n:]
				}
				got = append(got, r.Flush()...) // also resets for the next round
				require.Equal(t, want, got, "%d->%d chunks %v", in, out, chunks)
			}
		}
	}
}

func TestResampleLength(t *testing.T) {
	for _, in := range rates {
		for _, out := range rates {
			for _, n := range []int{0, 1, 2, 5, 6, 7, 959, 960, 961} {
				got, err := Resample(make([]int16, n), in, out)
				require.NoError(t, err)
				require.Len(t, got, (n*out+in-1)/in, "%d->%d n=%d", in, out, n)
			}
		}
	}
}

func TestResampleClipsAndRejectsRates(t *testing.T) {
	square := make([]int16, 800)
	for i := range square {
		square[i] = math.MaxInt16
		if i/20%2 == 1 {
			square[i] = math.MinInt16
		}
	}
	got, err := Resample(square, 8000, 48000)
	require.NoError(t, err)
	require.Greater(t, got[60], int16(20000)) // overshoot saturates, no wrap-around

	_, err = NewResampler(44100, 16000)
	require.Error(t, err)
	_, err = Resample(nil, 16000, 12000)
	require.Error(t, err)
}

func BenchmarkResample24kTo16k60ms(b *testing.B) {
	r, err := NewResampler(24000, 16000)
	require.NoError(b, err)
	in := sine(24000, 1440, 440, 8000)
	b.ReportAllocs()
	for b.Loop() {
		r.Resample(in)
	}
}
