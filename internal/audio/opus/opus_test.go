package opus

import (
	"fmt"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// speechLike synthesises a voiced, speech-band signal: harmonics of a gliding
// pitch shaped by two formants, with a syllable-rate envelope.
func speechLike(rate int, seconds float64) []int16 {
	n := int(float64(rate) * seconds)
	out := make([]int16, n)
	phase := 0.0
	for i := range out {
		t := float64(i) / float64(rate)
		f0 := 140 + 30*math.Sin(2*math.Pi*0.7*t)
		phase += 2 * math.Pi * f0 / float64(rate)
		var v float64
		for h := 1; h <= 20; h++ {
			f := float64(h) * f0
			gain := math.Exp(-math.Pow((f-600)/300, 2)) + 0.5*math.Exp(-math.Pow((f-1700)/400, 2)) + 0.05
			v += gain * math.Sin(float64(h)*phase)
		}
		env := 0.6 + 0.4*math.Sin(2*math.Pi*3*t)
		out[i] = int16(5000 * env * v)
	}
	return out
}

// bestCorrelation returns the highest normalised correlation between in and
// out over the codec delay (up to 20 ms).
func bestCorrelation(in, out []int16, rate int) float64 {
	best := -1.0
	for lag := 0; lag <= rate/50; lag++ {
		var xy, xx, yy float64
		for i := rate / 10; i+lag < len(out) && i < len(in); i++ {
			x, y := float64(in[i]), float64(out[i+lag])
			xy, xx, yy = xy+x*y, xx+x*x, yy+y*y
		}
		if xx > 0 && yy > 0 {
			best = max(best, xy/math.Sqrt(xx*yy))
		}
	}
	return best
}

func newPair(t testing.TB, rate int) (*Encoder, *Decoder) {
	t.Helper()
	enc, err := NewEncoder(rate, 1, AppVoIP)
	require.NoError(t, err)
	dec, err := NewDecoder(rate, 1)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, enc.Close())
		require.NoError(t, dec.Close())
	})
	return enc, dec
}

var durations = []time.Duration{
	2500 * time.Microsecond, 5 * time.Millisecond, 10 * time.Millisecond,
	20 * time.Millisecond, 40 * time.Millisecond, 60 * time.Millisecond,
	80 * time.Millisecond, 100 * time.Millisecond, 120 * time.Millisecond,
}

func samplesIn(rate int, d time.Duration) int {
	return int(int64(rate) * int64(d) / int64(time.Second))
}

func TestRoundTrip(t *testing.T) {
	for _, rate := range []int{16000, 24000} {
		for _, d := range durations {
			t.Run(fmt.Sprintf("%d/%s", rate, d), func(t *testing.T) {
				enc, dec := newPair(t, rate)
				require.NoError(t, enc.SetBitrate(48000))
				in := speechLike(rate, 1.2)
				frame := samplesIn(rate, d)
				packet := make([]byte, 8000)
				pcm := make([]int16, rate*3/25)
				var out []int16
				for i := 0; i+frame <= len(in); i += frame {
					n, err := enc.Encode(in[i:i+frame], packet)
					require.NoError(t, err)
					got, err := dec.Decode(packet[:n], pcm)
					require.NoError(t, err)
					require.Equal(t, frame, got)
					out = append(out, pcm[:got]...)
				}
				corr := bestCorrelation(in, out, rate)
				t.Logf("correlation %.4f", corr)
				require.Greater(t, corr, 0.9)
			})
		}
	}
}

func TestStereoRoundTrip(t *testing.T) {
	enc, err := NewEncoder(48000, 2, AppAudio)
	require.NoError(t, err)
	defer enc.Close()
	dec, err := NewDecoder(48000, 2)
	require.NoError(t, err)
	defer dec.Close()

	packet := make([]byte, 4000)
	n, err := enc.Encode(make([]int16, 960*2), packet)
	require.NoError(t, err)
	got, err := dec.Decode(packet[:n], make([]int16, 5760*2))
	require.NoError(t, err)
	require.Equal(t, 960, got)

	_, err = enc.Encode(make([]int16, 961), packet)
	require.ErrorIs(t, err, ErrFrameSize)
}

func TestInvalidArguments(t *testing.T) {
	_, err := NewEncoder(44100, 1, AppVoIP)
	require.ErrorIs(t, err, ErrBadArg)
	_, err = NewEncoder(16000, 3, AppVoIP)
	require.ErrorIs(t, err, ErrBadArg)
	_, err = NewEncoder(16000, 1, Application(1))
	require.ErrorIs(t, err, ErrBadArg)
	_, err = NewDecoder(16000, 0)
	require.ErrorIs(t, err, ErrBadArg)

	enc, dec := newPair(t, 16000)
	out := make([]byte, 4000)
	for _, n := range []int{0, 1, 39, 41, 100, 480, 959, 961, 2240} {
		_, err := enc.Encode(make([]int16, n), out)
		require.ErrorIs(t, err, ErrFrameSize, "frame of %d samples", n)
	}
	_, err = enc.Encode(make([]int16, 960), nil)
	require.ErrorIs(t, err, ErrBufferTooSmall)
	require.ErrorIs(t, enc.SetComplexity(11), ErrBadArg)

	_, err = dec.Decode([]byte{1, 2, 3}, nil)
	require.ErrorIs(t, err, ErrFrameSize)
	for _, n := range []int{39, 100, 1920 + 40} {
		_, err = dec.Decode(nil, make([]int16, n))
		require.ErrorIs(t, err, ErrFrameSize, "conceal %d samples", n)
	}
	// Code 3 packet declaring zero frames.
	_, err = dec.Decode([]byte{0x03, 0x00}, make([]int16, 960))
	require.ErrorIs(t, err, ErrInvalidPacket)

	n, err := enc.Encode(make([]int16, 960), out)
	require.NoError(t, err)
	_, err = dec.Decode(out[:n], make([]int16, 320))
	require.ErrorIs(t, err, ErrBufferTooSmall)
}

func TestSettings(t *testing.T) {
	enc, _ := newPair(t, 16000)
	require.NoError(t, enc.SetBitrate(BitrateAuto))
	require.NoError(t, enc.SetBitrate(BitrateMax))
	require.NoError(t, enc.SetBitrate(24000))
	require.NoError(t, enc.SetComplexity(5))
	require.NoError(t, enc.SetSignal(SignalVoice))
	require.NoError(t, enc.SetVBR(true))
	require.NoError(t, enc.SetInBandFEC(true))
	require.NoError(t, enc.SetPacketLossPerc(10))
	require.NoError(t, enc.SetDTX(true))
	require.NoError(t, enc.Reset())
	require.NotEmpty(t, Version())
	t.Log(Version())
}

func TestPacketLossConcealment(t *testing.T) {
	for _, rate := range []int{16000, 24000} {
		enc, dec := newPair(t, rate)
		require.NoError(t, enc.SetInBandFEC(true))
		require.NoError(t, enc.SetPacketLossPerc(20))
		frame := samplesIn(rate, 60*time.Millisecond)
		in := speechLike(rate, 0.6)
		packet := make([]byte, 4000)
		pcm := make([]int16, frame)
		var last []byte
		for i := 0; i+frame <= len(in); i += frame {
			n, err := enc.Encode(in[i:i+frame], packet)
			require.NoError(t, err)
			last = append(last[:0], packet[:n]...)
			_, err = dec.Decode(last, pcm)
			require.NoError(t, err)
		}
		for _, lost := range [][]byte{nil, {}} {
			n, err := dec.Decode(lost, pcm)
			require.NoError(t, err)
			require.Equal(t, frame, n)
		}
		n, err := dec.DecodeFEC(last, pcm)
		require.NoError(t, err)
		require.Equal(t, frame, n)
		require.NoError(t, dec.Reset())
	}
}

func TestUseAfterClose(t *testing.T) {
	enc, dec := newPair(t, 16000)
	require.NoError(t, enc.Close())
	require.NoError(t, enc.Close())
	require.NoError(t, dec.Close())
	require.NoError(t, dec.Close())

	_, err := enc.Encode(make([]int16, 960), make([]byte, 100))
	require.ErrorIs(t, err, ErrClosed)
	require.ErrorIs(t, enc.SetBitrate(16000), ErrClosed)
	require.ErrorIs(t, enc.Reset(), ErrClosed)
	_, err = dec.Decode(nil, make([]int16, 960))
	require.ErrorIs(t, err, ErrClosed)
	_, err = dec.DecodeFEC(nil, make([]int16, 960))
	require.ErrorIs(t, err, ErrClosed)
	require.ErrorIs(t, dec.Reset(), ErrClosed)
}

func TestConcurrentInstances(t *testing.T) {
	in := speechLike(16000, 0.6)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			enc, err := NewEncoder(16000, 1, AppVoIP)
			if err != nil {
				t.Error(err)
				return
			}
			defer enc.Close()
			dec, err := NewDecoder(16000, 1)
			if err != nil {
				t.Error(err)
				return
			}
			defer dec.Close()
			packet := make([]byte, 4000)
			pcm := make([]int16, 960)
			for i := 0; i+960 <= len(in); i += 960 {
				n, err := enc.Encode(in[i:i+960], packet)
				if err != nil {
					t.Error(err)
					return
				}
				if _, err := dec.Decode(packet[:n], pcm); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
}

func BenchmarkEncode16k60ms(b *testing.B) {
	enc, _ := newPair(b, 16000)
	in := speechLike(16000, 3)
	out := make([]byte, 4000)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		if _, err := enc.Encode(in[i:i+960], out); err != nil {
			b.Fatal(err)
		}
		i = (i + 960) % (len(in) - 960)
	}
}

func BenchmarkDecode16k60ms(b *testing.B) {
	enc, dec := newPair(b, 16000)
	in := speechLike(16000, 3)
	var packets [][]byte
	for i := 0; i+960 <= len(in); i += 960 {
		out := make([]byte, 4000)
		n, err := enc.Encode(in[i:i+960], out)
		require.NoError(b, err)
		packets = append(packets, out[:n])
	}
	pcm := make([]int16, 960)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		if _, err := dec.Decode(packets[i%len(packets)], pcm); err != nil {
			b.Fatal(err)
		}
		i++
	}
}
